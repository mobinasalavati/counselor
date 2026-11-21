import type { ISODate } from '../../api/types';
import { fieldErrors } from '../../api/errors';
import { JalaliDateField } from '../../components/JalaliDateField';
import { daysText } from './planUtils';

export type RangeErrors = { start_date?: string; end_date?: string };

const REQUIRED = 'این فیلد الزامی است';
const BEFORE_START = 'تاریخ پایان نباید پیش از تاریخ شروع باشد';

/** Client checks of a plan range; `{}` when it can be sent. */
export function checkRange(start: ISODate | '', end: ISODate | ''): RangeErrors {
  const errors: RangeErrors = {};
  if (start === '') errors.start_date = REQUIRED;
  if (end === '') errors.end_date = REQUIRED;
  else if (start !== '' && end < start) errors.end_date = BEFORE_START;
  return errors;
}

/** The field errors of a failed range request (a 400 on `start_date` / `end_date`). */
export function rangeServerErrors(err: unknown): RangeErrors {
  const fields = fieldErrors(err);
  return { start_date: fields.start_date, end_date: fields.end_date };
}

/** Start and end pickers of a plan with the computed length («<n> روز») once the range is valid. */
export function DateRangeFields({
  idPrefix,
  start,
  end,
  onStart,
  onEnd,
  errors,
}: {
  idPrefix: string;
  start: ISODate | '';
  end: ISODate | '';
  onStart: (iso: ISODate | '') => void;
  onEnd: (iso: ISODate | '') => void;
  errors: RangeErrors;
}) {
  const valid = start !== '' && end !== '' && end >= start;
  return (
    <div className="date-range">
      <JalaliDateField
        id={`${idPrefix}-start`}
        label="تاریخ شروع"
        value={start}
        onChange={onStart}
        error={errors.start_date}
      />
      <JalaliDateField
        id={`${idPrefix}-end`}
        label="تاریخ پایان"
        value={end}
        onChange={onEnd}
        error={errors.end_date}
      />
      <p className="date-range-length" aria-live="polite">
        {valid ? `طول برنامه: ${daysText(start, end)}` : ''}
      </p>
    </div>
  );
}
