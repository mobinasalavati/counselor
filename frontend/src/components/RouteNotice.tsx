import { useEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router';

/**
 * Shows the one-shot `notice` that a redirect left in the router state (`navigate(..., { state:
 * { notice } })`), then clears it from the history entry so a reload or Back does not show it again.
 * The notice belongs to the location it arrived on: a later navigation hides it, or replaces it when
 * that navigation carries a new notice.
 */
export function RouteNotice() {
  const location = useLocation();
  const navigate = useNavigate();
  const [shown, setShown] = useState<{ text: string; at: string } | null>(null);
  const incoming = (location.state as { notice?: unknown } | null)?.notice;
  const pending = typeof incoming === 'string' && incoming !== '' ? incoming : null;
  const { pathname, search, hash } = location;
  const at = `${pathname}${search}${hash}`;

  useEffect(() => {
    if (pending !== null) {
      setShown({ text: pending, at });
      navigate({ pathname, search, hash }, { replace: true, state: null });
    } else {
      setShown((prev) => (prev !== null && prev.at !== at ? null : prev));
    }
  }, [pending, at, pathname, search, hash, navigate]);

  if (shown === null || shown.at !== at) return null;
  return (
    <p className="notice" role="status">
      {shown.text}
    </p>
  );
}
