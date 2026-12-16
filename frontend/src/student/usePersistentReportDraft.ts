import { useCallback, useEffect, useRef, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { draftKey, getDraft, saveDraft, type DraftEnvelope } from '../api/motivation';
import { isApiError } from '../api/errors';
import type { ReportDraft } from './ReportDrafts';
import { initialValues } from './reportForm';

interface Options { planId: number; date: string; draft: ReportDraft; onRestore: (draft: ReportDraft) => void; active: boolean; hasLocalDraft: boolean }
type Phase = 'loading' | 'ready' | 'pending' | 'saving' | 'saved' | 'error';
function canonical(value: unknown): unknown { if (Array.isArray(value)) return value.map(canonical); if (value !== null && typeof value === 'object') return Object.fromEntries(Object.entries(value).sort(([a], [b]) => a.localeCompare(b)).map(([key, item]) => [key, canonical(item)])); return value; }
const signature = (draft: ReportDraft) => JSON.stringify(canonical(draft));

export function usePersistentReportDraft({ planId, date, draft, onRestore, active, hasLocalDraft }: Options) {
  const client = useQueryClient();
  const query = useQuery({ queryKey: draftKey(planId, date), queryFn: () => getDraft(planId, date), retry: false, staleTime: 0 });
  const [phase, setPhase] = useState<Phase>('loading');
  const [conflict, setConflict] = useState<DraftEnvelope | null>(null);
  const latest = useRef(draft); latest.current = draft;
  const restore = useRef(onRestore); restore.current = onRestore;
  const initial = useRef(signature(draft));
  const memory = useRef(hasLocalDraft);
  const initialized = useRef(false), mounted = useRef(true), saving = useRef(false);
  const revision = useRef(0), epoch = useRef(0);
  const savedSignature = useRef(initial.current);
  const conflicted = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const allowed = useRef(active); allowed.current = active;
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; epoch.current++; if (timer.current) clearTimeout(timer.current); }; }, []);
  useEffect(() => {
    if (initialized.current || (!query.data && !query.isError)) return;
    initialized.current = true;
    if (query.isError) { setPhase('error'); return; }
    const envelope = query.data as DraftEnvelope;
    revision.current = envelope.draft?.revision ?? 0;
    const saved = envelope.draft;
    if (envelope.report && (latest.current.reportRevision ?? 0) !== envelope.report_revision) { conflicted.current = true; setConflict(envelope); setPhase('error'); return; }
    if (saved) {
      const server = { ...saved.data, reportRevision: saved.base_report_revision, taskRevision: saved.task_revision };
      const editedWhileLoading = signature(latest.current) !== initial.current;
      if ((memory.current || editedWhileLoading) && signature(latest.current) !== signature(server)) { conflicted.current = true; setConflict(envelope); setPhase('ready'); return; }
      savedSignature.current = signature(server); restore.current(server); setPhase('saved');
    } else { if (memory.current) savedSignature.current = ''; setPhase('ready'); }
  }, [query.data, query.isError]);

  const save = useCallback(async () => {
    if (!allowed.current || !initialized.current || saving.current || conflicted.current) return;
    const data = latest.current, sent = signature(data);
    if (sent === savedSignature.current) return;
    if (timer.current) clearTimeout(timer.current);
    const attempt = epoch.current; saving.current = true; setPhase('saving');
    try {
      const envelope = await saveDraft(planId, date, revision.current, data);
      if (!mounted.current || attempt !== epoch.current) return;
      revision.current = envelope.draft?.revision ?? 0;
      savedSignature.current = sent;
      client.setQueryData(draftKey(planId, date), envelope);
      setPhase(signature(latest.current) === sent ? 'saved' : 'pending');
    } catch (error) {
      if (!mounted.current || attempt !== epoch.current) return;
      if (isApiError(error, 'draft_changed') || isApiError(error, 'report_changed')) {
        if (isApiError(error, 'report_changed')) { void client.invalidateQueries({ queryKey: ['student', 'reports'] }); void client.invalidateQueries({ queryKey: ['student', 'obligations'] }); }
        try { const envelope = await getDraft(planId, date); if (mounted.current && attempt === epoch.current) { conflicted.current = true; setConflict(envelope); } } catch { /* Keep the local input; a retry can load the remote revision. */ }
      }
      setPhase('error');
    } finally { saving.current = false; }
  }, [client, date, planId]);
  const text = signature(draft);
  useEffect(() => {
    if (!active || !initialized.current || conflicted.current || saving.current || text === savedSignature.current || phase === 'error') return;
    setPhase('pending'); timer.current = setTimeout(() => { void save(); }, 3000);
    return () => { if (timer.current) clearTimeout(timer.current); };
  }, [active, text, save, phase]);
  const choose = useCallback((mine: boolean) => {
    if (!conflict) return;
    const envelope = conflict;
    revision.current = envelope.draft?.revision ?? 0; conflicted.current = false; setConflict(null);
    if (mine) {
      const kept = { ...latest.current, reportRevision: envelope.report_revision };
      latest.current = kept; restore.current(kept); setPhase('pending');
      void save();
    } else if (envelope.draft) {
      const loaded = { ...envelope.draft.data, reportRevision: envelope.draft.base_report_revision, taskRevision: envelope.draft.task_revision };
      savedSignature.current = signature(loaded); latest.current = loaded; restore.current(loaded); setPhase('saved');
    } else if (envelope.report) {
      const loaded = { ...latest.current, values: initialValues(latest.current.tasks ?? [], envelope.report), reportRevision: envelope.report_revision, kind: envelope.report.activity_kind === 'no_study' || envelope.report.activity_kind === 'unassigned' ? envelope.report.activity_kind : 'tasks' as const };
      savedSignature.current = signature(loaded); latest.current = loaded; restore.current(loaded); setPhase('ready');
    } else { setPhase('ready'); }
  }, [conflict, save]);
  const markSubmitted = useCallback((accepted: ReportDraft, reportRevision: number) => {
    epoch.current++; if (timer.current) clearTimeout(timer.current);
    revision.current = 0; conflicted.current = false; setConflict(null); initialized.current = true;
    savedSignature.current = signature(accepted); latest.current = accepted; setPhase('ready');
    client.setQueryData(draftKey(planId, date), { draft: null, editable: active, expires_at: null, report_revision: reportRevision });
  }, [active, client, date, planId]);
  const retry = () => { if (!query.data) { initialized.current = false; void query.refetch(); } else { setPhase('pending'); void save(); } };
  return { phase, conflict, save, choose, retry, markSubmitted };
}
export type DraftPersistence = ReturnType<typeof usePersistentReportDraft>;
