import { PaymentTaskItem } from '../task-payment/task-payment.model';
import { RachaMemberSummary } from './summary.model';

type TaskOverlayRow = Pick<
  RachaMemberSummary,
  'paymentStatus' | 'isExternal' | 'targetType' | 'externalId' | 'userId'
>;

export function rowHasMoneyPaid(row: Pick<RachaMemberSummary, 'paymentStatus'>): boolean {
  return row.paymentStatus === 'PAID';
}

export function paymentTaskForRow(
  row: TaskOverlayRow,
  tasks: readonly PaymentTaskItem[]
): PaymentTaskItem | null {
  const isExternal = row.isExternal === true || row.targetType === 'external';
  const targetType = isExternal ? 'external' : 'member';
  const targetId = isExternal ? row.externalId || row.userId : row.userId;
  if (!targetId) return null;
  return tasks.find((task) => task.targetType === targetType && task.targetId === targetId) ?? null;
}
