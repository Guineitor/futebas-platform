export type TeamSize = 4 | 5 | 6 | 7;

export interface DrawResult {
  size: TeamSize;
  teams: string[][];
  nextGroup: string[];
  participantCount: number;
}

export const NEXT_GROUP_REMINDER = 'quem chegar primeiro joga (se atrasar, perde a vez)';
export const NEXT_GROUP_LABEL = 'Próximo';

export function isTeamSize(value: number): value is TeamSize {
  return value === 4 || value === 5 || value === 6 || value === 7;
}

export function shuffleNames(names: readonly string[], rng: () => number = Math.random): string[] {
  const arr = [...names];
  for (let i = arr.length - 1; i > 0; i--) {
    const j = Math.min(i, Math.max(0, Math.floor(rng() * (i + 1))));
    const temp = arr[i];
    arr[i] = arr[j];
    arr[j] = temp;
  }
  return arr;
}

export function drawTeams(
  participantNames: readonly string[],
  size: TeamSize,
  rng?: () => number
): DrawResult {
  if (!isTeamSize(size)) {
    throw new Error(`Tamanho de time inválido: ${size}`);
  }
  const shuffled = shuffleNames(participantNames, rng);
  const k: number = size;
  const n = shuffled.length;
  const fullCount = Math.floor(n / k);
  const teams: string[][] = [];
  for (let j = 0; j < fullCount; j++) {
    teams.push(shuffled.slice(j * k, (j + 1) * k));
  }
  return {
    size,
    teams,
    nextGroup: shuffled.slice(fullCount * k),
    participantCount: n
  };
}

export function formatGameDateTimeBr(iso: string): string {
  const parts = new Intl.DateTimeFormat('pt-BR', {
    day: '2-digit',
    month: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23'
  }).formatToParts(new Date(iso));
  const valueOf = (type: string): string => parts.find((part) => part.type === type)?.value ?? '00';
  return `${valueOf('day')}/${valueOf('month')} ${valueOf('hour')}:${valueOf('minute')}`;
}

export function buildTeamsWhatsappMessage(result: DrawResult, startsAtIso: string): string {
  const lines: string[] = [
    `Times do jogo de ${formatGameDateTimeBr(startsAtIso)} (${result.size} por time):`
  ];
  result.teams.forEach((team, index) => {
    lines.push('', `*Time ${index + 1}*`, ...team.map((name) => `• ${name}`));
  });
  if (result.nextGroup.length > 0) {
    lines.push('', `*Próximo* — ${NEXT_GROUP_REMINDER}`, ...result.nextGroup.map((name) => `• ${name}`));
  }
  return lines.join('\n');
}

export function buildTeamsWhatsappUrl(message: string): string {
  return 'https://wa.me/?text=' + encodeURIComponent(message);
}
