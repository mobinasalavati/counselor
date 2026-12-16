import { Route, Routes } from 'react-router';
import { LoginPage } from '../auth/LoginPage';
import { RequireAuth } from '../auth/RequireAuth';
import { DashboardPage } from '../features/dashboard/DashboardPage';
import { PlanPage } from '../features/plans/PlanPage';
import { AnalysisPage } from '../features/review/AnalysisPage';
import { ReportsPage } from '../features/review/ReportsPage';
import { SubjectHistoryPage } from '../features/review/SubjectHistoryPage';
import { NewStudentPage } from '../features/students/NewStudentPage';
import { StudentPage } from '../features/students/StudentPage';
import { StudentsPage } from '../features/students/StudentsPage';
import { Layout } from './Layout';
import { NotFoundPage } from './NotFoundPage';

export function AppRoutes() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route
        element={
          <RequireAuth>
            <Layout />
          </RequireAuth>
        }
      >
        <Route path="/" element={<DashboardPage />} />
        <Route path="/students" element={<StudentsPage />} />
        <Route path="/students/new" element={<NewStudentPage />} />
        <Route path="/students/:studentId/:section?" element={<StudentPage />} />
        <Route
          path="/students/:studentId/subjects/:subjectId/history"
          element={<SubjectHistoryPage />}
        />
        <Route path="/plans/:planId" element={<PlanPage />} />
        <Route path="/plans/:planId/analysis" element={<AnalysisPage />} />
        <Route path="/plans/:planId/reports" element={<ReportsPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}
