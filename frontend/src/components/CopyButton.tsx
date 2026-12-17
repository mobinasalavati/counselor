import { useEffect, useRef, useState } from 'react';

const RESET_MS = 3000;

/** `navigator.clipboard` exists only in secure contexts (https/localhost); over plain http fall back to a selected, off-screen textarea placed next to the button so it stays inside an open dialog. */
function legacyCopy(text: string, host: HTMLElement | null): boolean {
  const area = document.createElement('textarea');
  area.value = text;
  area.setAttribute('readonly', '');
  area.style.cssText = 'position:fixed;inset-block-start:0;inset-inline-start:0;opacity:0;pointer-events:none';
  (host ?? document.body).appendChild(area);
  const previous = document.activeElement;
  area.focus({ preventScroll: true });
  area.select();
  try {
    return document.execCommand('copy');
  } catch {
    return false;
  } finally {
    area.remove();
    if (previous instanceof HTMLElement) previous.focus({ preventScroll: true });
  }
}

/** Copies `text` to the clipboard; the result is announced in a live region (and shown on failure). */
export function CopyButton({ text, label }: { text: string; label: string }) {
  const [result, setResult] = useState<'idle' | 'copied' | 'failed'>('idle');
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  useEffect(() => () => clearTimeout(timer.current), []);

  const wrapper = useRef<HTMLSpanElement>(null);

  async function copy() {
    clearTimeout(timer.current);
    let ok = false;
    try {
      await navigator.clipboard.writeText(text);
      ok = true;
    } catch {
      ok = legacyCopy(text, wrapper.current);
    }
    setResult(ok ? 'copied' : 'failed');
    timer.current = setTimeout(() => setResult('idle'), RESET_MS);
  }

  return (
    <span className="copy" ref={wrapper}>
      <button type="button" className="btn btn-quiet" onClick={copy}>
        {label}
      </button>
      <span role="status" className="copy-status">
        {result === 'copied' ? 'کپی شد' : ''}
      </span>
      {result === 'failed' && (
        <span role="alert" className="copy-error">
          کپی نشد؛ متن را دستی انتخاب کنید
        </span>
      )}
    </span>
  );
}
