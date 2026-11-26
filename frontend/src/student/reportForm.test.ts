import { describe, expect, it } from 'vitest';
import { ApiError } from '../api/client';
import type { ReportInput } from '../api/types';
import { aReport, aStudentPlan } from '../test/fixtures';
import { buildReportInput, initialValues, mapServerErrors } from './reportForm';

const TASKS = aStudentPlan().tasks;

function values(over: Record<string, string> = {}) {
  return { ...initialValues(TASKS, undefined), ...over };
}

const COUNTS = 'باید عدد صحیح بین ۰ و ۱٬۰۰۰٬۰۰۰ باشد';
const TIME_REQUIRED = 'زمان را وارد کنید (صفر هم مجاز است)';

describe('initialValues', () => {
  it('has every key at zero without a report', () => {
    expect(initialValues(TASKS, undefined)).toEqual({
      '100.amount': '0',
      '100.correct': '0',
      '100.wrong': '0',
      '100.blank': '0',
      '100.hours': '0',
      '100.minutes': '0',
      '101.amount': '0',
      '101.correct': '0',
      '101.wrong': '0',
      '101.blank': '0',
      '101.hours': '0',
      '101.minutes': '0',
      note: '',
    });
  });

  it('fills the values of the report as Latin strings and keeps zero', () => {
    const report = aReport({
      entries: [
        { task_id: 100, amount: 12.5, correct: null, wrong: null, blank: null, minutes: 95 },
        { task_id: 101, amount: null, correct: 10, wrong: 0, blank: 2, minutes: 0 },
      ],
      note: 'خوب',
    });
    const v = initialValues(TASKS, report);
    expect(v['100.amount']).toBe('12.5');
    expect(v['100.hours']).toBe('1');
    expect(v['100.minutes']).toBe('35');
    expect(v['101.correct']).toBe('10');
    expect(v['101.wrong']).toBe('0');
    expect(v['101.blank']).toBe('2');
    expect(v['101.hours']).toBe('0');
    expect(v['101.minutes']).toBe('0');
    expect(v.note).toBe('خوب');
  });

  it('leaves the time empty for a legacy entry without minutes', () => {
    const report = aReport({
      entries: [{ task_id: 100, amount: 12.5, correct: null, wrong: null, blank: null, minutes: null }],
    });
    const v = initialValues(TASKS, report);
    expect(v['100.hours']).toBe('');
    expect(v['100.minutes']).toBe('');
  });

  it('starts a task without an entry at zero', () => {
    const report = aReport({
      entries: [{ task_id: 100, amount: 12.5, correct: null, wrong: null, blank: null, minutes: 30 }],
      note: 'خوب',
    });
    const v = initialValues(TASKS, report);
    expect(v['100.amount']).toBe('12.5');
    expect(v['101.correct']).toBe('0');
    expect(v['101.hours']).toBe('0');
    expect(v.note).toBe('خوب');
  });

  it('round-trips through buildReportInput', () => {
    const report = aReport({
      entries: [
        { task_id: 100, amount: 0, correct: null, wrong: null, blank: null, minutes: 45 },
        { task_id: 101, amount: null, correct: 10, wrong: 0, blank: 2, minutes: 90 },
      ],
      note: null,
    });
    const built = buildReportInput(TASKS, initialValues(TASKS, report));
    expect(built.errors).toEqual({});
    expect(built.input).toEqual({
      note: null,
      entries: [
        { task_id: 100, amount: 0, minutes: 45 },
        { task_id: 101, correct: 10, wrong: 0, blank: 2, minutes: 90 },
      ],
    });
  });
});

