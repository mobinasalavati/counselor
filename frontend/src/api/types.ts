// The wire contract, copied from the Go JSON tags (backend/internal/httpapi/wire_drift_test.go).

export type ISODate = string; // 'YYYY-MM-DD', Gregorian
export type Timestamp = string; // RFC 3339
export type PlanStatus = 'draft' | 'active' | 'completed' | 'cancelled';
export type TaskType = 'study' | 'test';
export type Unit = 'question' | 'page' | 'session' | 'chapter' | 'item';
export type BaselineLevel = 'weak' | 'medium' | 'good';
export type StatusColor = 'green' | 'yellow' | 'red';
export type Trend =
  | 'improving'
  | 'declining'
  | 'stable'
  | 'baseline'
  | 'insufficient_data';
export type Priority = 'high' | 'medium' | 'low';
export type AiStatus = 'pending' | 'ok' | 'failed' | 'skipped';

export interface Counselor {
  id: number;
  email: string;
  name: string;
  /** Whether the server has an AI provider configured; sent by `GET /auth/me` (not by the login reply). */
  ai_enabled: boolean;
}

export interface Student {
  id: number;
  name: string;
  track: string;
  grade: string;
  target_rank: number | null;
  exam_date: ISODate | null;
  is_archived: boolean;
  pin_locked_until: Timestamp | null;
  created_at: Timestamp;
}

export interface PlanBrief {
  id: number;
  start_date: ISODate;
  end_date: ISODate;
  activated_at: Timestamp | null;
}

export interface StudentListItem extends Student {
  active_plan: PlanBrief | null;
}

export interface Subject {
  id: number;
  student_id: number;
  name: string;
  baseline_level: BaselineLevel;
  resource: string | null;
  note: string | null;
  is_archived: boolean;
  created_at: Timestamp;
}

export interface StudentDetail extends Student {
  access_token: string;
  access_path: string;
  subjects: Subject[];
  active_plan: PlanBrief | null;
}

export interface StudentCreated {
  student: Student;
  pin: string;
  access_token: string;
  access_path: string;
}

export interface StudentInput {
  name: string;
  track: string;
  grade: string;
  target_rank: number | null;
  exam_date: ISODate | null;
}

export interface SubjectInput {
  name: string;
  baseline_level: BaselineLevel;
  resource: string | null;
  note: string | null;
}

export type PinResult = { generated: true; pin: string } | { generated: false };

export interface Plan {
  id: number;
  student_id: number;
  start_date: ISODate;
  end_date: ISODate;
  planned_end_date: ISODate | null;
  status: PlanStatus;
  previous_plan_id: number | null;
  activated_at: Timestamp | null;
  completed_at: Timestamp | null;
  created_at: Timestamp;
}

export interface Task {
  id: number;
  plan_id: number;
  subject_id: number;
  subject_name: string;
  title: string;
  task_type: TaskType;
  target_value: number;
  unit: Unit;
  weight: number;
  source: 'counselor' | 'ai';
}

export interface TaskProgress extends Task {
  done_so_far: number;
  progress_pct: number;
  attempted: number | null;
  score_pct: number | null;
}

export interface PlanDetail extends Plan {
  tasks: TaskProgress[];
}

export interface NextPlan extends PlanDetail {
  already_existed: boolean;
  /** How the AI target suggestion went; `null` when the draft already existed. */
  ai_status: 'ok' | 'failed' | 'skipped' | null;
}

export interface CopyMessage {
  plan_id: number;
  message: string;
  source: 'ai' | 'template';
}

export interface TaskInput {
  subject_id: number;
  title: string;
  task_type: TaskType;
  target_value: number;
  unit: Unit;
  weight: number;
}

export interface SubjectAnalysis {
  subject_id: number;
  subject_name: string;
  baseline_level: BaselineLevel;
  completion_pct: number;
  score_pct: number | null;
  attempted_total: number;
  trend: Trend;
  priority: Priority;
  ai_notes: string | null;
}

export interface PlanAnalysis {
  plan_id: number;
  overall_completion_pct: number;
  adherence_pct: number;
  reported_days: number;
  plan_days: number;
  planned_end_date: ISODate | null;
  status_color: StatusColor;
  ai_status: AiStatus | null;
  ai_summary: string | null;
  generated_at: Timestamp | null;
  regenerated_count: number;
  stored: boolean;
  subjects: SubjectAnalysis[];
}

export interface Completion {
  plan: Plan;
  analysis: PlanAnalysis;
}

