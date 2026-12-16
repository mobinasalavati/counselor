import { createContext, useContext } from 'react';
import type { ReportingStatus } from '../api/accountability';

export const ReportingStatusContext = createContext<ReportingStatus | undefined>(undefined);
export const useReportingStatus = () => useContext(ReportingStatusContext);
