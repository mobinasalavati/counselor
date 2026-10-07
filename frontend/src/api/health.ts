export type HealthResult = 'ok' | 'down';

export async function fetchHealth(signal?: AbortSignal): Promise<HealthResult> {
  try {
    const res = await fetch('/api/v1/healthz', { signal });
    return res.ok ? 'ok' : 'down';
  } catch {
    return 'down';
  }
}
