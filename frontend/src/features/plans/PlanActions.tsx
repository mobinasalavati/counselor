import { useIsMutating, useMutation, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { errorMessage, isApiError } from '../../api/errors';
import {
  approvePlan,
  cancelPlan,
  completePlan,
  deletePlan,
  generateNext,
} from '../../api/plans';
import { qk } from '../../api/queryKeys';
import type { Plan } from '../../api/types';
import { useAiEnabled } from '../../auth/AuthProvider';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { invalidatePlan, planMutationKey } from './planUtils';

const REPLACE_TEXT =
  'برنامهٔ فعال فعلی بسته می‌شود: اگر شروع شده باشد تا روز پیش از شروع این برنامه بسته و تحلیلش ذخیره می‌شود، و اگر هنوز شروع نشده باشد لغو می‌شود.';
const COMPLETE_TEXT =
  'اگر پایان برنامه نرسیده، تاریخ پایان امروز ثبت می‌شود و پس از بستن، دانش‌آموز دیگر نمی‌تواند برای این برنامه گزارش ثبت کند.';
const CREATED_NOTICE = 'پیش‌نویس برنامهٔ بعدی ساخته شد؛ آن را بازبینی و تأیید کنید.';
const EXISTED_NOTICE = 'این دانش‌آموز از قبل یک پیش‌نویس داشت؛ همان باز شد.';
const NO_TASKS_NOTICE =
  'هیچ تسکی کپی نشد (درس‌ها بایگانی شده‌اند)؛ پیش از تأیید تسک اضافه کنید.';
const EMPTY_DRAFT_NOTICE = 'این پیش‌نویس هنوز تسکی ندارد؛ پیش از تأیید تسک اضافه کنید.';
const AI_OK_NOTICE = 'هدف تسک‌های «پیشنهاد AI» را پیش از تأیید بازبینی کنید.';
const AI_FAILED_NOTICE = 'پیشنهاد هوش مصنوعی در دسترس نبود؛ هدف‌ها از برنامهٔ قبلی کپی شدند.';
const GENERATING_NEXT = 'در حال تولید پیشنهاد… (تا ۹۰ ثانیه)';
const COMPLETING = 'در حال بستن برنامه و تولید تحلیل… (تا ۹۰ ثانیه)';
// Without an AI provider both calls are quick and no analysis text is generated, so no 90-second wait.
const GENERATING_NEXT_NO_AI = 'در حال تولید برنامهٔ بعدی…';
const COMPLETING_NO_AI = 'در حال بستن برنامه…';

type Dialog = 'replace' | 'cancel' | 'delete' | 'complete' | null;

/**
 * The lifecycle buttons of the plan's status. Every button is disabled while any mutation of the plan
 * is pending, and a ref lock makes a second click before the re-render send nothing. An archived
 * student keeps only cancel, delete and complete.
 */
export function PlanActions({ plan, archivedStudent }: { plan: Plan; archivedStudent: boolean }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const aiEnabled = useAiEnabled();
  const [dialog, setDialog] = useState<Dialog>(null);
  const lock = useRef(false);
  const busy = useIsMutating({ mutationKey: planMutationKey(plan.id) }) > 0;
  const key = planMutationKey(plan.id);
  const refresh = () => invalidatePlan(queryClient, plan.id, plan.student_id);

  /** Runs `start` unless an action is already in flight; the lock opens again once it settles. */
  function once(start: () => Promise<unknown>) {
    if (lock.current || busy) return;
    lock.current = true;
    start()
      .catch(() => {
        // Each mutation shows its own error.
      })
      .finally(() => {
        lock.current = false;
      });
  }

  const approve = useMutation({
    mutationKey: key,
    mutationFn: () => approvePlan(plan.id),
    onSuccess: refresh,
    onError: (err) => {
      if (isApiError(err, 'active_plan_exists')) setDialog('replace');
    },
  });
  const replace = useMutation({
    mutationKey: key,
    mutationFn: () => approvePlan(plan.id, true),
    onSuccess: async () => {
      setDialog(null);
      await refresh();
    },
  });
  const cancel = useMutation({
    mutationKey: key,
    mutationFn: () => cancelPlan(plan.id),
    onSuccess: async () => {
      setDialog(null);
      await refresh();
    },
  });
  const remove = useMutation({
    mutationKey: key,
    mutationFn: () => deletePlan(plan.id),
    onSuccess: async () => {
      navigate(`/students/${plan.student_id}/plans`, { state: { notice: 'پیش‌نویس حذف شد' } });
      queryClient.removeQueries({ queryKey: qk.plan(plan.id) });
      await invalidatePlan(queryClient, plan.id, plan.student_id, { skipPlan: true });
    },
  });
  const complete = useMutation({
    mutationKey: key,
    mutationFn: () => completePlan(plan.id),
    onSuccess: async () => {
      navigate(`/plans/${plan.id}/analysis`, {
        state: { notice: 'برنامه بسته شد و تحلیل ذخیره شد' },
      });
      await invalidatePlan(queryClient, plan.id, plan.student_id, { analysis: true });
    },
  });
  const next = useMutation({
    mutationKey: key,
    mutationFn: () => generateNext(plan.id),
    onSuccess: async (draft) => {
      const created = !draft.already_existed;
      let notice = created ? CREATED_NOTICE : EXISTED_NOTICE;
      if (draft.tasks.length === 0) {
        notice = `${notice} ${created ? NO_TASKS_NOTICE : EMPTY_DRAFT_NOTICE}`;
      }
      if (draft.ai_status === 'ok') notice = `${notice} ${AI_OK_NOTICE}`;
      if (draft.ai_status === 'failed') notice = `${notice} ${AI_FAILED_NOTICE}`;
      navigate(`/plans/${draft.id}`, { state: { notice } });
      await invalidatePlan(queryClient, draft.id, plan.student_id);
    },
  });

  function open(which: Exclude<Dialog, null>) {
    approve.reset();
    next.reset();
    setDialog(which);
  }

  function close() {
    if (replace.isPending || cancel.isPending || remove.isPending || complete.isPending) return;
    setDialog(null);
    replace.reset();
    cancel.reset();
    remove.reset();
    complete.reset();
  }

  if (plan.status === 'cancelled') return null;

  const isDraft = plan.status === 'draft';
  const isActive = plan.status === 'active';
  const isCompleted = plan.status === 'completed';
  const canCancel = isDraft || isActive;
  const inlineError =
    approve.error && !isApiError(approve.error, 'active_plan_exists')
      ? errorMessage(approve.error)
      : next.error
        ? errorMessage(next.error)
        : undefined;
  const dialogError = (err: unknown) => (err ? errorMessage(err) : undefined);

  return (
    <section aria-labelledby="plan-actions-heading" className="card section">
      <h2 id="plan-actions-heading">اقدام‌ها</h2>
      <div className="row-actions">
        {isDraft && !archivedStudent && (
          <button
            type="button"
            className="btn btn-primary"
            disabled={busy}
            onClick={() => {
              next.reset();
              once(() => approve.mutateAsync());
            }}
          >
            تأیید و فعال‌سازی
          </button>
        )}
        {isActive && (
          <button
            type="button"
            className="btn btn-primary"
            disabled={busy}
            onClick={() => open('complete')}
          >
            بستن برنامه و ساخت تحلیل
          </button>
        )}
        {isCompleted && !archivedStudent && (
          <button
            type="button"
            className="btn btn-primary"
            disabled={busy}
            onClick={() => {
              approve.reset();
              once(() => next.mutateAsync());
            }}
          >
            ساخت پیش‌نویس برنامهٔ بعدی
          </button>
        )}
        {canCancel && (
          <button type="button" className="btn" disabled={busy} onClick={() => open('cancel')}>
            لغو برنامه
          </button>
        )}
        {isDraft && (
          <button
            type="button"
            className="btn btn-danger"
            disabled={busy}
            onClick={() => open('delete')}
          >
            حذف پیش‌نویس
          </button>
        )}
      </div>
      {archivedStudent && (isDraft || isCompleted) && (
        <p className="muted">دانش‌آموز بایگانی شده است</p>
      )}
      {next.isPending && (
        <p className="muted" role="status">
          {aiEnabled ? GENERATING_NEXT : GENERATING_NEXT_NO_AI}
        </p>
      )}
      {inlineError && (
        <p className="alert" role="alert">
          {inlineError}
        </p>
      )}

      <ConfirmDialog
        open={dialog === 'replace'}
        title="جایگزینی برنامهٔ فعال"
        confirmLabel="تأیید جایگزینی"
        busy={busy}
        error={dialogError(replace.error)}
        onConfirm={() => once(() => replace.mutateAsync())}
        onCancel={close}
      >
        <p>{REPLACE_TEXT}</p>
      </ConfirmDialog>
      <ConfirmDialog
        open={dialog === 'cancel'}
        title="لغو برنامه"
        confirmLabel="تأیید لغو"
        tone="danger"
        busy={busy}
        error={dialogError(cancel.error)}
        onConfirm={() => once(() => cancel.mutateAsync())}
        onCancel={close}
      >
        <p>برنامه لغو می‌شود و دیگر نمی‌توان آن را ویرایش یا فعال کرد.</p>
      </ConfirmDialog>
      <ConfirmDialog
        open={dialog === 'delete'}
        title="حذف پیش‌نویس"
        confirmLabel="تأیید حذف"
        tone="danger"
        busy={busy}
        error={dialogError(remove.error)}
        onConfirm={() => once(() => remove.mutateAsync())}
        onCancel={close}
      >
        <p>این پیش‌نویس و همهٔ تسک‌هایش برای همیشه حذف می‌شوند.</p>
      </ConfirmDialog>
      <ConfirmDialog
        open={dialog === 'complete'}
        title="بستن برنامه"
        confirmLabel="تأیید بستن"
        busy={busy}
        error={dialogError(complete.error)}
        onConfirm={() => once(() => complete.mutateAsync())}
        onCancel={close}
      >
        <p>{COMPLETE_TEXT}</p>
        {complete.isPending && (
          <p className="muted" role="status">
            {aiEnabled ? COMPLETING : COMPLETING_NO_AI}
          </p>
        )}
      </ConfirmDialog>
    </section>
  );
}
