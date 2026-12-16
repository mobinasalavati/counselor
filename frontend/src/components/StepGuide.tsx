import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useId, useState } from 'react';
import { Link } from 'react-router';
import { formatCount } from '../lib/format';

export interface GuideStep { id: string; title: string; body: string; to?: string; done?: boolean }

/** Dismissal is private to the authenticated query-cache session and cleared on logout. */
export function StepGuide({ id, title, steps, autoShow }: { id: string; title: string; steps: GuideStep[]; autoShow: boolean }) {
  const client = useQueryClient();
  const key = ['ui-guide', id];
  const dismissed = useQuery({ queryKey: key, queryFn: () => false, initialData: false, enabled: false, gcTime: Infinity });
  const [replay, setReplay] = useState(false);
  const [selected, setSelected] = useState<string | null>(null);
  const heading = useId();
  if (steps.length === 0) return null;
  const unfinished = steps.findIndex(step => step.done !== true);
  const selectedIndex = steps.findIndex(step => step.id === selected);
  const index = selectedIndex >= 0 ? selectedIndex : Math.max(0, unfinished);
  const current = steps[index];
  if (!current) return null;
  const open = replay || (autoShow && !dismissed.data && unfinished >= 0);
  function close() { setReplay(false); client.setQueryData(key, true); }
  if (!open) return <div className="guide-replay"><button className="btn btn-quiet" type="button" onClick={() => { setSelected(null); setReplay(true); }}>نمایش {title}</button></div>;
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
