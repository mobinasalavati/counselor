import type { ReactNode } from 'react';
import { Link } from 'react-router';
import type { ActivePlanStatus, DashboardCard as CardData } from '../../api/types';
import { JalaliDate } from '../../components/JalaliDate';
import { Pct } from '../../components/Num';
import { StatusChip } from '../../components/StatusChip';
import { formatCount } from '../../lib/format';
import { type CardView, describeActivePlan } from './cardView';

function clampPct(n: number): number {
  return Math.min(100, Math.max(0, n));
}

function examText(days: number | null): string | null {
  if (days === null) return null;
  if (days < 0) return 'کنکور برگزار شده است';
  if (days === 0) return 'کنکور امروز است';
  return `${formatCount(days)} روز تا کنکور`;
}

function daysToEndText(days: number): string {
  if (days <= 0) return 'امروز آخرین روز برنامه است';
  return `${formatCount(days)} روز تا پایان برنامه`;
}

function RunningBody({
  plan,
  view,
}: {
  plan: ActivePlanStatus;
  view: Extract<CardView, { kind: 'running' }>;
}) {
  const recolorNote =
    view.todayPending &&
    (plan.status_color === 'yellow' || plan.status_color === 'red');
  return (
    <>
      <p className="dash-day muted">
        {`روز ${formatCount(view.day)} از ${formatCount(view.planDays)}`}
      </p>
      <div className="dash-progress">
        <p className="dash-line">
          <span>پیشرفت کل: </span>
          <Pct value={plan.overall_completion_pct} />
          <span className="muted"> · مورد انتظار تا امروز: </span>
          <Pct value={plan.expected_pct} />
        </p>
        <div className="dash-bar" aria-hidden="true">
          <div
            className="dash-bar-fill"
            style={{ inlineSize: `${clampPct(plan.overall_completion_pct)}%` }}
          />
          <div
            className="dash-bar-marker"
            style={{ insetInlineStart: `${clampPct(plan.expected_pct)}%` }}
          />
        </div>
      </div>
      <p className="dash-line">
        <span>پایبندی: </span>
        <Pct value={plan.adherence_pct} />
        <span className="muted"> — </span>
        <span className="muted">
          {view.firstDayWithoutReport
            ? 'روز اول — هنوز گزارشی ثبت نشده'
            : `${formatCount(plan.reported_days)} از ${formatCount(plan.elapsed_days)} روز گزارش داده`}
        </span>
      </p>
      <p className="dash-status">
        <StatusChip color={plan.status_color} />
        {view.todayPending ? (
          <span className="badge badge-pending">گزارش امروز هنوز ثبت نشده</span>
        ) : null}
      </p>
      {recolorNote ? (
        <p className="muted dash-note">رنگ پس از ثبت گزارش امروز دوباره محاسبه می‌شود</p>
      ) : null}
      <p className="muted">{daysToEndText(plan.days_to_end)}</p>
      <p>
        <Link to={`/plans/${plan.plan_id}`}>مشاهدهٔ برنامه</Link>
      </p>
    </>
  );
}

export function DashboardCard({
  card,
  today,
  pinLocked,
}: {
  card: CardData;
  today: string;
  pinLocked: boolean;
}) {
  const plan = card.active_plan;
  const view = describeActivePlan(plan, today);
  const exam = examText(card.days_to_exam);

  let body: ReactNode;
  if (plan === null || view.kind === 'no_plan') {
    body = (
      <p>
        <span className="muted">برنامهٔ فعالی ندارد</span>{' '}
        <Link to={`/students/${card.student_id}`}>ساخت برنامه</Link>
      </p>
    );
  } else if (view.kind === 'not_started') {
    body = (
      <>
        <p className="dash-status">
          <StatusChip color={null} />
        </p>
        <p className="muted">
          آغاز: <JalaliDate iso={view.startsOn} />
        </p>
        <p>
          <Link to={`/plans/${plan.plan_id}`}>مشاهدهٔ برنامه</Link>
        </p>
      </>
    );
  } else if (view.kind === 'ready_to_close') {
    body = (
      <>
        <p className="dash-status">
          <Link className="badge badge-ready" to={`/plans/${plan.plan_id}`}>
            آمادهٔ بستن
          </Link>
          {plan.status_color === null ? null : <StatusChip color={plan.status_color} />}
        </p>
        <p className="muted">
          پایان برنامه: <JalaliDate iso={view.endedOn} />
        </p>
      </>
    );
  } else {
    body = <RunningBody plan={plan} view={view} />;
  }

  return (
    <li className="card dash-card">
      <h2 className="dash-name">
        <Link to={`/students/${card.student_id}`}>{card.name}</Link>
      </h2>
      <p className="muted dash-meta">
        {[card.track, card.grade].filter(Boolean).join(' · ')}
        {card.target_rank === null ? '' : ` · رتبهٔ هدف ${formatCount(card.target_rank)}`}
      </p>
      {exam === null && !pinLocked ? null : (
        <p className="dash-flags">
          {exam === null ? null : <span className="badge">{exam}</span>}
          {pinLocked ? <span className="badge badge-locked">PIN قفل است</span> : null}
        </p>
      )}
      {body}
    </li>
  );
}
