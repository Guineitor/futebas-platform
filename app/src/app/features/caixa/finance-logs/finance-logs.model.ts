export interface FinanceLogEntry {
  id: string;
  actorUserId: string | null;
  actorUsername: string;
  action: string;
  field: string;
  oldValue: string | null;
  newValue: string | null;
  referenceMonth: string | null;
  appliedCurrentCompetence: boolean;
  note: string | null;
  createdAt: string;
}

export interface FinanceLogsResponse {
  logs: FinanceLogEntry[];
}
