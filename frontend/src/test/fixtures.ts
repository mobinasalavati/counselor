import type {
  ActivePlanStatus,
  CopyMessage,
  Counselor,
  DashboardCard,
  NextPlan,
  Plan,
  PlanAnalysis,
  Report,
  Student,
  StudentDetail,
  StudentPlan,
  StudentPlanDetail,
  StudentPlanItem,
  StudentPlanTask,
  StudentProfile,
  Stats,
  Subject,
  TaskProgress,
} from '../api/types';

/** The fixed "today" used by fixtures (Gregorian). */
export const TODAY = '2026-10-08';

/** A well-formed student access token (43 URL-safe characters). */
export const ACCESS_TOKEN = 'A'.repeat(43);

export function aStudentProfile(over: Partial<StudentProfile> = {}): StudentProfile {
  return { name: 'سارا احمدی', track: 'ریاضی', grade: 'دوازدهم', ...over };
}

export function aStudentPlanTask(over: Partial<StudentPlanTask> = {}): StudentPlanTask {
  return {
    id: 100,
    subject_id: 10,
    subject_name: 'ریاضی',
    title: 'فصل ۲ مشتق',
    task_type: 'study',
    target_value: 120,
    unit: 'page',
    weight: 2,
    done_so_far: 30,
    progress_pct: 25,
    correct_total: null,
    wrong_total: null,
    blank_total: null,
    ...over,
  };
}

export function aStudentPlan(over: Partial<StudentPlan> = {}): StudentPlan {
  return {
    plan: {
      id: 7,
      start_date: '2026-10-01',
      end_date: '2026-10-14',
      activated_at: '2026-09-30T08:00:00Z',
    },
    tasks: [
      aStudentPlanTask(),
      aStudentPlanTask({
        id: 101,
        subject_id: 11,
        subject_name: 'فیزیک',
        title: 'تست فصل ۱',
        task_type: 'test',
        unit: 'question',
        target_value: 200,
        weight: 1,
        done_so_far: 50,
        progress_pct: 25,
        correct_total: 30,
        wrong_total: 15,
        blank_total: 5,
      }),
    ],
    today: TODAY,
    earliest_report_date: '2026-10-07',
    latest_report_date: TODAY,
    ...over,
  };
}

export function aCounselor(over: Partial<Counselor> = {}): Counselor {
  return { id: 1, email: 'maryam@example.com', name: 'مریم کریمی', ai_enabled: true, ...over };
}

export function aStudent(over: Partial<Student> = {}): Student {
  return {
    id: 1,
    name: 'سارا احمدی',
    track: 'ریاضی',
    grade: 'دوازدهم',
    target_rank: 500,
    exam_date: '2027-06-20',
    is_archived: false,
    pin_locked_until: null,
    created_at: '2026-09-01T08:00:00Z',
    ...over,
  };
}

export function aSubject(over: Partial<Subject> = {}): Subject {
  return {
    id: 10,
    student_id: 1,
    name: 'ریاضی',
    baseline_level: 'medium',
    resource: null,
    note: null,
    is_archived: false,
    created_at: '2026-09-01T08:00:00Z',
    ...over,
  };
}

export function aStudentDetail(over: Partial<StudentDetail> = {}): StudentDetail {
  return {
    ...aStudent(),
    access_token: 'tok_abcdefghijklmnopqrstuvwxyz012345',
    access_path: '/s/tok_abcdefghijklmnopqrstuvwxyz012345',
    subjects: [aSubject()],
    active_plan: null,
    ...over,
  };
}

export function aPlan(over: Partial<Plan> = {}): Plan {
  return {
    id: 5,
    student_id: 1,
    start_date: '2026-10-01',
    end_date: '2026-10-14',
    planned_end_date: null,
    status: 'draft',
    previous_plan_id: null,
    activated_at: null,
    completed_at: null,
    created_at: '2026-09-30T08:00:00Z',
    ...over,
  };
}

export function aTaskProgress(over: Partial<TaskProgress> = {}): TaskProgress {
  return {
    id: 100,
    plan_id: 5,
    subject_id: 10,
    subject_name: 'ریاضی',
    title: 'حل تمرین مشتق',
    task_type: 'study',
    target_value: 40,
    unit: 'question',
    weight: 1,
    source: 'counselor',
    done_so_far: 10,
    progress_pct: 25,
    attempted: null,
    score_pct: null,
    ...over,
  };
}

export function anActivePlanStatus(
  over: Partial<ActivePlanStatus> = {},
): ActivePlanStatus {
  return {
    plan_id: 5,
    start_date: '2026-10-01',
    end_date: '2026-10-14',
    plan_days: 14,
    elapsed_days: 8,
    days_to_end: 6,
    ready_to_close: false,
    reported_days: 6,
    overall_completion_pct: 52.5,
    expected_pct: 57.1,
    adherence_pct: 75,
    status_color: 'yellow',
    last_report_date: '2026-10-07',
    ...over,
  };
}

