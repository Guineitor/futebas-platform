import { DailyCardModel, GameView } from './proximos-jogos.model';

export type { DailyCardModel } from './proximos-jogos.model';

const WEEKDAY_MAP: Record<string, number> = {
  domingo: 0,
  segunda: 1,
  'segunda-feira': 1,
  terca: 2,
  'terca-feira': 2,
  quarta: 3,
  'quarta-feira': 3,
  quinta: 4,
  'quinta-feira': 4,
  sexta: 5,
  'sexta-feira': 5,
  sabado: 6
};

const CLOSES_BEFORE_MS = 48 * 60 * 60 * 1000;
const SAME_MINUTE_MS = 60_000;

function normalizeLabel(value: string): string {
  return value
    .trim()
    .toLowerCase()
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '');
}

export function parseWeekdayLabel(s: string): number | null {
  const key = normalizeLabel(s ?? '');
  if (!key) return null;
  return Object.prototype.hasOwnProperty.call(WEEKDAY_MAP, key) ? WEEKDAY_MAP[key] : null;
}

export function parseStartTimeMinutes(s: string): number | null {
  const match = /^(\d{1,2}):(\d{2})(?::(\d{2}))?$/.exec((s ?? '').trim());
  if (!match) return null;
  const hours = Number(match[1]);
  const minutes = Number(match[2]);
  const seconds = match[3] === undefined ? 0 : Number(match[3]);
  if (hours < 0 || hours > 23 || minutes < 0 || minutes > 59 || seconds < 0 || seconds > 59) {
    return null;
  }
  return hours * 60 + minutes;
}

export function nextProjectedDates(
  weekday: string,
  startTime: string,
  count: number,
  now: Date = new Date()
): Date[] {
  const weekdayIndex = parseWeekdayLabel(weekday);
  const startMinutes = parseStartTimeMinutes(startTime);
  if (weekdayIndex === null || startMinutes === null || count <= 0) return [];

  const hours = Math.floor(startMinutes / 60);
  const minutes = startMinutes % 60;
  const result: Date[] = [];

  for (let offset = 0; result.length < count && offset < 366; offset++) {
    const candidate = new Date(
      now.getFullYear(),
      now.getMonth(),
      now.getDate() + offset,
      hours,
      minutes,
      0,
      0
    );
    if (candidate.getDay() === weekdayIndex && candidate.getTime() > now.getTime()) {
      result.push(candidate);
    }
  }
  return result;
}

function fromGame(game: GameView): DailyCardModel {
  return {
    gameId: game.id,
    isPersisted: true,
    startsAt: game.startsAt,
    closesAt: game.closesAt,
    venueName: game.venueName,
    rentAmountCents: game.rentAmountCents,
    listClosed: game.listClosed,
    confirmedCount: game.confirmedCount,
    confirmed: game.confirmed ?? []
  };
}

function fromProjection(date: Date, venueName: string): DailyCardModel {
  return {
    gameId: null,
    isPersisted: false,
    startsAt: date.toISOString(),
    closesAt: new Date(date.getTime() - CLOSES_BEFORE_MS).toISOString(),
    venueName,
    rentAmountCents: 0,
    listClosed: false,
    confirmedCount: 0,
    confirmed: []
  };
}

export function buildDailyCards(
  upcomingGames: GameView[],
  weekday: string,
  startTime: string,
  now: Date = new Date()
): DailyCardModel[] {
  const persisted = upcomingGames.map(fromGame);
  const venueName = upcomingGames[0]?.venueName ?? '';
  const projections = nextProjectedDates(weekday, startTime, 2, now)
    .filter(
      (proj) =>
        !upcomingGames.some(
          (game) => Math.abs(new Date(game.startsAt).getTime() - proj.getTime()) < SAME_MINUTE_MS
        )
    )
    .map((proj) => fromProjection(proj, venueName));

  return [...persisted, ...projections]
    .sort((a, b) => new Date(a.startsAt).getTime() - new Date(b.startsAt).getTime())
    .slice(0, 2);
}
