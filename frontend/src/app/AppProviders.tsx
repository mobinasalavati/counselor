import { QueryClientProvider, type QueryClient } from '@tanstack/react-query';
import { type ReactNode, useState } from 'react';
import { AuthProvider } from '../auth/AuthProvider';
import { createQueryClient } from './queryClient';

export function AppProviders({
  queryClient,
  children,
}: {
  queryClient?: QueryClient;
  children: ReactNode;
}) {
  const [ownClient] = useState(createQueryClient);
  return (
    <QueryClientProvider client={queryClient ?? ownClient}>
      <AuthProvider>{children}</AuthProvider>
    </QueryClientProvider>
  );
}