export interface ActivePlanStatus {
  plan_id: number;
  start_date: ISODate;
  end_date: ISODate;
  plan_days: number;
  elapsed_days: number;
  days_to_end: number;
  ready_to_close: boolean;
  reported_days: number;
  overall_completion_pct: number;
  expected_pct: number;
  adherence_pct: number | null;
  status_color: StatusColor | null;
  last_report_date: ISODate | null;
}

export interface DashboardCard {
  overdue_reports?: number;
  unsettled_reports?: number;
  student_id: number;
  name: string;
  track: string;
  grade: string;
  target_rank: number | null;
  exam_date: ISODate | null;
  days_to_exam: number | null;
  active_plan: ActivePlanStatus | null;
}

export interface Dashboard {
  today: ISODate;
  students: DashboardCard[];
}

export interface HistoryPoint {
  plan_id: number;
  start_date: ISODate;
  end_date: ISODate;
  completion_pct: number;
  score_pct: number | null;
  attempted_total: number;
}

export interface SubjectHistory {
  subject_id: number;
  subject_name: string;
  points: HistoryPoint[];
}

export interface ReportEntry {
  task_id: number;
  amount: number | null;
  correct: number | null;
  wrong: number | null;
  blank: number | null;
  /** Study minutes of the task that day; `null` only for a report saved before time was recorded. */
  minutes: number | null;
}

export interface Report {
  feedback?: import('./motivation').ReviewView;
  activity_kind?: 'legacy' | 'tasks' | 'no_study' | 'unassigned';
  revision?: number;
  plan_id: number;
  report_date: ISODate;
  note: string | null;
  entries: ReportEntry[];
  created_at: Timestamp;
  updated_at: Timestamp;
}

// Student app (backend/internal/reporting/read.go, httpapi/student_auth.go).

export interface StudentProfile {
  name: string;
  track: string;
  grade: string;
}

export interface StudentPlanSummary {
  id: number;
  start_date: ISODate;
  end_date: ISODate;
  activated_at: Timestamp | null;
}

export interface StudentPlanTask {
  id: number;
  subject_id: number;
  subject_name: string;
  title: string;
  task_type: TaskType;
  target_value: number;
  unit: Unit;
  weight: number;
  done_so_far: number;
  progress_pct: number;
  correct_total: number | null;
  wrong_total: number | null;
  blank_total: number | null;
}

export interface StudentPlan {
  plan: StudentPlanSummary;
  tasks: StudentPlanTask[];
  today: ISODate;
  earliest_report_date: ISODate | null;
  latest_report_date: ISODate | null;
}

/** One entry of «برنامه‌های قبلی» (backend/internal/reporting/plans.go): a plan that was ever active. */
export interface StudentPlanItem {
  id: number;
  start_date: ISODate;
  end_date: ISODate;
  planned_end_date: ISODate | null;
  status: PlanStatus;
  activated_at: Timestamp | null;
  completed_at: Timestamp | null;
  /** True only for the active plan. */
  current: boolean;
}

export interface StudentPlanDetail {
  plan: StudentPlanItem;
  tasks: StudentPlanTask[];
  reports: Report[];
}

export type ReportEntryInput =
  | { task_id: number; amount: number; minutes: number }
  | { task_id: number; correct: number; wrong: number; blank: number; minutes: number };

export interface ReportInput {
  report_revision?: number;
  note: string | null;
  entries: ReportEntryInput[];
}

export type StatsScale = 'day' | 'week' | 'month';
export type DayStatus = 'future' | 'no_plan' | 'recorded' | 'missing';

export interface UnitAmount {
  unit: Unit;
  amount: number;
}

export interface StatsDay {
  date: ISODate;
  status: DayStatus;
  /** `null` when the day has no known study time (not recorded, or a legacy report). */
  minutes: number | null;
  questions: number;
  score_pct: number | null;
}

export interface SubjectTime {
  subject_id: number;
  subject_name: string;
  /** `null` when the subject has no known-time entry in the range; never zero. */
  minutes: number | null;
  share_pct: number | null;
  questions: number;
  score_pct: number | null;
  amounts: UnitAmount[];
}

/** One progress row of the requested day (scale `day` only). */
export interface DayEntry {
  task_id: number;
  subject_id: number;
  subject_name: string;
  title: string;
  task_type: TaskType;
  unit: Unit;
  amount: number | null;
  correct: number | null;
  wrong: number | null;
  blank: number | null;
  minutes: number | null;
}

export interface Stats {
  scale: StatsScale;
  from: ISODate;
  to: ISODate;
  today: ISODate;
  plan_days: number;
  recorded_days: number;
  timed_days: number;
  total_minutes: number | null;
  avg_minutes: number | null;
  questions: number;
  score_pct: number | null;
  amounts: UnitAmount[];
  days: StatsDay[];
  subjects: SubjectTime[];
  entries: DayEntry[];
}
