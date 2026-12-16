import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { DayStatus, StatsDay, SubjectTime } from '../../api/types';
import { aStats } from '../../test/fixtures';
import { DailyMinutesChart } from './DailyMinutesChart';
import { DailyScoreChart } from './DailyScoreChart';
import { ScalePicker } from './ScalePicker';
import { StudyStatsView } from './StudyStatsView';
import { SubjectTimeChart } from './SubjectTimeChart';

function day(
  date: string,
  status: DayStatus,
  minutes: number | null,
  score: number | null = null,
): StatsDay {
  return { date, status, minutes, questions: 0, score_pct: score };
}

function subject(over: Partial<SubjectTime> = {}): SubjectTime {
  return {
    subject_id: 1,
    subject_name: 'ریاضی',
    minutes: 90,
    share_pct: 75,
    questions: 0,
    score_pct: null,
    amounts: [],
    ...over,
  };
}

function rowOf(name: string): HTMLElement {
  const row = screen.getAllByRole('row').find((r) => r.textContent?.includes(name));
  if (row === undefined) throw new Error(`no row with ${name}`);
  return row;
}

describe('DailyMinutesChart', () => {
  const days = [
    day('2026-10-03', 'recorded', 90),
    day('2026-10-04', 'recorded', null),
    day('2026-10-05', 'missing', null),
    day('2026-10-06', 'future', null),
  ];

  // Server-sourced totals that deliberately differ from the sum of `days` (90 minutes, 1 day).
  const server = { totalMinutes: 200, timedDays: 2 };

  it('summarises the server total, never a sum of the days, in the accessible name', () => {
    render(<DailyMinutesChart days={days} {...server} />);
    expect(screen.getByRole('img')).toHaveAttribute(
      'aria-label',
      'ساعت مطالعهٔ روزانه: جمع ۳ ساعت و ۲۰ دقیقه در ۲ روز با زمان ثبت‌شده',
    );
  });

  it('says «ثبت نشده» for an unknown total and never a zero', () => {
    render(<DailyMinutesChart days={days} totalMinutes={null} timedDays={0} />);
    const label = screen.getByRole('img').getAttribute('aria-label');
    expect(label).toContain('ثبت نشده');
    expect(label).not.toContain('۰ دقیقه');
    expect(label).not.toContain('۰ روز');
  });

  it('draws one bar for the known-time day and leaves a gap for an unknown one', () => {
    const { container } = render(<DailyMinutesChart days={days} {...server} />);
    const bars = container.querySelectorAll('rect.chart-bar');
    expect(bars).toHaveLength(1);
    expect(bars[0]).toHaveAttribute('data-date', '2026-10-03');
  });

  it('says in the table why a day has no time', () => {
    render(<DailyMinutesChart days={days} {...server} />);
    expect(screen.getByRole('table', { name: 'ساعت مطالعهٔ هر روز' })).toBeInTheDocument();
    expect(rowOf('۱۲ مهر')).toHaveTextContent('ثبت نشده');
    expect(rowOf('۱۳ مهر')).toHaveTextContent('گزارش نداده');
    expect(rowOf('۱۴ مهر')).toHaveTextContent('—');
    expect(rowOf('۱۱ مهر')).toHaveTextContent('۱ ساعت و ۳۰ دقیقه');
  });

  it('draws the first day at the right', () => {
    const { container } = render(
      <DailyMinutesChart
        days={[day('2026-10-03', 'recorded', 60), day('2026-10-04', 'recorded', 60)]}
        {...server}
      />,
    );
    const [first, second] = Array.from(container.querySelectorAll('rect.chart-bar'));
    expect(first).toHaveAttribute('data-date', '2026-10-03');
    expect(Number(first?.getAttribute('x'))).toBeGreaterThan(Number(second?.getAttribute('x')));
  });

  it('never shows a zero for a day without known time', () => {
    render(<DailyMinutesChart days={days} {...server} />);
    expect(rowOf('۱۲ مهر')).not.toHaveTextContent('۰ دقیقه');
  });
});

