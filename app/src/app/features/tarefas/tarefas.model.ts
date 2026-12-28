export type TaskKind = 'bola' | 'coletes' | 'pagar_aluguel' | 'levar_caixa' | 'sumula';
export type TaskStatus = 'open' | 'done' | 'confirmed';

export interface Task {
  id: string;
  teamId: string;
  gameId: string;
  kind: TaskKind;
  status: TaskStatus;
  assigneeId?: string | null;
  assigneeName?: string | null;
  dueDate: string;
  updatedAt: string;
}

export interface TasksResponse {
  gameId: string;
  tasks: Task[];
}

export interface PatchTaskRequest {
  assigneeId?: string | null;
  status?: TaskStatus;
}

export interface GameSummary {
  id: string;
}

export interface GamesResponse {
  games: GameSummary[];
}

export const TASK_TITLES: Record<TaskKind, string> = {
  bola: 'Levar a bola',
  coletes: 'Levar coletes',
  pagar_aluguel: 'Pagar/entregar o aluguel no campo',
  levar_caixa: 'Levar o caixa do racha',
  sumula: 'Fazer a lista/súmula de presença'
};

export const TASK_STATUS_LABELS: Record<TaskStatus, string> = {
  open: 'Em aberto',
  done: 'Concluído',
  confirmed: 'Confirmado'
};
