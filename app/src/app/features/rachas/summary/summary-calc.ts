import { Role } from '../../../core/team/team.model';
import { GameChargeItem, MonthlyFeesSummaryResponse } from './summary.model';

const brlFormatter = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' });
const dateFormatter = new Intl.DateTimeFormat('pt-BR', {
  day: '2-digit',
  month: '2-digit',
  year: 'numeric'
});

export function formatBrlCents(amountCents: number): string {
  return brlFormatter.format(amountCents / 100);
}

export function formatDateBr(isoOrDate: string): string {
  const civilMatch = /^(\d{4})-(\d{2})-(\d{2})$/.exec(isoOrDate.trim());
  if (civilMatch) return `${civilMatch[3]}/${civilMatch[2]}/${civilMatch[1]}`;
  return dateFormatter.format(new Date(isoOrDate));
}

export function pendingAmountForUser(userId: string, charges: GameChargeItem[]): number | null {
  const pending = charges.find((charge) => charge.userId === userId && charge.status === 'PENDING');
  return pending ? pending.amountCents : null;
}

export function monthlyChargeReferenceDate(
  summary: Pick<MonthlyFeesSummaryResponse, 'dueDate' | 'dueDay' | 'month'>
): string {
  if (summary.dueDate) return formatDateBr(summary.dueDate);
  if (summary.dueDay && /^\d{4}-\d{2}$/.test(summary.month)) {
    const day = String(summary.dueDay).padStart(2, '0');
    return formatDateBr(`${summary.month}-${day}`);
  }
  return 'mês corrente';
}

export function roleLabel(role: Role): string {
  const labels: Record<Role, string> = {
    presidente: 'Presidente',
    tesoureira: 'Tesoureira',
    membro: 'Membro'
  };
  return labels[role];
}

export function computeRemainingDailyCents(rentAmountCents: number, charges: GameChargeItem[]): number {
  const paidCents = charges
    .filter((charge) => charge.status === 'PAID')
    .reduce((sum, charge) => sum + charge.amountCents, 0);
  return Math.max(0, rentAmountCents - paidCents);
}

export function computeDailyPerMember(
  rentAmountCents: number,
  charges: GameChargeItem[],
  confirmedCount: number,
  memberCount: number
): { perMemberCents: number | null; isEstimate: boolean; hasCentAdjustment: boolean } {
  const validCharges = charges.filter((charge) => charge.status !== 'VOID');
  if (validCharges.length > 0) {
    const amounts = validCharges.map((charge) => charge.amountCents);
    const minAmount = Math.min(...amounts);
    return {
      perMemberCents: minAmount,
      isEstimate: false,
      hasCentAdjustment: Math.max(...amounts) !== minAmount
    };
  }

  // Sem rateio gerado, prioriza confirmados; usa total de membros apenas como fallback de exibição.
  const divisor = confirmedCount > 0 ? confirmedCount : memberCount;
  if (rentAmountCents === 0) {
    return { perMemberCents: 0, isEstimate: true, hasCentAdjustment: false };
  }
  if (divisor <= 0) {
    return { perMemberCents: null, isEstimate: true, hasCentAdjustment: false };
  }
  return {
    perMemberCents: Math.floor(rentAmountCents / divisor),
    isEstimate: true,
    hasCentAdjustment: rentAmountCents % divisor !== 0
  };
}
