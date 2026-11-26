import { type QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useState } from 'react';
import { Route, Routes } from 'react-router';
import { createQueryClient } from '../app/queryClient';
import { PinPage } from './PinPage';
import { PlanArchivePage } from './PlanArchivePage';
import { MyStatsPage } from './MyStatsPage';
import { PlansPage } from './PlansPage';
import { ReportPage } from './ReportPage';
import { RequireStudentSession } from './RequireStudentSession';
import { StudentLayout } from './StudentLayout';
import { StudentNotFound } from './StudentNotFound';
import { StudentSessionProvider } from './StudentSession';
import { TodayPage } from './TodayPage';

export function StudentApp({ queryClient }: { queryClient?: QueryClient }) {
  const [ownClient] = useState(createQueryClient);
  return (
    <QueryClientProvider client={queryClient ?? ownClient}>
      <StudentSessionProvider>
        <Routes>
          <Route path="/s/:token" element={<PinPage />} />
          <Route
            path="/me"
            element={
              <RequireStudentSession>
                <StudentLayout />
              </RequireStudentSession>
            }
          >
            <Route index element={<TodayPage />} />
            <Route path="report/:date" element={<ReportPage />} />
            <Route path="plans" element={<PlansPage />} />
            <Route path="stats" element={<MyStatsPage />} />
            <Route path="plans/:planId" element={<PlanArchivePage />} />
          </Route>
          <Route path="*" element={<StudentNotFound />} />
        </Routes>
      </StudentSessionProvider>
    </QueryClientProvider>
  );
}
