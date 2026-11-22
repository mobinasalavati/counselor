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
 * `"<taskId>.wrong"`, `"<taskId>.blank"` and `note`. An empty string means "not reported", `"0"` a zero.
 */
export type FieldValues = Record<string, string>;

export const NOTE_MAX_CHARS = 2000;
const AMOUNT_MAX = 99_999_999.99;
const COUNT_MAX = 1_000_000;

const COUNT_FIELDS = ['correct', 'wrong', 'blank'] as const;
type CountField = (typeof COUNT_FIELDS)[number];

const MSG_INVALID_NUMBER = 'عدد نامعتبر است';
const MSG_DECIMALS = 'حداکثر دو رقم اعشار مجاز است';
const MSG_TOO_BIG = 'عدد بیش از حد بزرگ است';
const MSG_ALL_THREE = 'هر سه مقدار را وارد کنید (صفر هم مجاز است)';
const MSG_COUNT = 'باید عدد صحیح بین ۰ و ۱٬۰۰۰٬۰۰۰ باشد';
const MSG_NOTE = 'یادداشت حداکثر ۲۰۰۰ نویسه است';

export function fieldKey(taskId: number, field: 'amount' | CountField | 'entry'): string {
  return `${taskId}.${field}`;
}

function text(n: number | null | undefined): string {
  return n === null || n === undefined ? '' : String(n);
}

/** Every key of the form, filled from the day's report (as Latin strings) and `''` where it has no value. */
export function initialValues(tasks: StudentPlanTask[], report: Report | undefined): FieldValues {
  const entries = new Map<number, ReportEntry>((report?.entries ?? []).map((e) => [e.task_id, e]));
  const values: FieldValues = {};
  for (const task of tasks) {
    const entry = entries.get(task.id);
    values[fieldKey(task.id, 'amount')] = text(entry?.amount);
    for (const f of COUNT_FIELDS) values[fieldKey(task.id, f)] = text(entry?.[f]);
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

/**
 * The request body of the form, or the error of every invalid field. A blank task is left out of
 * `entries` (not reported); a zero is an entry. `input` is set only when there is no error.
 */
export function buildReportInput(
  tasks: StudentPlanTask[],
  values: FieldValues,
): { input?: ReportInput; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  const entries: ReportEntryInput[] = [];
  const get = (key: string) => (values[key] ?? '').trim();

  for (const task of tasks) {
    if (task.task_type === 'study') {
      const key = fieldKey(task.id, 'amount');
      const raw = get(key);
      if (raw === '') continue;
      const parsed = amountError(raw);
      if ('error' in parsed) errors[key] = parsed.error;
      else entries.push({ task_id: task.id, amount: parsed.value });
      continue;
    }

    const raws = COUNT_FIELDS.map((f) => get(fieldKey(task.id, f)));
    if (raws.every((r) => r === '')) continue;
    const counts: number[] = [];
    let ok = true;
    COUNT_FIELDS.forEach((f, i) => {
      const key = fieldKey(task.id, f);
      const raw = raws[i] ?? '';
      if (raw === '') {
        errors[key] = MSG_ALL_THREE;
        ok = false;
        return;
      }
      const parsed = countError(raw);
      if ('error' in parsed) {
        errors[key] = parsed.error;
        ok = false;
      } else {
        counts.push(parsed.value);
      }
    });
    if (ok) {
      const [correct = 0, wrong = 0, blank = 0] = counts;
      entries.push({ task_id: task.id, correct, wrong, blank });
    }
  }

  const note = (values.note ?? '').trim();
  if ([...note].length > NOTE_MAX_CHARS) errors.note = MSG_NOTE;

  if (Object.keys(errors).length > 0) return { errors };
  return { input: { note: note === '' ? null : note, entries }, errors };
}

const ENTRY_KEY = /^entries\[(\d+)\](?:\.(\w+))?$/;
const ENTRY_FIELDS: readonly string[] = ['amount', ...COUNT_FIELDS];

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
