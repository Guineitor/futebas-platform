export type RsvpStatus = 'confirmed' | 'declined';

export interface ConfirmedPerson {
  rsvpId: string;
  userId?: string | null;
  name: string;
  isFirstTime: boolean;
}

export interface Game {
  id: string;
  teamId: string;
  startsAt: string;
  closesAt: string;
  venueName: string;
  rentAmountCents: number;
  listClosed: boolean;
  confirmedCount: number;
  firstTimeCount: number;
  confirmed: ConfirmedPerson[];
  createdBy: string;
  createdAt: string;
}

export interface CreateGameRequest {
  startsAt: string;
  venueName?: string;
  rentAmountCents: number;
}

export interface RsvpRequest {
  status: RsvpStatus;
  isFirstTime?: boolean;
  guestName?: string;
}

export interface GamesResponse {
  games: Game[];
}
