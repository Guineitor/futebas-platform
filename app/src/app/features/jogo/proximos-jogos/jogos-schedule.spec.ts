import { describe, expect, it } from 'vitest';
import {
  buildDailyCards,
  nextProjectedDates,
  parseStartTimeMinutes,
  parseWeekdayLabel
} from './jogos-schedule';
import { GameView } from './proximos-jogos.model';

function makeGame(id: string, startsAt: string, venueName = 'Quadra Central'): GameView {
  return {
    id,
    teamId: 't1',
    startsAt,
    closesAt: new Date(new Date(startsAt).getTime() - 48 * 3600 * 1000).toISOString(),
    venueName,
    rentAmountCents: 20000,
    listClosed: false,
    confirmedCount: 1,
    firstTimeCount: 0,
    confirmed: [{ rsvpId: 'r1', name: 'Ana', isFirstTime: false, userId: 'u1' }],
    createdBy: 'u1',
    createdAt: '2026-12-01T12:00:00.000Z'
  };
}

describe('parseWeekdayLabel', () => {
  it('mapeia labels completos e curtos com e sem acento, ignorando caixa e espaços', () => {
    expect(parseWeekdayLabel('domingo')).toBe(0);
    expect(parseWeekdayLabel('  Segunda-feira ')).toBe(1);
    expect(parseWeekdayLabel('segunda')).toBe(1);
    expect(parseWeekdayLabel('terça-feira')).toBe(2);
    expect(parseWeekdayLabel('TERCA')).toBe(2);
    expect(parseWeekdayLabel('quarta-feira')).toBe(3);
    expect(parseWeekdayLabel('Quinta')).toBe(4);
    expect(parseWeekdayLabel('sexta-feira')).toBe(5);
    expect(parseWeekdayLabel('Sábado')).toBe(6);
    expect(parseWeekdayLabel('sabado')).toBe(6);
    expect(parseWeekdayLabel('sáb')).toBeNull();
  });

  it('retorna null para vazio ou desconhecido', () => {
    expect(parseWeekdayLabel('')).toBeNull();
    expect(parseWeekdayLabel('   ')).toBeNull();
    expect(parseWeekdayLabel('feriado')).toBeNull();
  });
});

describe('parseStartTimeMinutes', () => {
  it('converte HH:MM e HH:MM:SS em minutos desde meia-noite', () => {
    expect(parseStartTimeMinutes('00:00')).toBe(0);
    expect(parseStartTimeMinutes('09:05')).toBe(545);
    expect(parseStartTimeMinutes('19:30:20')).toBe(1170);
    expect(parseStartTimeMinutes(' 23:59 ')).toBe(1439);
  });

  it('rejeita horários inválidos', () => {
    for (const bad of ['24:00', '12:60', '19:00:60', '12:3', 'abc', '', '7']) {
      expect(parseStartTimeMinutes(bad)).toBeNull();
    }
  });
});

describe('nextProjectedDates', () => {
  it('devolve N próximas ocorrências estritamente futuras no weekday/horário local corretos', () => {
    const now = new Date(2026, 11, 28, 10, 0, 0, 0); // segunda 10h
    const dates = nextProjectedDates('segunda-feira', '19:00', 2, now);
    expect(dates).toHaveLength(2);
    expect(dates[0].getFullYear()).toBe(2026);
    expect(dates[0].getMonth()).toBe(11);
    expect(dates[0].getDate()).toBe(28);
    expect(dates[0].getHours()).toBe(19);
    expect(dates[0].getMinutes()).toBe(0);
    expect(dates[0].getSeconds()).toBe(0);
    expect(dates[1].getDate()).toBe(4);
    expect(dates[1].getMonth()).toBe(0);
    expect(dates[1].getDay()).toBe(1);
  });

  it('inclui hoje mais tarde e exclui hoje quando o horário já passou ou é exatamente igual', () => {
    const laterToday = nextProjectedDates(
      'segunda',
      '19:00',
      2,
      new Date(2026, 11, 28, 18, 59, 0, 0)
    );
    expect(laterToday[0].getDate()).toBe(28);

    const after = nextProjectedDates('segunda', '19:00', 2, new Date(2026, 11, 28, 20, 0, 0, 0));
    expect(after[0].getDate()).toBe(4);
    expect(after[1].getDate()).toBe(11);

    const exact = nextProjectedDates('segunda', '19:00', 1, new Date(2026, 11, 28, 19, 0, 0, 0));
    expect(exact[0].getDate()).toBe(4);
  });

  it('retorna [] para weekday ou startTime inválidos', () => {
    const now = new Date(2026, 11, 28, 10, 0, 0, 0);
    expect(nextProjectedDates('', '19:00', 2, now)).toEqual([]);
    expect(nextProjectedDates('segunda', '99:00', 2, now)).toEqual([]);
    expect(nextProjectedDates('segunda', '19:00', 0, now)).toEqual([]);
  });
});

describe('buildDailyCards', () => {
  it('gera até 2 projeções não persistidas sem jogos no banco', () => {
    const now = new Date(2026, 11, 28, 10, 0, 0, 0);
    const cards = buildDailyCards([], 'terça', '19:00', now);
    expect(cards).toHaveLength(2);
    expect(cards[0].isPersisted).toBe(false);
    expect(cards[0].gameId).toBeNull();
    const expected = nextProjectedDates('terça', '19:00', 2, now)[0];
    expect(cards[0].startsAt).toBe(expected.toISOString());
  });

  it('mescla persistidos com projeções sem duplicar o mesmo minuto e ordena por startsAt', () => {
    const now = new Date(2026, 11, 28, 10, 0, 0, 0); // segunda 10h; próximas terças 29/12 e 05/01
    const nextTuesday = nextProjectedDates('terça', '19:00', 2, now)[0];
    const persistedSameSlot = makeGame('g-persisted', nextTuesday.toISOString());
    const manualEarlier = makeGame(
      'g-manual',
      new Date(now.getTime() + 60 * 60 * 1000).toISOString()
    );

    const cards = buildDailyCards([persistedSameSlot, manualEarlier], 'terça', '19:00', now);
    expect(cards).toHaveLength(2);
    expect(cards.map((c) => c.gameId)).toEqual(['g-manual', 'g-persisted']);
    expect(cards.every((c) => c.isPersisted)).toBe(true);
    expect(cards[1].confirmedCount).toBe(1);
  });

  it('mistura 1º card projetado com persistido posterior quando projeção é mais cedo', () => {
    const now = new Date(2026, 11, 28, 10, 0, 0, 0); // segunda 10h; terça 19h é amanhã
    const nextWeekPersisted = makeGame(
      'g-later',
      new Date(2027, 0, 5, 19, 0, 0, 0).toISOString() // terça da semana seguinte
    );
    const cards = buildDailyCards([nextWeekPersisted], 'terça', '19:00', now);
    expect(cards).toHaveLength(2);
    expect(cards[0].isPersisted).toBe(false);
    expect(cards[1].gameId).toBe('g-later');
  });
});