describe('SubjectTimeChart', () => {
  it('draws one bar per subject in the given order and lists them in a table', () => {
    const subjects = [
      subject({ subject_id: 1, subject_name: 'ریاضی', minutes: 90, share_pct: 75 }),
      subject({ subject_id: 2, subject_name: 'فیزیک', minutes: 30, share_pct: 25 }),
    ];
    const { container } = render(<SubjectTimeChart subjects={subjects} />);
    const bars = container.querySelectorAll('rect.chart-bar-subject');
    expect(bars).toHaveLength(2);
    expect(bars[0]).toHaveAttribute('data-subject', '1');
    expect(bars[1]).toHaveAttribute('data-subject', '2');
    expect(screen.getByRole('img').getAttribute('aria-label')).toContain(
      'ریاضی · ۱ ساعت و ۳۰ دقیقه · ۷۵٪',
    );
    const row = rowOf('ریاضی');
    expect(within(row).getAllByRole('cell').map((c) => c.textContent)).toEqual([
      '۱ ساعت و ۳۰ دقیقه',
      '۷۵٪',
    ]);
  });

  it('shows a dash for a missing share and no bar for an unknown time', () => {
    const subjects = [
      subject({ subject_id: 1, subject_name: 'ریاضی', minutes: 90, share_pct: null }),
      subject({ subject_id: 2, subject_name: 'فیزیک', minutes: null, share_pct: null }),
    ];
    const { container } = render(<SubjectTimeChart subjects={subjects} />);
    expect(rowOf('ریاضی')).toHaveTextContent('—');
    expect(rowOf('فیزیک')).toHaveTextContent('ثبت نشده');
    expect(rowOf('فیزیک')).not.toHaveTextContent('۰ دقیقه');
    const bars = container.querySelectorAll('rect.chart-bar-subject');
    expect(bars).toHaveLength(1);
    expect(bars[0]).toHaveAttribute('data-subject', '1');
  });

  it('places the time label to the left of the bar with RTL start alignment so text never overlaps the bar', () => {
    const subjects = [
      subject({ subject_id: 1, subject_name: 'ریاضی', minutes: 160, share_pct: 100 }),
    ];
    const { container } = render(<SubjectTimeChart subjects={subjects} />);
    const svg = container.querySelector('svg');
    expect(svg).toHaveAttribute('direction', 'rtl');
    const bar = container.querySelector('rect.chart-bar-subject');
    const valueLabel = Array.from(container.querySelectorAll('text.chart-label')).find(
      (el) => el.textContent === '۲ ساعت و ۴۰ دقیقه',
    );
    expect(bar).not.toBeNull();
    expect(valueLabel).toBeDefined();
    expect(valueLabel).toHaveAttribute('text-anchor', 'start');
    expect(Number(valueLabel?.getAttribute('x'))).toBeLessThanOrEqual(
      Number(bar?.getAttribute('x')) - 6,
    );
    expect(Number(valueLabel?.getAttribute('x'))).toBeGreaterThanOrEqual(120);
  });

  it('says so and draws nothing when there are no subjects', () => {
    const { container } = render(<SubjectTimeChart subjects={[]} />);
    expect(screen.getByText('زمانی ثبت نشده است.')).toBeInTheDocument();
    expect(container.querySelector('svg')).toBeNull();
  });
});

describe('DailyScoreChart', () => {
  const days = [
    day('2026-10-03', 'recorded', 30, 50),
    day('2026-10-04', 'recorded', 30, null),
    day('2026-10-05', 'recorded', 30, 60),
  ];

  it('breaks the line at a day without a test and draws no dot there', () => {
    const { container } = render(<DailyScoreChart days={days} />);
    expect(container.querySelectorAll('polyline.chart-line-score')).toHaveLength(2);
    expect(container.querySelectorAll('circle.chart-dot-score')).toHaveLength(2);
  });

  it('names the last known score and explains a day without a test', () => {
    render(<DailyScoreChart days={days} />);
    expect(screen.getByRole('img')).toHaveAttribute(
      'aria-label',
      'درصد تست روزانه؛ آخرین روز: ۶۰٪',
    );
    expect(rowOf('۱۲ مهر')).toHaveTextContent('تستی زده نشده');
    expect(rowOf('۱۱ مهر')).toHaveTextContent('۵۰٪');
  });

  it('says so and draws nothing when no day had a test', () => {
    const { container } = render(
      <DailyScoreChart days={[day('2026-10-03', 'recorded', 30, null)]} />,
    );
    expect(screen.getByText('در این بازه تستی زده نشده است.')).toBeInTheDocument();
    expect(container.querySelector('svg')).toBeNull();
  });
});

