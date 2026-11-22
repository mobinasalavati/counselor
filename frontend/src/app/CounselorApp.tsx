import type { QueryClient } from '@tanstack/react-query';
import { AppProviders } from './AppProviders';
import { AppRoutes } from './AppRoutes';

export function CounselorApp({ queryClient }: { queryClient?: QueryClient }) {
  return (
    <AppProviders queryClient={queryClient}>
      <AppRoutes />
    </AppProviders>
  );
}
