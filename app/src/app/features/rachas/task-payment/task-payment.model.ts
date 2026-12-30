export type PaymentTaskKey =
  | 'lavar_coletes'
  | 'costurar_coletes'
  | 'levar_bola'
  | 'sumula_caixa'
  | 'outros';

export type PaymentTaskTargetType = 'member' | 'external';

export interface PaymentTaskItem {
  id: string;
  targetType: PaymentTaskTargetType;
  targetId: string;
  targetName: string;
  taskKey: PaymentTaskKey;
  taskLabel: string;
  note: string;
  confirmedBy: string;
  createdAt: string;
}

export interface PaymentTasksListResponse {
  items: PaymentTaskItem[];
}

export interface CreatePaymentTaskInput {
  month?: string;
  gameId?: string;
  targetType: PaymentTaskTargetType;
  targetId: string;
  taskKey: PaymentTaskKey;
  note?: string;
}

export interface PaymentTaskOption {
  key: PaymentTaskKey;
  label: string;
}

export const PAYMENT_TASK_OPTIONS: readonly PaymentTaskOption[] = [
  { key: 'lavar_coletes', label: 'Lavar coletes' },
  { key: 'costurar_coletes', label: 'Costurar / remendar coletes' },
  { key: 'levar_bola', label: 'Levar a bola' },
  { key: 'sumula_caixa', label: 'Fazer a lista / súmula ou levar o caixa' },
  { key: 'outros', label: 'Outros' }
];

export function paymentTaskLabel(key: PaymentTaskKey): string {
  return PAYMENT_TASK_OPTIONS.find((option) => option.key === key)?.label ?? '';
}
