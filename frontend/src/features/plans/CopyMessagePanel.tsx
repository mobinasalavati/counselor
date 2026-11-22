import { useMutation } from '@tanstack/react-query';
import { useId, useRef, useState } from 'react';
import { errorMessage, isApiError } from '../../api/errors';
import { getCopyMessage } from '../../api/plans';

// The shared plan_not_active wording is about closing a plan; here the plan was closed meanwhile.
const PLAN_NOT_ACTIVE = 'پیام فقط برای برنامهٔ فعال ساخته می‌شود.';

const GENERATING = 'در حال ساخت پیام… (تا ۹۰ ثانیه)';
const TEMPLATE_NOTE = 'سرویس هوش مصنوعی در دسترس نبود؛ پیام با قالب ساده ساخته شد.';
const COPIED = 'پیام کپی شد';
const COPY_FAILED = 'کپی خودکار ممکن نشد؛ متن را انتخاب و کپی کنید.';

/**
 * The message the counselor sends to the student, built on demand (one button, never on open: the
 * server may call the AI). The text is plain text in a read-only textarea; copying uses the clipboard
 * and, when that is refused, selects the text so it can be copied by hand. Nothing is stored locally.
 */
export function CopyMessagePanel({ planId }: { planId: number }) {
  const textId = useId();
  const textRef = useRef<HTMLTextAreaElement>(null);
  const lock = useRef(false);
  const [copy, setCopy] = useState<'copied' | 'failed' | null>(null);
  const build = useMutation({
    mutationFn: () => getCopyMessage(planId),
    onSettled: () => {
      lock.current = false;
    },
  });

  function start() {
    // The ref makes a second click before the re-render send nothing.
    if (lock.current || build.isPending) return;
    lock.current = true;
    setCopy(null);
    build.mutate();
  }

  async function copyMessage(message: string) {
    try {
      await navigator.clipboard.writeText(message);
      setCopy('copied');
    } catch {
      setCopy('failed');
      textRef.current?.focus();
      textRef.current?.select();
    }
  }

  const result = build.data;

  return (
    <section aria-labelledby="copy-message-heading" className="card section">
      <h2 id="copy-message-heading">پیام برای دانش‌آموز</h2>
      <p className="row-actions">
        <button type="button" className="btn" disabled={build.isPending} onClick={start}>
          ساخت پیام برای دانش‌آموز
        </button>
      </p>
      {build.isPending && (
        <p className="muted" role="status">
          {GENERATING}
        </p>
      )}
      {build.isError && (
        <p className="alert" role="alert">
          {isApiError(build.error, 'plan_not_active') ? PLAN_NOT_ACTIVE : errorMessage(build.error)}
        </p>
      )}
      {result !== undefined && !build.isPending && (
        <div className="field">
          {result.source === 'template' && <p className="muted">{TEMPLATE_NOTE}</p>}
          <label htmlFor={textId}>پیام آماده</label>
          <textarea
            id={textId}
            ref={textRef}
            readOnly
            rows={10}
            value={result.message}
          />
          <p className="row-actions">
            <button type="button" className="btn btn-quiet" onClick={() => copyMessage(result.message)}>
              کپی پیام
            </button>
          </p>
          <p role="status" className="muted">
            {copy === 'copied' ? COPIED : ''}
          </p>
          {copy === 'failed' && (
            <p className="alert" role="alert">
              {COPY_FAILED}
            </p>
          )}
        </div>
      )}
    </section>
  );
}
