import { fieldMessage, isApiError } from '../api/errors';
import type {
  Report,
  ReportEntry,
  ReportEntryInput,
  ReportInput,
  StudentPlanTask,
} from '../api/types';
import { parseLatinNumber, toLatinDigits } from '../lib/digits';
import { studentErrorMessage } from './studentErrors';

/**
 * The text of every input of the form, keyed `"<taskId>.amount"`, `"<taskId>.correct"`,
 * `"<taskId>.wrong"`, `"<taskId>.blank"`, `"<taskId>.hours"`, `"<taskId>.minutes"` and `note`.
 * An empty string means "not filled in", `"0"` a zero.
 */
export type FieldValues = Record<string, string>;

export const NOTE_MAX_CHARS = 2000;
const AMOUNT_MAX = 99_999_999.99;
const COUNT_MAX = 1_000_000;
export const HOURS_MAX = 24;
export const MINUTES_MAX = 59;
export const DAY_MINUTES_MAX = 1440;

const COUNT_FIELDS = ['correct', 'wrong', 'blank'] as const;
type CountField = (typeof COUNT_FIELDS)[number];

const MSG_INVALID_NUMBER = 'عدد نامعتبر است';
const MSG_DECIMALS = 'حداکثر دو رقم اعشار مجاز است';
const MSG_TOO_BIG = 'عدد بیش از حد بزرگ است';
const MSG_AMOUNT_REQUIRED = 'مقدار را وارد کنید (صفر هم مجاز است)';
const MSG_ALL_THREE = 'هر سه مقدار را وارد کنید (صفر هم مجاز است)';
const MSG_COUNT = 'باید عدد صحیح بین ۰ و ۱٬۰۰۰٬۰۰۰ باشد';
const MSG_NOTE = 'یادداشت حداکثر ۲۰۰۰ نویسه است';
const MSG_TIME_REQUIRED = 'زمان را وارد کنید (صفر هم مجاز است)';
const MSG_HOURS = 'ساعت باید بین ۰ و ۲۴ باشد';
const MSG_MINUTES = 'دقیقه باید بین ۰ و ۵۹ باشد';
const MSG_TIME_RANGE = 'زمان باید بین ۰ و ۲۴ ساعت باشد';
const MSG_TIME_TOTAL = 'جمع زمان یک روز نمی‌تواند از ۲۴ ساعت بیشتر باشد';

export function fieldKey(
  taskId: number,
  field: 'amount' | CountField | 'hours' | 'minutes' | 'entry',
): string {
  return `${taskId}.${field}`;
}

function text(n: number | null | undefined): string {
  return n === null || n === undefined ? '' : String(n);
}

/**
 * Every key of the form, filled from the day's report (as Latin strings). A task with no entry (or a
 * day with no report) starts at `'0'`; a value the entry does not have is `''`, and so is the time of
 * a legacy entry (`minutes: null`), which the student must fill in to save.
 */
export function initialValues(tasks: Pick<StudentPlanTask, 'id'>[], report: Report | undefined): FieldValues {
  const entries = new Map<number, ReportEntry>((report?.entries ?? []).map((e) => [e.task_id, e]));
  const values: FieldValues = {};
  for (const task of tasks) {
    const entry = entries.get(task.id);
    if (entry === undefined) {
      for (const f of ['amount', ...COUNT_FIELDS, 'hours', 'minutes'] as const) {
        values[fieldKey(task.id, f)] = '0';
      }
      continue;
    }
    values[fieldKey(task.id, 'amount')] = text(entry.amount);
    for (const f of COUNT_FIELDS) values[fieldKey(task.id, f)] = text(entry[f]);
    values[fieldKey(task.id, 'hours')] =
      entry.minutes === null ? '' : String(Math.floor(entry.minutes / 60));
    values[fieldKey(task.id, 'minutes')] = entry.minutes === null ? '' : String(entry.minutes % 60);
  }
  values.note = report?.note ?? '';
  return values;
}

/** `toLatinDigits` drops these, which would turn «1,5» into 15; the form rejects them instead. */
const GROUPING = /[,٬،]/;

function amountError(raw: string): { value: number } | { error: string } {
  if (GROUPING.test(raw)) return { error: MSG_INVALID_NUMBER };
  const value = parseLatinNumber(raw);
  if (value === null) return { error: MSG_INVALID_NUMBER };
  const fraction = toLatinDigits(raw).trim().split('.')[1] ?? '';
  if (fraction.replace(/0+$/, '').length > 2) return { error: MSG_DECIMALS };
  if (value > AMOUNT_MAX) return { error: MSG_TOO_BIG };
  return { value };
}

function countError(raw: string): { value: number } | { error: string } {
  if (GROUPING.test(raw)) return { error: MSG_COUNT };
  const value = parseLatinNumber(raw);
  if (value === null || !Number.isInteger(value) || value > COUNT_MAX) return { error: MSG_COUNT };
  return { value };
}

function wholeNumber(raw: string): number | null {
  if (GROUPING.test(raw)) return null;
  const value = parseLatinNumber(raw);
  return value !== null && Number.isInteger(value) ? value : null;
}

/**
 * The minutes of «hours + minutes». An empty field counts as zero as long as the other one is filled;
 * both empty is an error on the minutes field. Hours are 0..24, minutes 0..59, the sum at most 24 hours.
 */
