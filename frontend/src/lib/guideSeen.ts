// A guide is shown once, the first time it can be shown, and never again on this browser.
// Only a non-sensitive "seen" flag is stored. If storage is blocked, the flag lives for the page's lifetime.
const PREFIX = 'guide-seen:';
const memory = new Set<string>();

export function guideSeen(id: string): boolean {
  if (memory.has(id)) return true;
  try { return localStorage.getItem(PREFIX + id) === '1'; } catch { return false; }
}

export function markGuideSeen(id: string): void {
  memory.add(id);
  try { localStorage.setItem(PREFIX + id, '1'); } catch { /* storage blocked: the in-memory flag still applies */ }
}

/** Test helper: forget every flag. */
export function resetGuideSeen(): void {
  memory.clear();
  try {
    for (const key of Object.keys(localStorage)) if (key.startsWith(PREFIX)) localStorage.removeItem(key);
  } catch { /* nothing to reset */ }
}
