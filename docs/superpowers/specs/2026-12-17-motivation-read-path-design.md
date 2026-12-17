# Design note: `GET /s/me/motivation` must not write

Status: proposal, waiting for approval. No code yet.

## Problem

`Service.Status` (`backend/internal/motivation/progress_service.go`) runs on a GET but takes the student
lock `FOR UPDATE` (serialising with report submits and waivers) and writes while computing:

| Write | Trigger | Semantics it carries |
|---|---|---|
| `motivation_weeks` snapshot | first read after a week closes | Freezes the closed week's result; later reads return the snapshot (only `corrections` is recomputed). |
| `motivation_goals` default | first read of a week with eligible days | Pins the default target at first-read time. |
| `motivation_points`, `motivation_badges` | every read (`ON CONFLICT` upserts) | Sticky once earned, with `earned_at` derived from the facts. |

So "just compute on the fly" is **not** safe: the snapshot and the pinned target are part of the visible
behavior. Removing them would let a late report or waiver rewrite a closed week, or let a default target drift.

## Options

1. **Pure read.** Compute everything in memory, never persist. Simple, but changes visible behavior (closed
   weeks and targets stop being frozen; points stop being sticky). Rejected.
2. **Job-settled.** An hourly job persists everything; GET only reads rows. Fresh data lags by up to the job
   interval and a brand-new student sees nothing until the job runs. Rejected as the only mechanism.
3. **Hybrid (recommended).** One pure function `compute(facts, persisted rows, now) -> (Status, pendingWrites)`.
   - **GET** loads the persisted rows and the facts in one `REPEATABLE READ` read-only transaction, runs `compute`,
     returns `Status`, and **discards** `pendingWrites`. No lock, no write. (README lock order is unaffected:
     a read-only snapshot takes none of the row locks.)
   - **Job** (hourly, next to the session and draft purges) runs the same `compute` per enrolled student with
     unsettled state under the existing student `FOR UPDATE`, then applies `pendingWrites`. Settling closed weeks,
     default goals, points and badges happens here.
   - **`SetGoal`** (already a POST) keeps writing, through the same path.

## Recommendation and why

Option 3. Because GET and the job call the **same** `compute`, the numbers are identical by construction; only
the moment of persistence moves. Freezing is kept (the job writes the snapshot, GET reads it when present and
computes the same value when it is not), so closed weeks and pinned targets behave as today.

## Guarantees (to be pinned by tests)

- **Response shape unchanged:** `Status` JSON fields, names and types are untouched (`wire_drift_test.go` stays green).
- **Visible score unchanged:** for any fixture, `GET` output before and after the change is byte-identical
  (golden comparison against the current implementation).
- **GET never writes:** a test counts rows and `xmin`/statements around a GET.

## Known risk to settle before coding

A fact can change between a week closing and the job running (a late waiver). Today the first read freezes the
week; with the job the freeze may come earlier or later than today's first read. `compute` is boundary-based
(due times against week close), so I expect identical results, but the default target for an open week may
differ for up to one job interval if eligible days change in that window. Mitigation: pin the default target
when the obligation is created or the first report is filed (already a write path), so GET only ever reads a
pinned value. I will confirm with a characterization test before changing anything; if it fails I will report
back rather than change the visible rule.

## Test plan

First-ever read (no enrollment, and enrolled with no rows yet); concurrent GETs while a report is submitted
(no lock wait, no deadlock, consistent snapshot); read after the job settled (same output as before settling);
job idempotency and its interaction with the endpoint (job running during a GET, two job runs, job after
`SetGoal`); closed-week freeze with a late waiver.
