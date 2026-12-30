export type Role = 'presidente' | 'tesoureira' | 'membro';

export type TeamKind = 'racha_ancora' | 'coletivo';

export type PaymentFrequency = 'diaria' | 'mensal';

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