describe('buildReportInput', () => {
  it('omits a task whose every value is zero, and one that is empty', () => {
    const zero = buildReportInput(TASKS, values());
    expect(zero.errors).toEqual({});
    expect(zero.input).toEqual({ note: null, entries: [] });
    const empty = buildReportInput(TASKS, {
      ...values(),
      '100.amount': '',
      '100.hours': '',
      '100.minutes': '',
    });
    expect(empty.input).toEqual({ note: null, entries: [] });
  });

  it('sends the amount with the time in minutes', () => {
    const { input, errors } = buildReportInput(
      TASKS,
      values({ '100.amount': '10', '100.hours': '1', '100.minutes': '30' }),
    );
    expect(errors).toEqual({});
    expect(input?.entries).toEqual([{ task_id: 100, amount: 10, minutes: 90 }]);
  });

  it('keeps a task that has only a time, with a zero amount', () => {
    const { input } = buildReportInput(TASKS, values({ '100.minutes': '20' }));
    expect(input?.entries).toEqual([{ task_id: 100, amount: 0, minutes: 20 }]);
  });

  it('keeps a test task with zero counts and a time', () => {
    const { input } = buildReportInput(TASKS, values({ '101.minutes': '20' }));
    expect(input?.entries).toEqual([
      { task_id: 101, correct: 0, wrong: 0, blank: 0, minutes: 20 },
    ]);
  });

  it('reads Persian digits and the Persian decimal separator', () => {
    const { input } = buildReportInput(
      TASKS,
      values({ '100.amount': '۲٫۵', '100.hours': '۱', '100.minutes': '۳۰' }),
    );
    expect(input?.entries).toEqual([{ task_id: 100, amount: 2.5, minutes: 90 }]);
  });

  it('asks for the time when both fields are empty on a non-zero task', () => {
    const { input, errors } = buildReportInput(
      TASKS,
      values({ '100.amount': '5', '100.hours': '', '100.minutes': '' }),
    );
    expect(input).toBeUndefined();
    expect(errors).toEqual({ '100.minutes': TIME_REQUIRED });
  });

  it('treats one empty time field as zero when the other is filled', () => {
    const { input } = buildReportInput(
      TASKS,
      values({ '100.amount': '5', '100.hours': '2', '100.minutes': '' }),
    );
    expect(input?.entries).toEqual([{ task_id: 100, amount: 5, minutes: 120 }]);
  });

  it('bounds the time: minutes 0..59, hours 0..24, at most 24 hours together', () => {
    const base = { '100.amount': '5' };
    expect(
      buildReportInput(TASKS, values({ ...base, '100.hours': '0', '100.minutes': '60' })).errors,
    ).toEqual({ '100.minutes': 'دقیقه باید بین ۰ و ۵۹ باشد' });
    expect(
      buildReportInput(TASKS, values({ ...base, '100.hours': '25', '100.minutes': '0' })).errors,
    ).toEqual({ '100.hours': 'ساعت باید بین ۰ و ۲۴ باشد' });
    expect(
      buildReportInput(TASKS, values({ ...base, '100.hours': '24', '100.minutes': '1' })).errors,
    ).toEqual({ '100.minutes': 'زمان باید بین ۰ و ۲۴ ساعت باشد' });
    expect(
      buildReportInput(TASKS, values({ ...base, '100.hours': '24', '100.minutes': '0' })).errors,
    ).toEqual({});
    for (const bad of ['1.5', '-1', 'x']) {
      expect(
        buildReportInput(TASKS, values({ ...base, '100.hours': bad, '100.minutes': '0' })).errors,
      ).toEqual({ '100.hours': 'ساعت باید بین ۰ و ۲۴ باشد' });
    }
  });

  it('rejects a day that adds up to more than 24 hours', () => {
    const { input, errors } = buildReportInput(
      TASKS,
      values({
        '100.amount': '5',
        '100.hours': '13',
        '101.correct': '1',
        '101.hours': '13',
      }),
    );
    expect(input).toBeUndefined();
    expect(errors).toEqual({ minutes_total: 'جمع زمان یک روز نمی‌تواند از ۲۴ ساعت بیشتر باشد' });
  });

  it('keeps a zero amount as an entry when the time is not zero', () => {
    const { input } = buildReportInput(TASKS, values({ '100.amount': '0', '100.minutes': '5' }));
    expect(input?.entries).toEqual([{ task_id: 100, amount: 0, minutes: 5 }]);
  });

  it('rejects more than two decimals, negatives, text and huge numbers', () => {
    const decimals = buildReportInput(TASKS, values({ '100.amount': '12.345' }));
    expect(decimals.errors).toEqual({ '100.amount': 'حداکثر دو رقم اعشار مجاز است' });
    expect(decimals.input).toBeUndefined();
    for (const bad of ['-1', 'abc', '1,,x', '.5']) {
      expect(buildReportInput(TASKS, values({ '100.amount': bad })).errors).toEqual({
        '100.amount': 'عدد نامعتبر است',
      });
    }
    expect(buildReportInput(TASKS, values({ '100.amount': '100000000' })).errors).toEqual({
      '100.amount': 'عدد بیش از حد بزرگ است',
    });
    expect(buildReportInput(TASKS, values({ '100.amount': '99999999.99' })).errors).toEqual({});
  });

  it('rejects a comma or grouping separator instead of silently dropping it', () => {
    for (const bad of ['1,5', '1٬5', '۱،۵']) {
      expect(buildReportInput(TASKS, values({ '100.amount': bad })).errors).toEqual({
        '100.amount': 'عدد نامعتبر است',
      });
      expect(
        buildReportInput(TASKS, values({ '101.correct': bad, '101.wrong': '0', '101.blank': '0' }))
          .errors,
      ).toEqual({ '101.correct': COUNTS });
    }
    const ok = buildReportInput(TASKS, values({ '100.amount': '۱٫۵' }));
    expect(ok.errors).toEqual({});
    expect(ok.input?.entries).toEqual([{ task_id: 100, amount: 1.5, minutes: 0 }]);
  });

  it('builds a test entry from three filled counts, zero included', () => {
    const { input } = buildReportInput(
      TASKS,
      values({ '101.correct': '۳۰', '101.wrong': '0', '101.blank': '5' }),
    );
    expect(input?.entries).toEqual([
      { task_id: 101, correct: 30, wrong: 0, blank: 5, minutes: 0 },
    ]);
  });

  it('asks for all three counts when only some are filled', () => {
    const { input, errors } = buildReportInput(
      TASKS,
      values({ '101.correct': '30', '101.wrong': '', '101.blank': '' }),
    );
    expect(input).toBeUndefined();
    expect(errors).toEqual({
      '101.wrong': 'هر سه مقدار را وارد کنید (صفر هم مجاز است)',
      '101.blank': 'هر سه مقدار را وارد کنید (صفر هم مجاز است)',
    });
  });

  it('rejects a non-integer count and a count above one million', () => {
    const half = buildReportInput(
      TASKS,
      values({ '101.correct': '2.5', '101.wrong': '0', '101.blank': '0' }),
    );
    expect(half.errors).toEqual({ '101.correct': COUNTS });
    const big = buildReportInput(
      TASKS,
      values({ '101.correct': '1000001', '101.wrong': '0', '101.blank': '0' }),
    );
    expect(big.errors).toEqual({ '101.correct': COUNTS });
    const edge = buildReportInput(
      TASKS,
      values({ '101.correct': '1000000', '101.wrong': '0', '101.blank': '0' }),
    );
    expect(edge.errors).toEqual({});
  });

  it('keeps entries in task order', () => {
    const { input } = buildReportInput(
      TASKS,
      values({ '101.correct': '1', '101.wrong': '2', '101.blank': '3', '100.amount': '4' }),
    );
    expect(input?.entries.map((e) => e.task_id)).toEqual([100, 101]);
  });

  it('trims the note and turns blank into null', () => {
    expect(buildReportInput(TASKS, values({ note: '  ' })).input?.note).toBeNull();
    expect(buildReportInput(TASKS, values({ note: '  سلام  ' })).input?.note).toBe('سلام');
  });

  it('rejects a note over 2000 characters, counting code points', () => {
    const ok = buildReportInput(TASKS, values({ note: '😀'.repeat(2000) }));
    expect(ok.errors).toEqual({});
    const tooLong = buildReportInput(TASKS, values({ note: 'ا'.repeat(2001) }));
    expect(tooLong.errors).toEqual({ note: 'یادداشت حداکثر ۲۰۰۰ نویسه است' });
    expect(tooLong.input).toBeUndefined();
  });
});

