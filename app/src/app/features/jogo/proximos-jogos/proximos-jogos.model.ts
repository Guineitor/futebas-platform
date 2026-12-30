export interface NextGameInfo {
  id: string;
  startsAt: string;
  closesAt: string;
  venueName: string;
  rentAmountCents: number;
  listClosed: boolean;
  confirmedCount: number;
}

export interface GameConfirmedPerson {
  rsvpId: string;
  name: string;
  isFirstTime: boolean;
  userId?: string | null;
}

export interface GameView {
  id: string;
  teamId: string;
  startsAt: string;
  closesAt: string;
  venueName: string;
  rentAmountCents: number;
  listClosed: boolean;
  confirmedCount: number;
  firstTimeCount: number;
  confirmed: GameConfirmedPerson[];
  createdBy: string;
  createdAt: string;
}

export interface GamesResponseView {
  games: GameView[];
}

export interface DailyCardModel {
  gameId: string | null;
  isPersisted: boolean;
  startsAt: string;
  closesAt: string;
  venueName: string;
  rentAmountCents: number;
  listClosed: boolean;
  confirmedCount: number;
  confirmed: GameConfirmedPerson[];
}

export type CardItem = DailyCardModel;
