import { createContext, useCallback, useContext, useState, type ReactNode } from 'react';
import type { ActivityKind, RecoveryTask } from '../api/accountability';
import type { Report } from '../api/types';
import type { FieldValues } from './reportForm';
import type { ReportReadOnlyTask } from './ReportReadOnly';

export interface ReportDraft { values: FieldValues; kind?: ActivityKind; taskRevision?: string; reportRevision?: number; tasks?: RecoveryTask[] }
export interface ReportReceipt { report: Report; tasks: ReportReadOnlyTask[] }
const DraftContext = createContext<{ drafts: Record<string, ReportDraft>; notice: string | null; receipt: ReportReceipt | null; announce: (message: string, receipt?: ReportReceipt | null) => void; clearReceipt: () => void; put: (key: string, value: ReportDraft) => void; drop: (key: string) => void }>({ drafts: {}, notice: null, receipt: null, announce: () => {}, clearReceipt: () => {}, put: () => {}, drop: () => {} });
export function ReportDraftProvider({ children }: { children: ReactNode }) {
  const [drafts, setDrafts] = useState<Record<string, ReportDraft>>({});
  const [notice, setNotice] = useState<string | null>(null);
  const [receipt, setReceipt] = useState<ReportReceipt | null>(null);
  const announce = useCallback((message: string, nextReceipt?: ReportReceipt | null) => { setNotice(message); setReceipt(nextReceipt ?? null); }, []);
  const clearReceipt = useCallback(() => setReceipt(null), []);
  const put = useCallback((key: string, value: ReportDraft) => setDrafts(old => ({ ...old, [key]: value })), []);
  const drop = useCallback((key: string) => setDrafts(old => { const next = { ...old }; delete next[key]; return next; }), []);
  return <DraftContext.Provider value={{ drafts, notice, receipt, announce, clearReceipt, put, drop }}>{children}</DraftContext.Provider>;
}
export const useReportDrafts = () => useContext(DraftContext);
