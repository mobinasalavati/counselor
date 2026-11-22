import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRef } from 'react';
import { regenerateNotes } from '../../api/analytics';
import { ANALYSIS_NOT_STORED, errorMessage } from '../../api/errors';
import { qk } from '../../api/queryKeys';
import type { PlanAnalysis } from '../../api/types';
import { useAiEnabled } from '../../auth/AuthProvider';

const UNAVAILABLE = 'تحلیل کیفی در دسترس نیست';
const SKIPPED = 'تحلیل کیفی ساخته نشده است';
const LAST_FAILED = 'آخرین تلاش برای تحلیل کیفی ناموفق بود.';
const GENERATING = 'در حال تولید تحلیل… (تا ۹۰ ثانیه)';
const AI_OFF = 'تحلیل کیفی خاموش است؛ سرویس هوش مصنوعی تنظیم نشده.';

/**
 * The qualitative (AI) part of a closed plan's analysis. The text is rendered as plain text only. A
 * missing, failed or skipped analysis offers one button that asks the server to generate it again; the
 * answer replaces the cached analysis (no refetch). When the server has no AI configured the button is
 * not offered at all (a stored summary is still shown).
 */
export function AiNotesSection({ analysis }: { analysis: PlanAnalysis }) {
  const planId = analysis.plan_id;
  const aiEnabled = useAiEnabled();
  const queryClient = useQueryClient();
  const lock = useRef(false);
  const generate = useMutation({
    mutationFn: () => regenerateNotes(planId),
    onSuccess: (data) => {
      queryClient.setQueryData(qk.analysis(planId), data);
    },
    onSettled: () => {
      lock.current = false;
    },
  });

  const summary = analysis.ai_summary ?? '';
  const status = analysis.ai_status;
  const failed = status === 'failed';
  const canGenerate = aiEnabled && status !== null && status !== 'ok';
  const buttonLabel = status === 'skipped' ? 'ساخت تحلیل کیفی' : 'تلاش دوباره برای تحلیل کیفی';

  function start() {
    // The ref makes a second click before the re-render send nothing.
    if (lock.current || generate.isPending) return;
    lock.current = true;
    generate.mutate();
  }

  let body: string;
  if (status === null) body = ANALYSIS_NOT_STORED;
  else if (!aiEnabled) body = AI_OFF;
  else if (status === 'skipped') body = SKIPPED;
  else body = UNAVAILABLE;

  return (
    <section aria-labelledby="ai-heading" className="card section">
      <h2 id="ai-heading">تحلیل کیفی</h2>
      {summary !== '' ? (
        <p className="plain-text">{summary}</p>
      ) : (
        <p className="muted">{body}</p>
      )}
      {summary !== '' && failed && (
        <p className="alert" role="alert">
          {LAST_FAILED}
        </p>
      )}
      {generate.isPending && (
        <p className="muted" role="status">
          {GENERATING}
        </p>
      )}
      {generate.isError && (
        <p className="alert" role="alert">
          {errorMessage(generate.error)}
        </p>
      )}
      {canGenerate && (
        <p className="row-actions">
          <button type="button" className="btn" disabled={generate.isPending} onClick={start}>
            {buttonLabel}
          </button>
        </p>
      )}
    </section>
  );
}
