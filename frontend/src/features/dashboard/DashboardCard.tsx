import type { ReactNode } from 'react';
import { Link } from 'react-router';
import type { ActivePlanStatus, DashboardCard as CardData } from '../../api/types';
import { JalaliDate } from '../../components/JalaliDate';
import { Pct } from '../../components/Num';
import { StatusChip } from '../../components/StatusChip';
import { AppIcon } from '../../components/AppIcon';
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
        <AppIcon name="calendar" />{`روز ${formatCount(view.day)} از ${formatCount(view.planDays)}`}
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
      <p className="dash-line dash-adherence">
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
      <p className="muted dash-deadline"><AppIcon name="calendar" />{daysToEndText(plan.days_to_end)}</p>
      <p className="dash-card-action">
        <Link className="btn btn-quiet" to={`/plans/${plan.plan_id}`}>مشاهدهٔ برنامه<AppIcon name="arrow" /></Link>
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
      <div className="dash-no-plan">
        <span className="dash-no-plan-icon"><AppIcon name="book" /></span>
        <p className="muted">برنامهٔ فعالی ندارد</p>
        <Link className="btn btn-quiet" to={`/students/${card.student_id}/plans`}>ساخت برنامه<AppIcon name="arrow" /></Link>
      </div>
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
        <p className="dash-card-action">
          <Link className="btn btn-quiet" to={`/plans/${plan.plan_id}`}>مشاهدهٔ برنامه<AppIcon name="arrow" /></Link>
        </p>
      </>
    );
  } else if (view.kind === 'ended') {
    body = <><p className="badge">بازهٔ برنامه تمام شده؛ منتظر تعیین تکلیف گزارش‌ها</p><p className="muted">پایان برنامه: <JalaliDate iso={view.endedOn} /></p><Link className="btn btn-quiet" to={`/students/${card.student_id}/reports?settings=1`}>تعیین تکلیف گزارش‌ها</Link></>;
  } else if (view.kind === 'ready_to_close') {
    body = (
      <>
        <p className="dash-status">
          <Link className="badge badge-ready dash-ready-action" to={`/plans/${plan.plan_id}`}>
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
    <li className="card dash-card" data-status={plan?.status_color ?? 'none'}>
      <div className="dash-student-heading">
        <span className="dash-avatar" aria-hidden="true">{card.name.trim().slice(0, 1)}</span>
        <div>
          <h3 className="dash-name">
            <Link to={`/students/${card.student_id}`}>{card.name}</Link>
          </h3>
          <p className="muted dash-meta">
            {[card.track, card.grade].filter(Boolean).join(' · ')}
            {card.target_rank === null ? '' : ` · رتبهٔ هدف ${formatCount(card.target_rank)}`}
          </p>
        </div>
      </div>
      {exam === null && !pinLocked ? null : (
        <p className="dash-flags">
          {exam === null ? null : <span className="badge">{exam}</span>}
          {pinLocked ? <span className="badge badge-locked">PIN قفل است</span> : null}
        </p>
      )}
      {(card.overdue_reports ?? 0) > 0 && <p className="alert">{formatCount(card.overdue_reports ?? 0)} گزارش معوق · <Link to={`/students/${card.student_id}/reports?settings=1`}>پیگیری گزارش‌ها</Link></p>}
      {(card.unsettled_reports ?? 0) > 0 && plan !== null && today > plan.end_date && <p className="muted">پیش از بستن برنامه، گزارش‌های منتظر را تعیین تکلیف کنید.</p>}
      {body}
    </li>
  );
}
