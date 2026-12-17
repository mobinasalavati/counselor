# Design note: `GET /s/me/motivation` must not write

Status: implemented (see "As built"). Proposal v2 was revised after an independent review.

## Problem

`Service.Status` (`backend/internal/motivation/progress_service.go`) runs on a GET, takes the student lock
`FOR UPDATE` and writes while computing. The lock is the real cost: report submits and waivers take the same
student lock `FOR SHARE` (`reporting/upsert.go`, `accountability`), so a student opening the motivation panel
blocks report filing. The writes are the second cost: a GET must not change data.

## What it writes today (verified against the code)

| Table | Statement | Trigger | Semantics |
|---|---|---|---|
| `motivation_weeks` | `INSERT .. ON CONFLICT DO NOTHING` | every GET walks all closed weeks since enrollment | First write wins: a closed week's result is frozen; only `corrections` is recomputed on read. |
| `motivation_goals` | `INSERT .. ON CONFLICT DO UPDATE` (the same query `SetGoal` uses) | no row, week open, `Eligible > 0`; for the current week **and** the goal week (which can be next week, `goalStart`) | Pins the default target `min(5, eligible at pin time)`. Only the student lock keeps it from overwriting a goal the student set. |
| `motivation_points`, `motivation_badges` | `INSERT .. ON CONFLICT DO NOTHING` | every GET | First write wins, so `earned_at` is sticky. The response is read back from the tables (stored plus newly computed, sorted by `earned_at, code`). |

Not written here: enrollment (created by `SyncPlan` via `EnrollStudentMotivation`). `Status` returns early with no
enrollment or `enrolled_at > now`, and answers `student_archived` for an archived student; both must survive.

## Options

1. **Pure read.** Never persist. Rejected: closed weeks, pinned targets and sticky points stop being frozen.
2. **Job-settled only.** GET only reads rows. Rejected: a fresh student sees nothing until the next tick.
3. **Hybrid (recommended).** GET computes from stored rows plus facts without writing; a job and the existing
   write paths persist.
4. **Event-settled variant.** Also write snapshot, pin and points inside the report, waiver and `SyncPlan`
   transactions, with the job only for week close. Fewer GET-only computations, but touches more code paths.
   Kept as a later step, not the first one.

## Recommendation: hybrid, with an honest equivalence rule

- **GET** runs in a read-only `REPEATABLE READ` transaction (new `txn.RunReadOnly`; `txn.Run` has no isolation
  option), takes **no student lock**, loads facts plus stored weeks, goals, points and badges in batches (one
  query each, not per week), and calls the shared `compute`. It discards the pending writes. A GET racing a submit
  may show the state from just before the submit; that is acceptable.
- **Merge rule (stored wins):** a stored week snapshot beats a recomputed one; points are the union of stored
  and newly computed, deduplicated by date; badges likewise by code, keeping the stored `earned_at`; sorted by
  `earned_at, code`. This reproduces the first-write-wins behavior without writing.
- **Time normalization:** computed times (for example a badge's `weekClose` in Tehran time) must be normalized
  to the same location and microsecond precision as times read back through pgx, or the bytes change once the
  job persists them.
- **Pinning the default target** (new `INSERT .. ON CONFLICT DO NOTHING` query, never the upsert):
  after `EnrollStudentMotivation` inside `SyncPlan` (the only place eligibility rises), for the current week and
  the goal week only (not future weeks); by the job at week rollover and when the goal week moves
  (time-driven, no write event); `SetGoal` keeps its upsert.
- **Job** (hourly, plus a run just after Saturday 00:00 Tehran, so a closed week is snapshotted promptly; reuse
  the `auth.RunPurgeLoop` shape and the deferred wait in `main.go`): scan
  `motivation_enrollments JOIN students WHERE NOT is_archived AND enrolled_at <= now`; one transaction per student
  with `SET LOCAL lock_timeout`, student `FOR UPDATE` (clock read after the lock), the same `compute`, then the
  `DO NOTHING` writes. On lock timeout, skip and retry next tick. Never hold a transaction across students.
  Idempotent; `SetGoal` and waivers serialize with it through the student lock.

## What does and does not stay the same

Unchanged: the `Status` JSON shape (`wire_drift_test.go`), the computation rules, closed-week freezing, sticky
points and badges, and `SetGoal`.

Stated as a rule change, not hidden: **the default target is pinned at the first `SyncPlan` or job tick instead of
the first read.** Example: a plan covers Sat-Mon, the target pins at 3, the counselor extends the plan to Friday;
the target stays 3, whereas today a student who had not read before the extension would pin 5. "Byte-identical to
today" is therefore not testable as such (today's output depends on when the student happened to read).

Testable equivalence: for a table of event scripts (sync, plan extension, late waiver, week rollover, `SetGoal`),
(a) the old `Status` called at every event and (b) the job at the same instants plus the new GET must agree on the
visible score, and the new GET before and after the job settles must be byte-identical (`json.Marshal`).

## Tests

First-ever read (no enrollment; enrolled with no rows); stored beats recomputed after a closed-week fact changes
(plan cascade, `prior_report` flip); badge times serialize the same computed or read back; plan extension after a
pin; archived student: job skips it and GET returns `student_archived`; the job never overwrites a goal the
student set; lock-timeout skip; a report submit running concurrently with a GET (`pg_locks`: the GET waits for
nothing); the GET performs no write (`txid_current_if_assigned() IS NULL` inside the GET transaction); job
idempotency and a job tick during a GET; closed-week freeze with a late waiver.

## Docs to update with the code

README routes, concurrency and lock-order text (the GET takes no lock) and the draft rule that still says there is
no background cleanup (a periodic purge exists since the draft-purge job).

## As built

- `txn.RunReadOnly` (REPEATABLE READ, read-only) serves the GET; `txn.RunWithLockTimeout` serves the job.
- `status(..., persist bool)` runs against a `stateLedger` that loads the stored weeks, goals, points and badges
  in four batch queries. Writes are first-write-wins; with `persist=false` they only update the in-memory maps, so
  stored rows win and the result is the union. Computed times are normalised (`normTime`).
- Pinning uses a new `PinMotivationGoal` (`ON CONFLICT DO NOTHING`); `SetGoal` keeps its upsert.
- `Service.SettleStudent/SettleAll/RunSettleLoop`: every 15 minutes, scan enrolled non-archived students, one
  transaction each with a 2 s `lock_timeout`; a busy student is skipped and retried next tick.
- **Deviation from the proposal:** pinning at `SyncPlan` is not implemented. It would need the eligibility rule
  inside the accountability transaction (an import cycle) and is left as the event-settled follow-up. The default
  goal is pinned at the first job tick, so a GET before the tick shows the on-the-fly default.
- Tests pin: a GET writes nothing and does not wait for the student lock; output is byte-identical before and
  after the job for an open and a closed week; the job is idempotent, skips a busy or archived student, and never
  overwrites a goal the student set; no-enrollment first read.
