export type Role = 'presidente' | 'tesoureira' | 'membro';

export type TeamKind = 'racha_ancora' | 'coletivo';

export type PaymentFrequency = 'diaria' | 'mensal';

export type Modality = 'society' | 'futsal' | 'varzea' | 'outros';

export interface ScheduleSlot {
  weekday: string;
  startTime: string;
}

export interface Team {
  id: string;
  name: string;
  kind: TeamKind;
  weekday: string;
  startTime: string;
  venueName: string;
  rentAmountCents: number;
  welcomeText: string;
  inviteCode: string;
  role: Role;
  createdBy: string;
  createdAt: string;
  paymentFrequency?: PaymentFrequency;
  paymentDueDay?: number | null;
  valorAvulsoCents?: number;
  modality?: Modality;
  weekdays?: string[];
  memberMonthlyFeeCents?: number | null;
  expectedMembers?: number | null;
  originTeamId?: string | null;
  lockedAt?: string | null;
  scheduleSlots?: ScheduleSlot[];
}

export interface Member {
  userId: string;
  name: string;
  email: string;
  role: Role;
  joinedAt: string;
}

export interface CreateTeamRequest {
  name: string;
  kind: TeamKind;
  rentAmountCents: number;
  weekday?: string;
  startTime?: string;
  venueName?: string;
  welcomeText?: string;
  paymentFrequency?: PaymentFrequency;
  paymentDueDay?: number | null;
  valorAvulsoCents?: number;
  memberMonthlyFeeCents?: number;
  expectedMembers?: number;
  modality?: Modality;
  weekdays?: string[];
  scheduleSlots?: ScheduleSlot[];
}

export interface UpdateTeamConfigRequest {
  memberMonthlyFeeCents?: number;
  rentAmountCents?: number;
  valorAvulsoCents?: number;
  expectedMembers?: number;
  paymentDueDay?: number;
  weekdays?: string[];
  modality?: Modality;
  applyToCurrentMonth?: boolean;
  scheduleSlots?: ScheduleSlot[];
}

export interface SwitchFrequencyRequest {
  paymentFrequency: PaymentFrequency;
  rentAmountCents?: number;
  memberMonthlyFeeCents?: number;
  expectedMembers?: number;
  paymentDueDay?: number;
  weekdays?: string[];
  weekday?: string;
  startTime?: string;
  valorAvulsoCents?: number;
  modality?: Modality;
}

export interface JoinTeamRequest {
  inviteCode: string;
}

export interface UpdateRoleRequest {
  role: Role;
}

export interface TeamsResponse {
  teams: Team[];
}

export interface MembersResponse {
  members: Member[];
}
