import { useEffect, useState } from 'react';
import { fetchHealth } from '../api/health';

type State = 'checking' | 'ok' | 'down';

const LABELS: Record<State, string> = {
  checking: 'در حال بررسی…',
  ok: 'سرور آماده است',
  down: 'سرور در دسترس نیست',
};

export function HealthStatus() {
  const [state, setState] = useState<State>('checking');

  useEffect(() => {
    const controller = new AbortController();
    fetchHealth(controller.signal).then((result) => {
      if (!controller.signal.aborted) setState(result);
    });
    return () => controller.abort();
  }, []);

  return (
    <p role="status" data-state={state}>
      {LABELS[state]}
    </p>
  );
}
