import { useEffect, useId, useState } from 'react';
import { Link } from 'react-router';
import { formatCount } from '../lib/format';
import { guideSeen, markGuideSeen } from '../lib/guideSeen';

export interface GuideStep { id: string; title: string; body: string; to?: string; done?: boolean }

/** Opens by itself once, the first time it can, and never again on this browser; there is no manual replay. */
export function StepGuide({ id, title, steps, autoShow }: { id: string; title: string; steps: GuideStep[]; autoShow: boolean }) {
  const [open, setOpen] = useState(false);
  const [selected, setSelected] = useState<string | null>(null);
  const heading = useId();
  const unfinished = steps.findIndex(step => step.done !== true);
  useEffect(() => {
    if (autoShow && steps.length > 0 && unfinished >= 0 && !guideSeen(id)) { setOpen(true); markGuideSeen(id); }
  }, [autoShow, steps.length, unfinished, id]);
  if (steps.length === 0) return null;
  const selectedIndex = steps.findIndex(step => step.id === selected);
  const index = selectedIndex >= 0 ? selectedIndex : Math.max(0, unfinished);
  const current = steps[index];
  if (!current) return null;
  function close() { setOpen(false); }
  if (!open) return null;
  return <section className="step-guide card section" aria-labelledby={heading}>
    <div className="section-head"><h2 id={heading}>{title}</h2><button className="btn btn-quiet" type="button" onClick={close}>فعلاً رد کن</button></div>
    <ol className="guide-steps" aria-label={`مراحل ${title}`}>{steps.map((step, position) => <li key={step.id} aria-current={position === index ? 'step' : undefined} className={step.done ? 'guide-step-done' : ''}>{step.done && <><span aria-hidden="true">✓ </span><span className="sr-only">انجام شده؛ </span></>}{step.title}</li>)}</ol>
    <div className="guide-copy" aria-live="polite">
      <p className="muted">مرحلهٔ {formatCount(index + 1)} از {formatCount(steps.length)}</p>
      <h3>{current.title}</h3><p>{current.body}</p>
      {current.to && <Link className="btn" to={current.to}>رفتن به این بخش</Link>}
    </div>
    <div className="guide-controls"><button className="btn btn-quiet" type="button" disabled={index === 0} onClick={() => setSelected(steps[index - 1]?.id ?? null)}>قبلی</button>{index < steps.length - 1 ? <button className="btn" type="button" onClick={() => setSelected(steps[index + 1]?.id ?? null)}>بعدی</button> : <button className="btn" type="button" onClick={close}>متوجه شدم</button>}</div>
  </section>;
}
