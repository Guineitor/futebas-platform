export type ChargeStatus = 'PENDING' | 'PAID' | 'VOID';

export interface Charge {
  id: string;
  teamId: string;
  gameId: string;
  rsvpId: string;
  userId?: string | null;
  displayName: string;
  amountCents: number;
  status: ChargeStatus;
  createdAt: string;
}

export interface ChargesResponse {
  gameId: string;
  rentAmountCents: number;
  charges: Charge[];
}

export type LedgerEntryKind = 'charge_payment' | 'reversal';

export interface LedgerEntry {
  id: string;
  teamId: string;
  chargeId?: string | null;
  reversesEntryId?: string | null;
  kind: LedgerEntryKind;
  signedAmountCents: number;
  note: string;
  displayName?: string;
  createdBy: string;
  createdAt: string;
}

export interface LedgerResponse {
  balanceCents: number;
  entries: LedgerEntry[];
}

export interface CaixaGame {
  id: string;
  startsAt: string;
  venueName: string;
  rentAmountCents: number;
}

export interface GamesResponse {
  games: CaixaGame[];
}
