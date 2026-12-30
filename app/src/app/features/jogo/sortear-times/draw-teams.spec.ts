import { describe, expect, it } from 'vitest';
import {
  DrawResult,
  NEXT_GROUP_REMINDER,
  TeamSize,
  buildTeamsWhatsappMessage,
  buildTeamsWhatsappUrl,
  drawTeams,
  formatGameDateTimeBr,
  shuffleNames
} from './draw-teams';

function createSeededRng(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function names(count: number): string[] {
  return Array.from({ length: count }, (_, i) => `Pessoa ${i + 1}`);
}

describe('shuffleNames', () => {
  it('não muta o array de entrada e preserva todos os nomes', () => {
    const input = Object.freeze(['Ana', 'Bia', 'Carla', 'Duda', 'Eva']);
    const snapshot = [...input];
    const result = shuffleNames(input, createSeededRng(42));
    expect(input).toEqual(snapshot);
    expect(result).toHaveLength(input.length);
    expect([...result].sort()).toEqual([...input].sort());
  });

  it('protege índices quando rng retorna valores limites como 0.99, 1 ou negativo', () => {
    expect(shuffleNames(['A', 'B', 'C', 'D'], () => 0.99)).toHaveLength(4);
    expect(shuffleNames(['A', 'B', 'C', 'D'], () => 1)).toHaveLength(4);
    expect(shuffleNames(['A', 'B', 'C', 'D'], () => -0.5).sort()).toEqual(['A', 'B', 'C', 'D']);
  });

  it('mesma seed produz mesma ordem e outra seed pode mudar a ordem', () => {
    const base = names(20);
    const first = shuffleNames(base, createSeededRng(123));
    const second = shuffleNames(base, createSeededRng(123));
    const other = shuffleNames(base, createSeededRng(456));
    expect(first).toEqual(second);
    expect(other).not.toEqual(first);
  });
});

describe('drawTeams', () => {
  it('n=11, k=5 gera 2 times de 5 e Próximo com 1', () => {
    const result = drawTeams(names(11), 5, createSeededRng(1));
    expect(result.size).toBe(5);
    expect(result.participantCount).toBe(11);
    expect(result.teams).toHaveLength(2);
    result.teams.forEach((team) => expect(team).toHaveLength(5));
    expect(result.nextGroup).toHaveLength(1);
    expect([...result.teams.flat(), ...result.nextGroup].sort()).toEqual(names(11).sort());
  });

  it('n=14, k=6 gera 2 times de 6 e Próximo com 2', () => {
    const result = drawTeams(names(14), 6, createSeededRng(2));
    expect(result.teams).toHaveLength(2);
    result.teams.forEach((team) => expect(team).toHaveLength(6));
    expect(result.nextGroup).toHaveLength(2);
    expect([...result.teams.flat(), ...result.nextGroup].sort()).toEqual(names(14).sort());
  });

  it('n=10, k=5 gera 2 times de 5 e Próximo vazio', () => {
    const result = drawTeams(names(10), 5, createSeededRng(3));
    expect(result.teams).toHaveLength(2);
    result.teams.forEach((team) => expect(team).toHaveLength(5));
    expect(result.nextGroup).toEqual([]);
  });

  it('n=4, k=5 deixa todos em Próximo sem times fechados', () => {
    const input = ['Ana', 'Bia', 'Carla', 'Duda'];
    const result = drawTeams(input, 5, createSeededRng(4));
    expect(result.teams).toEqual([]);
    expect(result.nextGroup).toHaveLength(4);
    expect([...result.nextGroup].sort()).toEqual([...input].sort());
  });

  it('n=0 retorna teams e nextGroup vazios', () => {
    const result = drawTeams([], 7, createSeededRng(5));
    expect(result).toEqual({ size: 7, teams: [], nextGroup: [], participantCount: 0 });
  });

  it('rejeita size inválido em runtime com Error', () => {
    for (const invalid of [0, 3, 8, 10]) {
      expect(() => drawTeams(names(10), invalid as TeamSize)).toThrow(Error);
    }
  });
});

describe('formatGameDateTimeBr e mensagens de WhatsApp', () => {
  const startsAt = new Date(2027, 0, 12, 20, 0).toISOString();

  it('formata dd/MM HH:mm sem vírgula', () => {
    const formatted = formatGameDateTimeBr(startsAt);
    expect(formatted).toBe('12/01 20:00');
    expect(formatted).not.toContain(',');
  });

  it('monta texto exato com grupo Próximo', () => {
    const result: DrawResult = {
      size: 4,
      teams: [
        ['Ana', 'Bia', 'Carla', 'Duda'],
        ['Eva', 'Fátima', 'Gabi', 'Helô']
      ],
      nextGroup: ['Isa'],
      participantCount: 9
    };
    const expected = [
      'Times do jogo de 12/01 20:00 (4 por time):',
      '',
      '*Time 1*',
      '• Ana',
      '• Bia',
      '• Carla',
      '• Duda',
      '',
      '*Time 2*',
      '• Eva',
      '• Fátima',
      '• Gabi',
      '• Helô',
      '',
      `*Próximo* — ${NEXT_GROUP_REMINDER}`,
      '• Isa'
    ].join('\n');
    expect(buildTeamsWhatsappMessage(result, startsAt)).toBe(expected);
  });

  it('monta texto exato sem bloco Próximo quando sobra é zero', () => {
    const result: DrawResult = {
      size: 5,
      teams: [
        ['Ana', 'Bia', 'Carla', 'Duda', 'Eva'],
        ['Fátima', 'Gabi', 'Helô', 'Isa', 'Júlia']
      ],
      nextGroup: [],
      participantCount: 10
    };
    const expected = [
      'Times do jogo de 12/01 20:00 (5 por time):',
      '',
      '*Time 1*',
      '• Ana',
      '• Bia',
      '• Carla',
      '• Duda',
      '• Eva',
      '',
      '*Time 2*',
      '• Fátima',
      '• Gabi',
      '• Helô',
      '• Isa',
      '• Júlia'
    ].join('\n');
    const message = buildTeamsWhatsappMessage(result, startsAt);
    expect(message).toBe(expected);
    expect(message).not.toContain('Próximo');
  });

  it('buildTeamsWhatsappUrl usa wa.me sem telefone e encodeURIComponent', () => {
    const message = 'Times\n• Ana & Bia';
    const url = buildTeamsWhatsappUrl(message);
    expect(url).toBe('https://wa.me/?text=' + encodeURIComponent(message));
    expect(url.startsWith('https://wa.me/?text=')).toBe(true);
    expect(decodeURIComponent(url.split('?text=')[1])).toBe(message);
  });
});
