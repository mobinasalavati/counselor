import type { DashboardCard } from '../../api/types';

export interface CohortEntry { id: number; name: string; track: string; createdAt?: string; card?: DashboardCard }
export interface CohortFilter { track: string; search: string; sort: string; status: string }
const collator = new Intl.Collator('fa', { numeric: true });
export const normalize = (value: string) => value.normalize('NFKC').replace(/ي/g, 'ی').replace(/ك/g, 'ک').replace(/[\s\u200c]+/g, ' ').trim().toLocaleLowerCase('fa');
export function progressOf(entry: CohortEntry): number | undefined {
  const plan = entry.card?.active_plan;
  return plan && plan.elapsed_days > 0 ? plan.overall_completion_pct : undefined;
}
export function needsFollowup(entry: CohortEntry, today: string): boolean | undefined {
  const card = entry.card;
  if (!card) return undefined;
  if ((card.overdue_reports ?? 0) > 0 || card.active_plan?.status_color === 'red' || (card.active_plan && today > card.active_plan.end_date)) return true;
  return knownOverdue(entry) ? false : undefined;
}
function knownOverdue(entry: CohortEntry): boolean {
  const value = entry.card?.overdue_reports;
  return typeof value === 'number' && Number.isFinite(value) && value >= 0;
}
export function endedPlan(entry: CohortEntry, today: string): boolean | undefined {
  if (!entry.card || !today) return undefined;
  return entry.card.active_plan !== null && today > entry.card.active_plan.end_date;
}
export function matchesCohortStatus(entry: CohortEntry, status: string, today: string): boolean | undefined {
  if (status === 'attention') return needsFollowup(entry, today);
  if (status === 'overdue') return knownOverdue(entry) ? (entry.card?.overdue_reports ?? 0) > 0 : undefined;
  if (status === 'ended_plan') return endedPlan(entry, today);
  if (status === 'no_plan') return entry.card ? entry.card.active_plan === null : undefined;
  return true;
}
export function dashboardSummary(entries: CohortEntry[], today: string) {
  function count(status: string) {
    const values = entries.map(entry => matchesCohortStatus(entry, status, today));
    return { count: values.filter(value => value === true).length, known: values.filter(value => value !== undefined).length };
  }
  return { total: entries.length, attention: count('attention'), overdue: count('overdue'), ended: count('ended_plan') };
}
export function dashboardEntries(entries: CohortEntry[], today: string): CohortEntry[] {
  const group = (entry: CohortEntry) => matchesCohortStatus(entry, 'overdue', today) ? 0 : endedPlan(entry, today) ? 1 : entry.card?.active_plan?.status_color === 'red' ? 2 : 3;
  return [...entries].sort((a, b) => group(a) - group(b) || collator.compare(a.name, b.name) || a.id - b.id);
}
function compareMetric(a: number | undefined, b: number | undefined, descending: boolean): number {
  if (a === undefined || !Number.isFinite(a)) return b === undefined || !Number.isFinite(b) ? 0 : 1;
  if (b === undefined || !Number.isFinite(b)) return -1;
  return descending ? b - a : a - b;
}
export function selectCohort(entries: CohortEntry[], filter: CohortFilter, today: string): CohortEntry[] {
  return entries.filter(entry => {
    if (filter.track && normalize(entry.track) !== normalize(filter.track)) return false;
    if (filter.search && !normalize(entry.name).includes(normalize(filter.search))) return false;
    return matchesCohortStatus(entry, filter.status, today) === true;
  }).sort((a, b) => {
    let order = 0;
    if (filter.sort === 'progress_asc' || filter.sort === 'progress_desc') order = compareMetric(progressOf(a), progressOf(b), filter.sort === 'progress_desc');
    if (filter.sort === 'overdue') order = compareMetric(a.card?.overdue_reports, b.card?.overdue_reports, true);
    if (filter.sort === 'attention') {
      const av = needsFollowup(a, today), bv = needsFollowup(b, today);
      order = compareMetric(av === undefined ? undefined : Number(av), bv === undefined ? undefined : Number(bv), true) || compareMetric(a.card?.overdue_reports, b.card?.overdue_reports, true);
    }
    if (filter.sort === 'newest') order = compareMetric(a.createdAt ? Date.parse(a.createdAt) : undefined, b.createdAt ? Date.parse(b.createdAt) : undefined, true);
    return order || collator.compare(a.name, b.name) || a.id - b.id;
  });
}
export function cohortSummary(entries: CohortEntry[], today: string, metricsAvailable = false) {
  const progress = entries.map(progressOf).filter((value): value is number => value !== undefined && Number.isFinite(value));
  const overdueEntries = entries.filter(knownOverdue);
  const knownAttention = entries.filter(entry => needsFollowup(entry, today) !== undefined);
  return {
    count: entries.length,
    overdue: overdueEntries.length ? overdueEntries.reduce((sum, entry) => sum + (entry.card?.overdue_reports ?? 0), 0) : entries.length === 0 && metricsAvailable ? 0 : null,
    overdueKnown: overdueEntries.length,
    attention: knownAttention.length ? knownAttention.filter(entry => needsFollowup(entry, today)).length : entries.length === 0 && metricsAvailable ? 0 : null,
    attentionKnown: knownAttention.length,
    started: progress.length,
    meanProgress: progress.length ? progress.reduce((sum, value) => sum + value, 0) / progress.length : null,
  };
}
