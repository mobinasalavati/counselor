import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { useLocation } from 'react-router';
import { formatCount } from '../lib/format';

export interface SpotlightStep { id: string; target: string; title: string; body: string; yieldOnClick?: boolean; /** true = the counselor already finished what this step explains */ done?: boolean }
type TargetStep = SpotlightStep & { element: HTMLElement };
const focusable = 'button:not([disabled]),a[href],input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])';
function visible(element: HTMLElement | null): element is HTMLElement {
  if (!element?.isConnected || element.closest('[hidden]') || element.matches(':disabled,[aria-disabled="true"]')) return false;
  for (let node: HTMLElement | null = element; node; node = node.parentElement) {
    const style = getComputedStyle(node);
    if (style.display === 'none' || style.visibility === 'hidden') return false;
  }
  const rect = element.getBoundingClientRect();
  return rect.width > 0 && rect.height > 0;
}
function realModalOpen() { return Array.from(document.querySelectorAll<HTMLElement>('[aria-modal="true"]')).some(visible); }

export function CounselorSpotlight({ id, title, steps, autoShow = false }: { id: string; title: string; steps: SpotlightStep[]; autoShow?: boolean }) {
  const client = useQueryClient();
  const consumed = useQuery({ queryKey: ['counselor-tour', id], queryFn: () => false, initialData: false, enabled: false, gcTime: Infinity });
  const { pathname } = useLocation();
  const [targets, setTargets] = useState<TargetStep[]>([]);
  const [open, setOpen] = useState(false);
  const [index, setIndex] = useState(0);
  const [modal, setModal] = useState(false);
  const [notice, setNotice] = useState('');
  const opener = useRef<HTMLButtonElement>(null);
  const openedPath = useRef(pathname);
  const stepsRef = useRef(steps); stepsRef.current = steps;
  const activeElement = useRef<HTMLElement | null>(null); activeElement.current = open ? targets[index]?.element ?? null : null;
  const signature = JSON.stringify(steps);
  useEffect(() => {
    if (!signature) { setTargets([]); return; }
    const update = () => {
      if (activeElement.current && !visible(activeElement.current)) { setOpen(false); setNotice('بخش موردنظر دیگر در دسترس نیست؛ می‌تونی راهنما رو دوباره باز کنی.'); }
      const next = stepsRef.current.flatMap(step => {
        const element = Array.from(document.querySelectorAll<HTMLElement>(step.target)).find(visible);
        return element ? [{ ...step, element }] : [];
      });
      if (activeElement.current) { const selected = next.findIndex(item => item.element === activeElement.current); if (selected >= 0) setIndex(selected); }
      setTargets(old => old.length === next.length && old.every((item, n) => item.id === next[n]?.id && item.element === next[n]?.element && item.title === next[n]?.title && item.body === next[n]?.body && item.yieldOnClick === next[n]?.yieldOnClick && item.done === next[n]?.done) ? old : next);
      const blocking = realModalOpen(); setModal(blocking); if (blocking) setOpen(false);
    };
    update();
    const observer = new MutationObserver(update);
    observer.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['hidden', 'disabled', 'aria-disabled', 'class', 'style'] });
    window.addEventListener('resize', update);
    return () => { observer.disconnect(); window.removeEventListener('resize', update); };
  }, [signature]);
  const close = useCallback((reason?: string) => { setOpen(false); if (reason) setNotice(reason); }, []);
  useEffect(() => {
    if (autoShow && !consumed.data && targets.length && !modal) {
      openedPath.current = pathname; setIndex(0); setOpen(true); client.setQueryData(['counselor-tour', id], true);
    }
  }, [autoShow, consumed.data, targets.length, modal, pathname, client, id]);
  useEffect(() => { if (pathname !== openedPath.current) close(); }, [pathname, close]);
  const active = targets[index];
  return <>
    <div className="guide-replay"><button ref={opener} className="btn btn-quiet" type="button" onClick={() => {
      if (!targets.length || modal) { setNotice('این بخش هنوز آمادهٔ معرفی نیست؛ کمی بعد دوباره امتحان کن.'); return; }
      setNotice(''); openedPath.current = pathname; setIndex(0); setOpen(true); client.setQueryData(['counselor-tour', id], true);
    }}>نمایش {title}</button>{notice && <p role="status" className="muted">{notice}</p>}</div>
    {open && !modal && pathname === openedPath.current && active && <SpotlightLayer key={active.id} step={active} index={index} count={targets.length} onNext={() => setIndex(value => value + 1)} onPrevious={() => setIndex(value => value - 1)} onClose={close} opener={opener.current} />}
  </>;
}

