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

export type LedgerEntryKind =
  | 'charge_payment'
  | 'reversal'
  | 'monthly_fee_payment'
  | 'avulso_payment'
  | 'venue_payment'
  | 'transfer_in'
  | 'transfer_out';

export interface LedgerEntry {
  id: string;
  teamId: string;
  chargeId?: string | null;
  reversesEntryId?: string | null;
  monthlyFeeId?: string | null;
  gameAvulsoId?: string | null;
  venueMonthlyAccountId?: string | null;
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
  hasMore?: boolean;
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
