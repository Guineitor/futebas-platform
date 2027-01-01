export interface VenueMonthlyAccount {
  id: string;
  teamId: string;
  referenceMonth: string;
  amountCents: number;
  dueDate: string;
  status: 'PENDING' | 'PAID';
  paidAt: string | null;
  isOverdue: boolean;
}

export interface VenueAccountsResponse {
  accounts: VenueMonthlyAccount[];
  highlight: VenueMonthlyAccount | null;
  overdueCount: number;
}

export interface VenueAccountStateResponse {
  account: VenueMonthlyAccount;
  overdueCount: number;
}