export function aDashboardCard(over: Partial<DashboardCard> = {}): DashboardCard {
  return {
    student_id: 1,
    name: 'سارا احمدی',
    track: 'ریاضی',
    grade: 'دوازدهم',
    target_rank: 500,
    exam_date: '2027-06-20',
    days_to_exam: 255,
    active_plan: anActivePlanStatus(),
    ...over,
  };
}

export function anAnalysis(over: Partial<PlanAnalysis> = {}): PlanAnalysis {
  return {
    plan_id: 5,
    overall_completion_pct: 80,
    adherence_pct: 85.7,
    reported_days: 12,
    plan_days: 14,
    planned_end_date: null,
    status_color: 'green',
    ai_status: 'skipped',
    ai_summary: null,
    generated_at: null,
    regenerated_count: 0,
    stored: true,
    subjects: [
      {
        subject_id: 10,
        subject_name: 'ریاضی',
        baseline_level: 'medium',
        completion_pct: 80,
        score_pct: 62.5,
        attempted_total: 120,
        trend: 'improving',
        priority: 'medium',
        ai_notes: null,
      },
    ],
    ...over,
  };
}

export function aNextPlan(over: Partial<NextPlan> = {}): NextPlan {
  return {
    ...aPlan(),
    tasks: [aTaskProgress()],
    already_existed: false,
    ai_status: 'ok',
    ...over,
  };
}

export function aCopyMessage(over: Partial<CopyMessage> = {}): CopyMessage {
  return {
    plan_id: 5,
    message: 'سلام سارا جان\nکارهای این هفته:\n- ریاضی: ۳۰ صفحه',
    source: 'ai',
    ...over,
  };
}

export function aReport(over: Partial<Report> = {}): Report {
  return {
    plan_id: 5,
    report_date: '2026-10-07',
    note: null,
    entries: [
      { task_id: 100, amount: 10, correct: null, wrong: null, blank: null, minutes: 30 },
    ],
    created_at: '2026-10-07T18:00:00Z',
    updated_at: '2026-10-07T18:00:00Z',
    ...over,
  };
}

export function aStudentPlanItem(over: Partial<StudentPlanItem> = {}): StudentPlanItem {
  return {
    id: 7,
    start_date: '2026-10-01',
    end_date: '2026-10-14',
    planned_end_date: null,
    status: 'active',
    activated_at: '2026-09-30T08:00:00Z',
    completed_at: null,
    current: true,
    ...over,
  };
}

export function aStudentPlanDetail(over: Partial<StudentPlanDetail> = {}): StudentPlanDetail {
  return {
    plan: aStudentPlanItem({
      id: 5,
      start_date: '2026-09-01',
      end_date: '2026-09-14',
      status: 'completed',
      completed_at: '2026-09-15T08:00:00Z',
      current: false,
    }),
    tasks: [aStudentPlanTask()],
    reports: [aReport({ plan_id: 5, report_date: '2026-09-02' })],
    ...over,
  };
}

/** A week (Saturday 2026-10-03 .. Friday 2026-10-09) with 5 plan days, 2 of them recorded (90 + 60 minutes). */
export function aStats(over: Partial<Stats> = {}): Stats {
  return {
    scale: 'week',
    from: '2026-10-03',
    to: '2026-10-09',
    today: TODAY,
    plan_days: 5,
    recorded_days: 2,
    timed_days: 2,
    total_minutes: 150,
    avg_minutes: 75,
    questions: 40,
    score_pct: 55,
    amounts: [{ unit: 'page', amount: 20 }],
    days: [
      { date: '2026-10-03', status: 'no_plan', minutes: null, questions: 0, score_pct: null },
      { date: '2026-10-04', status: 'recorded', minutes: 90, questions: 40, score_pct: 55 },
      { date: '2026-10-05', status: 'missing', minutes: null, questions: 0, score_pct: null },
      { date: '2026-10-06', status: 'recorded', minutes: 60, questions: 0, score_pct: null },
      { date: '2026-10-07', status: 'missing', minutes: null, questions: 0, score_pct: null },
      { date: '2026-10-08', status: 'missing', minutes: null, questions: 0, score_pct: null },
      { date: '2026-10-09', status: 'future', minutes: null, questions: 0, score_pct: null },
    ],
    subjects: [
      {
        subject_id: 10,
        subject_name: 'ریاضی',
        minutes: 90,
        share_pct: 60,
        questions: 40,
        score_pct: 55,
        amounts: [],
      },
      {
        subject_id: 11,
        subject_name: 'فیزیک',
        minutes: 60,
        share_pct: 40,
        questions: 0,
        score_pct: null,
        amounts: [{ unit: 'page', amount: 20 }],
      },
    ],
    entries: [],
    ...over,
  };
}
