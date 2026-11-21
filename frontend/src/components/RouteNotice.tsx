import { useEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router';

/**
 * Shows the one-shot `notice` that a redirect left in the router state (`navigate(..., { state:
 * { notice } })`), then clears it from the history entry so a reload or Back does not show it again.
 */
export function RouteNotice() {
  const location = useLocation();
  const navigate = useNavigate();
  const [notice, setNotice] = useState<string | null>(null);
  const incoming = (location.state as { notice?: unknown } | null)?.notice;
  const pending = typeof incoming === 'string' && incoming !== '' ? incoming : null;
  const { pathname, search, hash } = location;

  useEffect(() => {
    if (pending === null) return;
    setNotice(pending);
    navigate({ pathname, search, hash }, { replace: true, state: null });
  }, [pending, pathname, search, hash, navigate]);

  if (notice === null) return null;
  return (
    <p className="notice" role="status">
      {notice}
    </p>
  );
}
