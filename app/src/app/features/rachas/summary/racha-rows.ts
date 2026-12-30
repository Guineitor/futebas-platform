import {
  ExternalParticipantItem,
  GameChargeItem,
  MonthlyFeeSummaryItem,
  PaymentStatus,
  RachaMemberSummary
} from './summary.model';

// Para externos sem conta usamos role interno 'membro' apenas como fallback de tipo;
// o template nunca exibe esse papel: usa member.isExternal ? 'Externo' : roleLabel(member.role).

function externalCharges(nickname: string, charges: GameChargeItem[]): GameChargeItem[] {
  const target = nickname.trim().toLowerCase();
  if (!target) return [];
  return charges.filter(
    (charge) => charge.userId == null && charge.displayName?.trim().toLowerCase() === target
  );
}

export function pendingChargeForExternal(
  nickname: string,
  charges: GameChargeItem[]
): GameChargeItem | undefined {
  return externalCharges(nickname, charges).find((charge) => charge.status === 'PENDING');
}

function statusForExternal(nickname: string, charges: GameChargeItem[]): PaymentStatus | null {
  const own = externalCharges(nickname, charges);
  if (own.some((charge) => charge.status === 'PENDING')) return 'PENDING';
  if (own.some((charge) => charge.status === 'PAID')) return 'PAID';
  return own.some((charge) => charge.status === 'VOID') ? 'VOID' : null;
}

export function mapExternalDailyRow(
  external: ExternalParticipantItem,
  charges: GameChargeItem[]
): RachaMemberSummary {
  const pending = pendingChargeForExternal(external.nickname, charges);
  return {
    userId: external.id,
    rowKey: `ext:${external.id}`,
    targetType: 'external',
    isExternal: true,
    externalId: external.id,
    name: external.nickname,
    role: 'membro',
    paymentAmountCents: pending ? pending.amountCents : null,
    paymentStatus: statusForExternal(external.nickname, charges)
  };
}

export function mapMonthlyFeeRow(fee: MonthlyFeeSummaryItem): RachaMemberSummary {
  const externalId = fee.externalId ?? undefined;
  if (fee.isExternal || externalId) {
    return {
      userId: fee.userId ?? '',
      rowKey: `ext:${externalId ?? fee.userId ?? fee.name}`,
      targetType: 'external',
      isExternal: true,
      externalId: externalId ?? '',
      name: fee.name,
      role: fee.role ?? 'membro',
      amountCents: fee.amountCents,
      paymentAmountCents: fee.amountCents,
      paymentStatus: fee.status
    };
  }
  return {
    userId: fee.userId,
    rowKey: `user:${fee.userId}`,
    targetType: 'member',
    name: fee.name,
    role: fee.role,
    amountCents: fee.amountCents,
    paymentAmountCents: fee.amountCents,
    paymentStatus: fee.status
  };
}
