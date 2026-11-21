import { useEffect, useRef, useState } from 'react';

const RESET_MS = 3000;

/** Copies `text` to the clipboard; the result is announced in a live region (and shown on failure). */
export function CopyButton({ text, label }: { text: string; label: string }) {
  const [result, setResult] = useState<'idle' | 'copied' | 'failed'>('idle');
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  useEffect(() => () => clearTimeout(timer.current), []);

  async function copy() {
    clearTimeout(timer.current);
    try {
      await navigator.clipboard.writeText(text);
      setResult('copied');
    } catch {
      setResult('failed');
    }
    timer.current = setTimeout(() => setResult('idle'), RESET_MS);
  }

  return (
    <span className="copy">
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
