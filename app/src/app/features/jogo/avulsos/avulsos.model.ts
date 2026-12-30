export interface GameAvulso {
  id: string;
  gameId: string;
  name: string;
  isFirstTime: boolean;
  amountCents: number;
  status: 'PENDING' | 'PAID';
  paidAt: string | null;
  createdAt: string;
}

export interface GameAvulsosResponse {
  avulsos: GameAvulso[];
}

export interface CreateGameAvulsoInput {
  name: string;
  isFirstTime: boolean;
}

export interface SettleGameAvulsoResponse {
  id: string;
  gameId: string;
  amountCents: number;
  status: 'PAID';
  paidAt: string;
}