export function parseTime(
  hoursRaw: string,
  minutesRaw: string,
): { value: number } | { error: string; field: 'hours' | 'minutes' } {
  const h = hoursRaw.trim();
  const m = minutesRaw.trim();
  if (h === '' && m === '') return { error: MSG_TIME_REQUIRED, field: 'minutes' };
  const hours = h === '' ? 0 : wholeNumber(h);
  if (hours === null || hours > HOURS_MAX) return { error: MSG_HOURS, field: 'hours' };
  const minutes = m === '' ? 0 : wholeNumber(m);
  if (minutes === null || minutes > MINUTES_MAX) return { error: MSG_MINUTES, field: 'minutes' };
  const total = hours * 60 + minutes;
  if (total > DAY_MINUTES_MAX) return { error: MSG_TIME_RANGE, field: 'minutes' };
  return { value: total };
}

/** An input left empty or typed as a zero; anything else (even invalid text) is "filled in". */
function isZero(raw: string): boolean {
  if (raw === '') return true;
  return !GROUPING.test(raw) && parseLatinNumber(raw) === 0;
}

/**
 * The request body of the form, or the error of every invalid field. A task whose every value (amount
 * or counts, hours and minutes) is zero or empty is "not done" and left out of `entries`; any other
 * task needs its values and its time. `input` is set only when there is no error.
 */
export function buildReportInput(
  tasks: Pick<StudentPlanTask, 'id' | 'task_type'>[],
  values: FieldValues,
): { input?: ReportInput; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  const entries: ReportEntryInput[] = [];
  const get = (key: string) => (values[key] ?? '').trim();

  for (const task of tasks) {
    const isStudy = task.task_type === 'study';
    const valueFields: ('amount' | CountField)[] = isStudy ? ['amount'] : [...COUNT_FIELDS];
    const raws = [...valueFields, 'hours' as const, 'minutes' as const].map((f) =>
      get(fieldKey(task.id, f)),
    );
    if (raws.every(isZero)) continue;

    let amount = 0;
    const counts: number[] = [];
    let ok = true;

    if (isStudy) {
      const key = fieldKey(task.id, 'amount');
      const raw = get(key);
      if (raw === '') {
        errors[key] = MSG_AMOUNT_REQUIRED;
        ok = false;
      } else {
        const parsed = amountError(raw);
        if ('error' in parsed) {
          errors[key] = parsed.error;
          ok = false;
        } else {
          amount = parsed.value;
        }
      }
    } else {
      for (const f of COUNT_FIELDS) {
        const key = fieldKey(task.id, f);
        const raw = get(key);
        if (raw === '') {
          errors[key] = MSG_ALL_THREE;
          ok = false;
          continue;
        }
        const parsed = countError(raw);
        if ('error' in parsed) {
          errors[key] = parsed.error;
          ok = false;
        } else {
          counts.push(parsed.value);
        }
      }
    }

    const time = parseTime(get(fieldKey(task.id, 'hours')), get(fieldKey(task.id, 'minutes')));
    if ('error' in time) {
      errors[fieldKey(task.id, time.field)] = time.error;
      ok = false;
    }

    if (ok && 'value' in time) {
      if (isStudy) {
        entries.push({ task_id: task.id, amount, minutes: time.value });
      } else {
        const [correct = 0, wrong = 0, blank = 0] = counts;
        entries.push({ task_id: task.id, correct, wrong, blank, minutes: time.value });
      }
    }
  }

  if (Object.keys(errors).length === 0) {
    const total = entries.reduce((sum, e) => sum + e.minutes, 0);
    if (total > DAY_MINUTES_MAX) errors.minutes_total = MSG_TIME_TOTAL;
  }

  const note = (values.note ?? '').trim();
  if ([...note].length > NOTE_MAX_CHARS) errors.note = MSG_NOTE;

  if (Object.keys(errors).length > 0) return { errors };
  return { input: { note: note === '' ? null : note, entries }, errors };
}

const ENTRY_KEY = /^entries\[(\d+)\](?:\.(\w+))?$/;
const ENTRY_FIELDS: readonly string[] = ['amount', ...COUNT_FIELDS, 'minutes'];

/**
 * Splits a failed save into the message of each field (keyed like `FieldValues`, plus
 * `"<taskId>.entry"` for a whole task and `note`) and a message for the whole form.
 * `entries[i]` is resolved against the entries that were sent.
 */
export function mapServerErrors(
  err: unknown,
  sent: ReportInput,
): { fields: Record<string, string>; form: string | null } {
  if (!isApiError(err, 'validation_failed')) {
    return { fields: {}, form: studentErrorMessage(err) };
  }
  const raw = err.details.fields;
  const fields: Record<string, string> = {};
  const formMessages: string[] = [];
  const toForm = (message: string) => {
    formMessages.push(message);
  };

  if (typeof raw === 'object' && raw !== null) {
    for (const [key, reason] of Object.entries(raw)) {
      const message = fieldMessage(key, String(reason));
      const match = ENTRY_KEY.exec(key);
      if (match) {
        const entry = sent.entries[Number(match[1])];
        if (entry === undefined) {
          toForm(message);
          continue;
        }
        const field = match[2];
        const slot = field !== undefined && ENTRY_FIELDS.includes(field) ? field : 'entry';
        fields[`${entry.task_id}.${slot}`] = message;
      } else if (key === 'note') {
        fields.note = message;
      } else {
        toForm(message);
      }
    }
  }
  const form = formMessages[0] ?? (Object.keys(fields).length === 0 ? studentErrorMessage(err) : null);
  return { fields, form };
}