function validation(fields: Record<string, string>): ApiError {
  return new ApiError(400, 'validation_failed', 'x', { fields });
}

const SENT: ReportInput = {
  note: null,
  entries: [
    { task_id: 101, correct: 1, wrong: 2, blank: 3, minutes: 10 },
    { task_id: 100, amount: 4, minutes: 20 },
  ],
};

describe('mapServerErrors', () => {
  it('maps entry fields back to the task that was sent at that index', () => {
    const out = mapServerErrors(
      validation({
        'entries[0].amount': 'invalid_number',
        'entries[1]': 'shape_mismatch',
        date: 'too_old',
      }),
      SENT,
    );
    expect(out.fields['101.amount']).toBe('عدد نامعتبر است (نامنفی، حداکثر دو رقم اعشار)');
    expect(out.fields['100.entry']).toBe('مقادیر با نوع تسک سازگار نیست');
    expect(out.form).toBe('مهلت ثبت این روز تمام شده است');
  });

  it('maps the minutes of an entry to the minutes field of its task', () => {
    const out = mapServerErrors(validation({ 'entries[0].minutes': 'invalid_minutes' }), SENT);
    expect(out.fields).toEqual({ '101.minutes': 'زمان باید بین ۰ و ۲۴ ساعت باشد' });
  });

  it('sends a too-long day to the form message', () => {
    const out = mapServerErrors(validation({ entries: 'too_many_minutes' }), SENT);
    expect(out.form).toBe('جمع زمان یک روز نمی‌تواند از ۲۴ ساعت بیشتر باشد');
  });

  it('maps task_id, note and entries', () => {
    const out = mapServerErrors(
      validation({ 'entries[1].task_id': 'unknown_task', note: 'too_long', entries: 'too_many' }),
      SENT,
    );
    expect(out.fields['100.entry']).toBe('این تسک در برنامهٔ فعال شما نیست');
    expect(out.fields.note).toBe('طولانی‌تر از حد مجاز است');
    expect(out.form).toBe('تعداد موارد بیش از حد مجاز است');
  });

  it('sends an unknown index to the form message', () => {
    const out = mapServerErrors(validation({ 'entries[9].amount': 'invalid_number' }), SENT);
    expect(out.fields).toEqual({});
    expect(out.form).not.toBeNull();
  });

  it('uses the student wording for any other error', () => {
    const out = mapServerErrors(new ApiError(409, 'plan_not_active', 'x', {}), SENT);
    expect(out).toEqual({
      fields: {},
      form: 'در حال حاضر برنامهٔ فعالی ندارید؛ گزارش ثبت نشد.',
    });
    expect(mapServerErrors(new Error('boom'), SENT).form).toBe('خطای ناشناخته');
  });
});
