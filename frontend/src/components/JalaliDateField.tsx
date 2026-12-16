import { type KeyboardEvent, useEffect, useRef, useState } from 'react';
import type { ISODate } from '../api/types';
import { addDays, tehranToday } from '../lib/dates';
import { toFaDigits } from '../lib/digits';
import {
  formatJalali,
  isoToJalali,
  type JDate,
  JALALI_MONTHS,
  jalaliMonthLength,
  jalaliToIso,
  WEEKDAYS_FROM_SATURDAY,
} from '../lib/jalali';
import { FieldMessage } from './FieldMessage';

function monthAt(date: JDate, offset: number): JDate {
  const index = date.jy * 12 + date.jm - 1 + offset;
  const jy = Math.floor(index / 12);
  const jm = (index % 12) + 1;
  return { jy, jm, jd: Math.min(date.jd, jalaliMonthLength(jy, jm)) };
}

/** A Saturday-first Jalali calendar; the form value remains a Gregorian ISO date. */
export function JalaliDateField({
  id, label, value, onChange, error, optional = false, yearRange,
}: {
  id: string;
  label: string;
  value: ISODate | '';
  onChange: (iso: ISODate | '') => void;
  error?: string;
  optional?: boolean;
  yearRange?: [number, number];
}) {
  const today = tehranToday();
  const thisYear = isoToJalali(today).jy;
  const initial = isoToJalali(value || today);
  const [first, last] = yearRange ?? [thisYear - 1, thisYear + 2];
  const firstYear = value ? Math.min(first, initial.jy) : first;
  const lastYear = value ? Math.max(last, initial.jy) : last;
  const selectedYear = Math.max(firstYear, Math.min(lastYear, initial.jy));
  const selected = {
    ...initial,
    jy: selectedYear,
    jd: Math.min(initial.jd, jalaliMonthLength(selectedYear, initial.jm)),
  };
  const [open, setOpen] = useState(false);
  const [cursor, setCursor] = useState(selected);
  const fieldRef = useRef<HTMLFieldSetElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const dayRef = useRef<HTMLButtonElement>(null);
  const focusDay = useRef(false);

  useEffect(() => {
    if (!open) return;
    if (focusDay.current) {
      dayRef.current?.focus();
      focusDay.current = false;
    }
  });

  useEffect(() => {
    if (!open) return;
    function outside(event: PointerEvent) {
      if (event.target instanceof Node && !fieldRef.current?.contains(event.target)) setOpen(false);
    }
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, [open]);

  function close() {
    setOpen(false);
    triggerRef.current?.focus();
  }

  function choose(iso: string) {
    onChange(iso);
    close();
  }

  function move(next: JDate, focus = false) {
    if (next.jy < firstYear || next.jy > lastYear) return;
    focusDay.current = focus;
    setCursor({ ...next, jd: Math.min(next.jd, jalaliMonthLength(next.jy, next.jm)) });
  }

  function onDayKey(event: KeyboardEvent<HTMLButtonElement>, iso: string) {
    const offset: Record<string, number> = { ArrowLeft: 1, ArrowRight: -1, ArrowDown: 7, ArrowUp: -7 };
    const delta = offset[event.key];
    let next: JDate;
    if (delta !== undefined) next = isoToJalali(addDays(iso, delta));
    else if (event.key === 'PageUp' || event.key === 'PageDown') {
      next = monthAt(cursor, event.key === 'PageUp' ? -1 : 1);
    } else if (event.key === 'Home' || event.key === 'End') {
      const weekday = (new Date(`${iso}T00:00:00Z`).getUTCDay() + 1) % 7;
      next = isoToJalali(addDays(iso, event.key === 'Home' ? -weekday : 6 - weekday));
    } else return;
    event.preventDefault();
    move(next, true);
  }

  const monthStart = jalaliToIso({ ...cursor, jd: 1 });
  const offset = (new Date(`${monthStart}T00:00:00Z`).getUTCDay() + 1) % 7;
  const dayCount = jalaliMonthLength(cursor.jy, cursor.jm);
  const weeks = Array.from({ length: Math.ceil((offset + dayCount) / 7) }, (_, week) =>
    Array.from({ length: 7 }, (_, weekday) => week * 7 + weekday - offset + 1),
  );
  const years = Array.from({ length: lastYear - firstYear + 1 }, (_, i) => firstYear + i);

  return (
    <fieldset className="date-field" ref={fieldRef}>
      <legend>{label}</legend>
      <button
        ref={triggerRef}
        id={id}
        type="button"
        className="btn date-field-trigger"
        aria-label={label}
        aria-invalid={!!error}
        aria-describedby={error ? `${id}-error` : undefined}
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? `${id}-calendar` : undefined}
        onClick={() => {
          if (open) close();
          else {
            setCursor(selected);
            focusDay.current = true;
            setOpen(true);
          }
        }}
      >
        <span>{value ? formatJalali(value) : 'انتخاب تاریخ'}</span>
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true">
          <rect x="3" y="5" width="18" height="16" rx="2" />
          <path d="M16 3v4M8 3v4M3 11h18" />
        </svg>
      </button>
      {open && (
        <div
          id={`${id}-calendar`}
          className="date-calendar"
          role="dialog"
          aria-label={`تقویم ${label}`}
          dir="rtl"
          onKeyDown={(event) => {
            if (event.key === 'Escape') {
              event.preventDefault();
              event.stopPropagation();
              close();
            }
          }}
          onBlur={(event) => {
            if (event.relatedTarget instanceof Node && !fieldRef.current?.contains(event.relatedTarget)) setOpen(false);
          }}
        >
          <div className="date-calendar-header">
            <button type="button" className="btn btn-quiet" aria-label="ماه قبل"
              disabled={cursor.jy === firstYear && cursor.jm === 1}
              onClick={() => move(monthAt(cursor, -1))}>
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true">
                <path d="M15 6 9 12 15 18" />
              </svg>
            </button>
            <select aria-label="ماه تقویم" value={cursor.jm}
              onChange={(event) => move({ ...cursor, jm: Number(event.target.value) })}>
              {JALALI_MONTHS.map((name, i) => <option key={name} value={i + 1}>{name}</option>)}
            </select>
            <select aria-label="سال تقویم" value={cursor.jy}
              onChange={(event) => move({ ...cursor, jy: Number(event.target.value) })}>
              {years.map((year) => <option key={year} value={year}>{toFaDigits(String(year))}</option>)}
            </select>
            <button type="button" className="btn btn-quiet" aria-label="ماه بعد"
              disabled={cursor.jy === lastYear && cursor.jm === 12}
              onClick={() => move(monthAt(cursor, 1))}>
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true">
                <path d="m9 6 6 6-6 6" />
              </svg>
            </button>
          </div>
          <table className="date-calendar-grid">
            <caption className="sr-only" aria-live="polite">{JALALI_MONTHS[cursor.jm - 1]} {toFaDigits(String(cursor.jy))}</caption>
            <thead><tr>{WEEKDAYS_FROM_SATURDAY.map((name) =>
              <th key={name} scope="col" abbr={name}>{name.slice(0, 1)}</th>,
            )}</tr></thead>
            <tbody>{weeks.map((days) => <tr key={days[0]}>{days.map((day) => {
              if (day < 1 || day > dayCount) return <td key={day} />;
              const iso = jalaliToIso({ ...cursor, jd: day });
              return <td key={day}><button
                ref={day === cursor.jd ? dayRef : undefined}
                type="button"
                className="date-calendar-day"
                aria-label={formatJalali(iso, { weekday: true })}
                aria-pressed={iso === value}
                aria-current={iso === today ? 'date' : undefined}
                tabIndex={day === cursor.jd ? 0 : -1}
                onKeyDown={(event) => onDayKey(event, iso)}
                onFocus={() => { if (day !== cursor.jd) setCursor({ ...cursor, jd: day }); }}
                onClick={() => choose(iso)}
              >{toFaDigits(String(day))}</button></td>;
            })}</tr>)}</tbody>
          </table>
          <div className="date-calendar-footer">
            <button type="button" className="btn btn-quiet" onClick={() => choose(today)}
              disabled={thisYear < firstYear || thisYear > lastYear}>امروز</button>
            <button type="button" className="btn btn-quiet" onClick={() => choose('')}>
              {optional ? 'بدون تاریخ' : 'پاک کردن تاریخ'}
            </button>
            <button type="button" className="btn btn-quiet" onClick={close}>بستن تقویم</button>
          </div>
        </div>
      )}
      <FieldMessage id={id} message={error} />
    </fieldset>
  );
}