describe('StudyStatsView', () => {
  it('shows the payload numbers as they are, not sums of its days', () => {
    render(<StudyStatsView stats={aStats({ total_minutes: 200, avg_minutes: 100 })} />);
    expect(screen.getByText('۲ روز ثبت‌شده از ۵ روز')).toBeInTheDocument();
    const summary = screen.getByRole('region', { name: 'خلاصهٔ بازه' });
    expect(summary).toHaveTextContent('۳ ساعت و ۲۰ دقیقه');
    expect(summary).not.toHaveTextContent('۲ ساعت و ۳۰ دقیقه');
    expect(summary).toHaveTextContent('میانگین روزانه');
    expect(summary).toHaveTextContent('۱ ساعت و ۴۰ دقیقه');
    expect(screen.getByRole('img', { name: /ساعت مطالعهٔ روزانه/ })).toHaveAttribute(
      'aria-label',
      'ساعت مطالعهٔ روزانه: جمع ۳ ساعت و ۲۰ دقیقه در ۲ روز با زمان ثبت‌شده',
    );
  });

  it('says «ثبت نشده» for an unknown total instead of zero', () => {
    render(
      <StudyStatsView
        stats={aStats({ total_minutes: null, avg_minutes: null, timed_days: 0 })}
      />,
    );
    const summary = screen.getByRole('region', { name: 'خلاصهٔ بازه' });
    expect(summary).toHaveTextContent('ثبت نشده');
    expect(summary).not.toHaveTextContent('۰ دقیقه');
  });

  it('lists the entries of a single day with each task time', () => {
    render(
      <StudyStatsView
        stats={aStats({
          scale: 'day',
          from: '2026-10-07',
          to: '2026-10-07',
          days: [day('2026-10-07', 'recorded', 75)],
          entries: [
            {
              task_id: 100,
              subject_id: 10,
              subject_name: 'ریاضی',
              title: 'فصل ۲ مشتق',
              task_type: 'study',
              unit: 'page',
              amount: 12.5,
              correct: null,
              wrong: null,
              blank: null,
              minutes: 45,
            },
            {
              task_id: 101,
              subject_id: 11,
              subject_name: 'فیزیک',
              title: 'تست فصل ۱',
              task_type: 'test',
              unit: 'question',
              amount: null,
              correct: 10,
              wrong: 2,
              blank: 1,
              minutes: null,
            },
          ],
        })}
      />,
    );
    const list = screen.getByRole('list', { name: 'کارهای این روز' });
    const items = within(list).getAllByRole('listitem');
    expect(items).toHaveLength(2);
    expect(items[0]).toHaveTextContent('فصل ۲ مشتق');
    expect(items[0]).toHaveTextContent('۴۵ دقیقه');
    expect(items[0]).toHaveTextContent('۱۲٫۵ صفحه');
    expect(items[1]).toHaveTextContent('ثبت نشده');
  });
});

describe('ScalePicker', () => {
  it('marks the current scale and shows the Jalali range', () => {
    render(<ScalePicker scale="week" stats={aStats()} onChange={() => {}} />);
    expect(screen.getByRole('button', { name: 'هفته' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'روز' })).toHaveAttribute('aria-pressed', 'false');
    expect(screen.getByRole('button', { name: 'ماه' })).toHaveAttribute('aria-pressed', 'false');
    expect(screen.getByRole('heading', { level: 2 })).toHaveTextContent(
      '۱۱ مهر ۱۴۰۵ تا ۱۷ مهر ۱۴۰۵',
    );
  });

  it('shows the Jalali month name for a month', () => {
    render(
      <ScalePicker
        scale="month"
        stats={aStats({ scale: 'month', from: '2026-09-23', to: '2026-10-22' })}
        onChange={() => {}}
      />,
    );
    expect(screen.getByRole('heading', { level: 2 })).toHaveTextContent('مهر ۱۴۰۵');
  });

  it('steps to the neighbouring range', async () => {
    const onChange = vi.fn();
    const user = userEvent.setup();
    render(<ScalePicker scale="week" stats={aStats({ today: '2026-10-20' })} onChange={onChange} />);
    await user.click(screen.getByRole('button', { name: 'قبلی' }));
    expect(onChange).toHaveBeenLastCalledWith('week', '2026-10-02');
    await user.click(screen.getByRole('button', { name: 'بعدی' }));
    expect(onChange).toHaveBeenLastCalledWith('week', '2026-10-10');
  });

  it('cannot step past today', () => {
    render(<ScalePicker scale="week" stats={aStats()} onChange={() => {}} />);
    expect(screen.getByRole('button', { name: 'بعدی' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'قبلی' })).toBeEnabled();
  });

  it('switches scale on the day it already shows', async () => {
    const onChange = vi.fn();
    const user = userEvent.setup();
    render(<ScalePicker scale="week" stats={aStats()} onChange={onChange} />);
    await user.click(screen.getByRole('button', { name: 'ماه' }));
    expect(onChange).toHaveBeenCalledWith('month', '2026-10-08');
  });
});
