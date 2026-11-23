import type { ReactNode } from 'react';

const paths = {
  book: <><path d="M12 5c-3-2-6-2-9-1v14c3-1 6-1 9 1 3-2 6-2 9-1V4c-3-1-6-1-9 1Z" /><path d="M12 5v14M6 8h3M6 11h3m6-3h3m-3 3h3" /></>,
  home: <><path d="m3 10 9-7 9 7v10H3Z" /><path d="M9 20v-7h6v7" /></>,
  users: <><circle cx="9" cy="8" r="3" /><path d="M3 21v-3a6 6 0 0 1 12 0v3m1-16a3 3 0 0 1 0 6m2 3a5 5 0 0 1 3 4v3" /></>,
  calendar: <><rect x="3" y="5" width="18" height="16" rx="3" /><path d="M7 3v4m10-4v4M3 11h18m-13 5h1m6 0h1" /></>,
  edit: <><path d="m14 5 5 5M4 20l5-1L21 7l-5-5L4 14Z" /><path d="M13 21h8" /></>,
  arrow: <path d="M4 12h16m-6-6 6 6-6 6" />,
  check: <><circle cx="12" cy="12" r="9" /><path d="m8 12 3 3 5-6" /></>,
  logout: <><path d="M10 3H4v18h6m4-14 5 5-5 5m-6-5h13" /></>,
  leaf: <><path d="M5 21c0-9 5-14 13-17 2 10-1 17-10 14M5 21l9-10" /></>,
  chart: <><path d="M3 3v18h18M7 16l4-5 4 2 6-8" /></>,
  lock: <><rect x="5" y="10" width="14" height="11" rx="3" /><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2" /></>,
  spark: <><path d="m12 3 2.5 6.5L21 12l-6.5 2.5L12 21l-2.5-6.5L3 12l6.5-2.5Z" /><path d="m20 2 .5 1.5L22 4l-1.5.5L20 6l-.5-1.5L18 4l1.5-.5Z" /></>,
} satisfies Record<string, ReactNode>;

/** Decorative only: actions always carry their own visible, accessible text. */
export function AppIcon({ name, className = '' }: { name: keyof typeof paths; className?: string }) {
  return (
    <svg className={`app-icon ${className}`} viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="1.65" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
      {paths[name]}
    </svg>
  );
}
