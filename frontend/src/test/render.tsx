import { type QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { type RenderResult, render } from '@testing-library/react';
import userEvent, { type UserEvent } from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router';
import { vi } from 'vitest';
import { AppProviders } from '../app/AppProviders';
import { AppRoutes } from '../app/AppRoutes';
import { createQueryClient } from '../app/queryClient';
import { StudentApp } from '../student/StudentApp';

/** Same defaults as the app, but a failed query is never retried so a test fails fast. */
function testQueryClient(): QueryClient {
  const client = createQueryClient();
  client.setDefaultOptions({
    ...client.getDefaultOptions(),
    queries: { ...client.getDefaultOptions().queries, retry: false },
  });
  return client;
}

/** Exposes the router location (`pathname + search`) so a test can assert where the app went. */
function LocationProbe() {
  const { pathname, search } = useLocation();
  return <output data-testid="location" hidden>{`${pathname}${search}`}</output>;
}

/** The whole app (`AppRoutes` with fresh providers) in a MemoryRouter at `path`. */
export function renderApp(path: string): {
  user: UserEvent;
  queryClient: QueryClient;
} {
  const queryClient = testQueryClient();
  const user = userEvent.setup();
  render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders queryClient={queryClient}>
        <AppRoutes />
        <LocationProbe />
      </AppProviders>
    </MemoryRouter>,
  );
  return { user, queryClient };
}

/**
 * The whole student app (fresh providers) in a MemoryRouter at `path`. The `user` advances fake timers
 * (when a test installed them) so a click does not hang on user-event's inter-action delay.
 */
export function renderStudentApp(path: string): {
  user: UserEvent;
  queryClient: QueryClient;
} {
  const queryClient = testQueryClient();
  const user = userEvent.setup({
    advanceTimers: (ms) => {
      if (vi.isFakeTimers()) vi.advanceTimersByTime(ms);
    },
  });
  render(
    <MemoryRouter initialEntries={[path]}>
      <StudentApp queryClient={queryClient} />
      <LocationProbe />
    </MemoryRouter>,
  );
  return { user, queryClient };
}

/**
 * One component under a single `<Route path={route}>` at `path`, with a query client (no retries) but
 * no auth provider, so a page test does not have to mock `/auth/me`.
 */
export function renderWithProviders(
  ui: ReactElement,
  opts: { path?: string; route?: string } = {},
): RenderResult & { user: UserEvent; queryClient: QueryClient } {
  const { path = '/', route = '/' } = opts;
  const queryClient = testQueryClient();
  const user = userEvent.setup();
  const result = render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path={route} element={ui} />
        </Routes>
        <LocationProbe />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return { ...result, user, queryClient };
}
