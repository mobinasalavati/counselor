import { useState } from 'react';
import type { ISODate } from '../api/types';
import { tehranToday } from '../lib/dates';
import { toFaDigits } from '../lib/digits';
import {
  isoToJalali,
  JALALI_MONTHS,
  jalaliMonthLength,
  jalaliToIso,
} from '../lib/jalali';
import { FieldMessage } from './FieldMessage';

/** Each part is '' until chosen. */
type Parts = { d: string; m: string; y: string };

const EMPTY: Parts = { d: '', m: '', y: '' };

function partsOf(iso: string): Parts {
  if (iso === '') return EMPTY;
  const { jy, jm, jd } = isoToJalali(iso);
  return { d: String(jd), m: String(jm), y: String(jy) };
}

/** Days offered for the chosen month/year; a month without a year offers the longest it can have. */
function dayCount(m: number, y: number): number {
  if (!m) return 31;
  if (y) return jalaliMonthLength(y, m);
  return m <= 6 ? 31 : 30;
}

function range(from: number, to: number): number[] {
  const out: number[] = [];
  for (let i = from; i <= to; i++) out.push(i);
  return out;
}

/**
 * A Jalali date picker made of three labelled selects (day, month, year); the value is the Gregorian
 * ISO date. It emits only once all three parts are chosen, and clamps the day when the month or
 * year shortens it.
 */
export function JalaliDateField({
  id,
  label,
  value,
  onChange,
  error,
  optional = false,
  yearRange,
}: {
  id: string;
  label: string;
  value: ISODate | '';
  onChange: (iso: ISODate | '') => void;
  error?: string;
  optional?: boolean;
  yearRange?: [number, number];
}) {
  const [parts, setParts] = useState<Parts>(() => partsOf(value));
  const [seen, setSeen] = useState(value);
  let current = parts;
  if (value !== seen) {
    // The parent changed the value: follow it. (A partial pick keeps `value` at '' and is left alone.)
    current = partsOf(value);
    setSeen(value);
    setParts(current);
  }

  const d = Number(current.d);
  const m = Number(current.m);
  const y = Number(current.y);

  const thisYear = isoToJalali(tehranToday()).jy;
  let [firstYear, lastYear] = yearRange ?? [thisYear - 1, thisYear + 2];
  if (y) {
    firstYear = Math.min(firstYear, y);
    lastYear = Math.max(lastYear, y);
  }

  function update(next: Parts) {
    if (next.d && next.m && next.y) {
      const day = Math.min(
        Number(next.d),
        jalaliMonthLength(Number(next.y), Number(next.m)),
      );
      next = { ...next, d: String(day) };
      const iso = jalaliToIso({
        jy: Number(next.y),
        jm: Number(next.m),
        jd: day,
      });
      setParts(next);
      onChange(iso);
      return;
    }
    setParts(next);
    if (value !== '') {
      // A date the parent holds was made incomplete: tell it, so a form never submits a cleared date.
      // `seen` follows, so the parent's '' does not reset the parts that are still chosen.
      setSeen('');
      onChange('');
    }
  }

  function clear() {
    setParts(EMPTY);
    onChange('');
  }

  const describedBy = error ? `${id}-error` : undefined;
  const selectProps = {
    'aria-invalid': !!error,
    'aria-describedby': describedBy,
  };

  return (
    <fieldset className="date-field">
      <legend>{label}</legend>
      <div className="date-field-parts">
        <div className="field">
          <label htmlFor={`${id}-day`}>روز</label>
          <select
            id={`${id}-day`}
            {...selectProps}
            value={current.d}
            onChange={(e) => update({ ...current, d: e.target.value })}
          >
            <option value="">—</option>
            {range(1, Math.max(dayCount(m, y), d)).map((n) => (
              <option key={n} value={n}>
                {toFaDigits(String(n))}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor={`${id}-month`}>ماه</label>
          <select
            id={`${id}-month`}
            {...selectProps}
            value={current.m}
            onChange={(e) => update({ ...current, m: e.target.value })}
          >
            <option value="">—</option>
            {JALALI_MONTHS.map((name, i) => (
              <option key={name} value={i + 1}>
                {name}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor={`${id}-year`}>سال</label>
          <select
            id={`${id}-year`}
            {...selectProps}
            value={current.y}
            onChange={(e) => update({ ...current, y: e.target.value })}
          >
            <option value="">—</option>
            {range(firstYear, lastYear).map((n) => (
              <option key={n} value={n}>
                {toFaDigits(String(n))}
              </option>
            ))}
          </select>
        </div>
        {optional && (
          <button type="button" className="btn btn-quiet" onClick={clear}>
            بدون تاریخ
          </button>
        )}
      </div>
      <FieldMessage id={id} message={error} />
    </fieldset>
  );
}
