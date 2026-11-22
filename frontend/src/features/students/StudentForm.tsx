import { type FormEvent, useId, useState } from 'react';
import { errorMessage, fieldErrors } from '../../api/errors';
import type { StudentInput } from '../../api/types';
import { FieldMessage, fieldProps } from '../../components/FieldMessage';
import { JalaliDateField } from '../../components/JalaliDateField';
import { tehranToday } from '../../lib/dates';
import { toFaDigits, parseLatinNumber } from '../../lib/digits';
import { isoToJalali } from '../../lib/jalali';

const RANK_NOT_INTEGER = 'عدد صحیح وارد کنید';

/** The target rank typed by the counselor: `''` is none, otherwise a whole number in any digit script. */
function parseRank(text: string): { ok: true; value: number | null } | { ok: false } {
  if (text.trim() === '') return { ok: true, value: null };
  const n = parseLatinNumber(text);
  if (n === null || !Number.isSafeInteger(n)) return { ok: false };
  return { ok: true, value: n };
}

/**
 * The student profile form (create and edit). `onSubmit` receives the trimmed, parsed input and must
 * return the request's promise; a rejection is expected to come back through `error`, so the form
 * swallows it. Server field errors are shown under their field, any other error next to the button.
 */
export function StudentForm({
  initial,
  submitLabel,
  onSubmit,
  error,
  pending,
}: {
  initial?: StudentInput;
  submitLabel: string;
  onSubmit: (input: StudentInput) => Promise<unknown>;
  error?: unknown;
  pending: boolean;
}) {
  const uid = useId();
  const [name, setName] = useState(initial?.name ?? '');
  const [track, setTrack] = useState(initial?.track ?? '');
  const [grade, setGrade] = useState(initial?.grade ?? '');
  const [rank, setRank] = useState(
    initial?.target_rank == null ? '' : toFaDigits(String(initial.target_rank)),
  );
  const [examDate, setExamDate] = useState(initial?.exam_date ?? '');
  const [rankError, setRankError] = useState<string | undefined>();

  const server = error === undefined || error === null ? {} : fieldErrors(error);
  const generalError =
    error !== undefined && error !== null && Object.keys(server).length === 0
      ? errorMessage(error)
      : undefined;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const parsed = parseRank(rank);
    if (!parsed.ok) {
      setRankError(RANK_NOT_INTEGER);
      return;
    }
    setRankError(undefined);
    try {
      await onSubmit({
        name: name.trim(),
        track: track.trim(),
        grade: grade.trim(),
        target_rank: parsed.value,
        exam_date: examDate === '' ? null : examDate,
      });
    } catch {
      // The failure is shown through `error`.
    }
  }

  const ids = {
    name: `${uid}-name`,
    track: `${uid}-track`,
    grade: `${uid}-grade`,
    rank: `${uid}-rank`,
    exam: `${uid}-exam`,
  };
  const rankMessage = rankError ?? server.target_rank;
  // A 10th grader's exam can be three years away, past the field's default range.
  const thisYear = isoToJalali(tehranToday()).jy;

  return (
    <form className="form student-form" onSubmit={submit} noValidate>
      <div className="field">
        <label htmlFor={ids.name}>نام</label>
        <input
          {...fieldProps(ids.name, server.name)}
          type="text"
          autoComplete="off"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <FieldMessage id={ids.name} message={server.name} />
      </div>
      <div className="field">
        <label htmlFor={ids.track}>رشته</label>
        <input
          {...fieldProps(ids.track, server.track)}
          type="text"
          autoComplete="off"
          value={track}
          onChange={(e) => setTrack(e.target.value)}
        />
        <FieldMessage id={ids.track} message={server.track} />
      </div>
      <div className="field">
        <label htmlFor={ids.grade}>پایه</label>
        <input
          {...fieldProps(ids.grade, server.grade)}
          type="text"
          autoComplete="off"
          value={grade}
          onChange={(e) => setGrade(e.target.value)}
        />
        <FieldMessage id={ids.grade} message={server.grade} />
      </div>
      <div className="field">
        <label htmlFor={ids.rank}>رتبهٔ هدف</label>
        <input
          {...fieldProps(ids.rank, rankMessage)}
          type="text"
          inputMode="numeric"
          autoComplete="off"
          value={rank}
          onChange={(e) => {
            setRank(e.target.value);
            setRankError(undefined);
          }}
        />
        <FieldMessage id={ids.rank} message={rankMessage} />
      </div>
      <JalaliDateField
        id={ids.exam}
        label="تاریخ کنکور"
        value={examDate}
        onChange={setExamDate}
        error={server.exam_date}
        optional
        yearRange={[thisYear - 1, thisYear + 4]}
      />
      {generalError && (
        <p className="alert" role="alert">
          {generalError}
        </p>
      )}
      <div>
        <button type="submit" className="btn btn-primary" disabled={pending}>
          {submitLabel}
        </button>
      </div>
    </form>
  );
}