function SpotlightLayer({ step, index, count, onNext, onPrevious, onClose, opener }: { step: TargetStep; index: number; count: number; onNext: () => void; onPrevious: () => void; onClose: (reason?: string) => void; opener: HTMLElement | null }) {
  const panel = useRef<HTMLDivElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const titleId = useId();
  const descriptionId = useId();
  const [position, setPosition] = useState<{ rect: DOMRect; left: number; top: number; width: number; maxHeight: number } | null>(null);
  const callbacks = useRef({ onClose }); callbacks.current = { onClose };
  const ready = position !== null;
  useEffect(() => {
    const target = step.element;
    if (!visible(target)) { callbacks.current.onClose('بخش موردنظر دیگر در دسترس نیست؛ می‌تونی راهنما رو دوباره باز کنی.'); return; }
    target.scrollIntoView?.({ block: 'center', inline: 'nearest', behavior: window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' });
    const scrollStarted = performance.now();
    let frame = 0;
    const measure = () => {
      if (!visible(target) || realModalOpen()) { callbacks.current.onClose(realModalOpen() ? undefined : 'بخش موردنظر دیگر در دسترس نیست؛ می‌تونی راهنما رو دوباره باز کنی.'); return; }
      const rect = target.getBoundingClientRect();
      const viewport = window.visualViewport;
      const vw = viewport?.width ?? window.innerWidth, vh = viewport?.height ?? window.innerHeight;
      const ox = viewport?.offsetLeft ?? 0, oy = viewport?.offsetTop ?? 0;
      if ((rect.top < oy || rect.bottom > oy + vh || rect.left < ox || rect.right > ox + vw) && performance.now() - scrollStarted < 900) {
        frame = requestAnimationFrame(measure); return;
      }
      const width = Math.min(344, vw - 24);
      const below = oy + vh - rect.bottom - 24, above = rect.top - oy - 24;
      const height = panel.current?.offsetHeight || 240;
      const belowFits = below >= Math.min(height, 180);
      const maxHeight = Math.min(vh - 24, belowFits ? below : above);
      if (maxHeight < 100 || rect.bottom < oy || rect.top > oy + vh || rect.right < ox || rect.left > ox + vw) { callbacks.current.onClose('برای دیدن این بخش، موقعیت صفحه رو تنظیم کن و راهنما رو دوباره باز کن.'); return; }
      const next = { rect, width, maxHeight, left: Math.max(ox + 12, Math.min(rect.right - width, ox + vw - width - 12)), top: belowFits ? rect.bottom + 12 : Math.max(oy + 12, rect.top - Math.min(height, maxHeight) - 12) };
      setPosition(old => old && old.left === next.left && old.top === next.top && old.width === next.width && old.maxHeight === next.maxHeight && old.rect.left === rect.left && old.rect.top === rect.top && old.rect.width === rect.width && old.rect.height === rect.height ? old : next);
    };
    const schedule = () => { cancelAnimationFrame(frame); frame = requestAnimationFrame(measure); };
    measure();
    const observer = new MutationObserver(schedule);
    observer.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['hidden', 'disabled', 'aria-disabled', 'style', 'class'] });
    const resize = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(schedule) : null;
    resize?.observe(target); if (panel.current) resize?.observe(panel.current);
    window.addEventListener('scroll', schedule, true); window.addEventListener('resize', schedule);
    window.visualViewport?.addEventListener('resize', schedule); window.visualViewport?.addEventListener('scroll', schedule);
    return () => { cancelAnimationFrame(frame); observer.disconnect(); resize?.disconnect(); window.removeEventListener('scroll', schedule, true); window.removeEventListener('resize', schedule); window.visualViewport?.removeEventListener('resize', schedule); window.visualViewport?.removeEventListener('scroll', schedule); };
  }, [step.element]);
  useEffect(() => {
    if (!ready || !panel.current) return;
    const target = step.element;
    const priorFocus = document.activeElement;
    const changed: { element: HTMLElement; inert: boolean }[] = [];
    function restrict(parent: HTMLElement) {
      for (const child of Array.from(parent.children)) {
        if (!(child instanceof HTMLElement) || child.matches('[data-spotlight-root]')) continue;
        if (child === target) continue;
        if (child.contains(target)) restrict(child);
        else { changed.push({ element: child, inert: child.inert }); child.inert = true; }
      }
    }
    restrict(document.body); heading.current?.focus({ preventScroll: true });
    const onKey = (event: KeyboardEvent) => {
      if (realModalOpen()) return;
      if (event.key === 'Escape') { event.preventDefault(); callbacks.current.onClose(); }
      if (event.key !== 'Tab') return;
      const controls = Array.from(panel.current?.querySelectorAll<HTMLElement>(focusable) ?? []);
      const allowed = [...(target.matches(focusable) ? [target] : []), ...controls];
      const current = allowed.indexOf(document.activeElement as HTMLElement);
      const next = allowed[current < 0 ? event.shiftKey ? allowed.length - 1 : 0 : (current + (event.shiftKey ? -1 : 1) + allowed.length) % allowed.length];
      if (next) { event.preventDefault(); next.focus(); }
    };
    const onClick = () => { if (step.yieldOnClick) callbacks.current.onClose(); };
    target.addEventListener('click', onClick); document.addEventListener('keydown', onKey, true);
    return () => {
      for (const item of changed) item.element.inert = item.inert;
      document.removeEventListener('keydown', onKey, true); target.removeEventListener('click', onClick);
      if (!realModalOpen() && (!document.activeElement || panel.current?.contains(document.activeElement) || document.activeElement === document.body)) {
        const destination = visible(opener) ? opener : priorFocus instanceof HTMLElement && visible(priorFocus) ? priorFocus : document.querySelector<HTMLElement>('main');
        destination?.focus({ preventScroll: true });
      }
    };
  // Position changes move the panel without repeatedly moving the user's keyboard focus.
  }, [ready, step.element, step.yieldOnClick, opener]);
  if (!position) return null;
  const { rect, left, top, width, maxHeight } = position;
  const x = Math.max(0, rect.left), y = Math.max(0, rect.top), right = Math.min(window.innerWidth, rect.right), bottom = Math.min(window.innerHeight, rect.bottom);
  return createPortal(<div data-spotlight-root="" className="counselor-spotlight-root">
    <div className="spotlight-shade" style={{ left: 0, top: 0, right: 0, height: y }} />
    <div className="spotlight-shade" style={{ left: 0, top: bottom, right: 0, bottom: 0 }} />
    <div className="spotlight-shade" style={{ left: 0, top: y, width: x, height: bottom - y }} />
    <div className="spotlight-shade" style={{ left: right, top: y, right: 0, height: bottom - y }} />
    <div className="spotlight-ring" style={{ left: rect.left, top: rect.top, width: rect.width, height: rect.height }} />
    <span className="spotlight-pointer" aria-hidden="true" style={{ left: left + Math.max(16, Math.min(width - 24, rect.left + rect.width / 2 - left)), top: top > rect.top ? top - 6 : top + Math.min(panel.current?.offsetHeight || 240, maxHeight) - 6 }} />
    <div ref={panel} role="dialog" aria-labelledby={titleId} aria-describedby={descriptionId} className="spotlight-panel" style={{ left, top, width, maxHeight }}>
      <p className="muted">مرحلهٔ {formatCount(index + 1)} از {formatCount(count)}</p>
      <h2 ref={heading} tabIndex={-1} id={titleId}>{step.title}</h2>{step.done && <p className="spotlight-status"><span aria-hidden="true">✓ </span>این مرحله انجام شده است.</p>}<p id={descriptionId}>{step.body}</p>
      <div className="spotlight-controls"><button className="btn btn-quiet" type="button" onClick={() => onClose()}>رد کردن راهنما</button><button className="btn btn-quiet" type="button" disabled={index === 0} onClick={onPrevious}>قبلی</button>{index + 1 < count ? <button className="btn" type="button" onClick={onNext}>بعدی</button> : <button className="btn" type="button" onClick={() => onClose()}>پایان راهنما</button>}</div>
    </div>
  </div>, document.body);
}
