export type PaymentFrequency = 'diaria' | 'mensal';
export type PaymentStatus = 'PENDING' | 'PAID' | 'VOID';
export type MemberRole = 'presidente' | 'tesoureira' | 'membro';

export interface PaymentFrequencyFields {
  paymentFrequency?: PaymentFrequency;
}

export interface GameSummaryItem {
  id: string;
  startsAt: string;
  venueName: string;
  rentAmountCents: number;
  confirmedCount: number;
}

export interface GamesSummaryResponse {
  games: GameSummaryItem[];
}

export interface GameChargeItem {
  id: string;
  userId?: string | null;
  amountCents: number;
  status: PaymentStatus;
  displayName?: string;
}

export interface ChargesSummaryResponse {
  gameId: string;
  rentAmountCents: number;
  charges: GameChargeItem[];
}

export interface RachaMemberSummary {
  userId: string;
  name: string;
  role: MemberRole;
  amountCents?: number | null;
  paymentAmountCents?: number | null;
  paymentStatus?: PaymentStatus | null;
  rowKey?: string;
  targetType?: 'member' | 'external';
  externalId?: string;
  isExternal?: boolean;
  hasBall?: boolean;
}

export interface ExternalParticipantItem {
  id: string;
  nickname: string;
  active?: boolean;
  hasBall?: boolean;
}

export interface ExternalsListResponse {
  externals: ExternalParticipantItem[];
}

export interface MemberSummaryResponse {
  members: {
    userId: string;
    name: string;
    role: MemberRole;
    hasBall?: boolean;
  }[];
}

export interface MonthlyFeeSummaryItem {
  userId: string;
  name: string;
  role: MemberRole;
  amountCents: number;
  status: 'PENDING' | 'PAID';
  paidAt: string | null;
  externalId?: string | null;
  isExternal?: boolean;
}

export interface MonthlyFeesSummaryResponse {
  month: string;
  paymentFrequency: PaymentFrequency;
  dueDay: number | null;
  dueDate: string | null;
  monthlyTargetCents: number;
  baseAmountCents: number;
  paidCents: number;
  remainingCents: number;
  fees: MonthlyFeeSummaryItem[];
}

export interface RachaSummaryViewModel {
  mode: PaymentFrequency;
  nextGameDateLabel: string | null;
  referenceDateIso: string | null;
  dueLabel: string | null;
  perMemberLabel: string | null;
  perMemberIsEstimate: boolean;
  perMemberNote: string;
  remainingCents: number | null;
  members: RachaMemberSummary[];
  venueName?: string | null;
  month?: string | null;
  monthLabel?: string | null;
  monthlyTargetLabel?: string | null;
  chargeReferenceDate?: string | null;
}

export interface SettleMonthlyFeeResponse {
  userId: string;
  month: string;
  amountCents: number;
  status: 'PAID';
  paidAt: string;
}

export interface ReverseMonthlyFeeResponse {
  userId: string | null;
  externalId: string | null;
  isExternal: boolean;
  month: string;
  amountCents: number;
  status: 'PENDING';
  paidAt: string | null;
}
