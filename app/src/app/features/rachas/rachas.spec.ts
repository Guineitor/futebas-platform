import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Role, Team } from '../../core/team/team.model';
import { Rachas, parseRentAmountToCents } from './rachas';
import { formatBrlCents, formatDateBr } from './summary/summary-calc';
import {
  ExternalParticipantItem,
  GameChargeItem,
  GameSummaryItem,
  MonthlyFeesSummaryResponse,
  MonthlyFeeSummaryItem,
  PaymentFrequency
} from './summary/summary.model';

interface RawMember {
  userId: string;
  name: string;
  email?: string;
  role: Role;
  joinedAt?: string;
}

interface SummaryMockConfig {
  games?: GameSummaryItem[];
  charges?: GameChargeItem[];
  chargesFail?: boolean;
  members?: RawMember[];
  membersByTeam?: Record<string, RawMember[]>;
  monthly?: MonthlyFeesSummaryResponse;
  externals?: ExternalParticipantItem[];
  venueHighlightDueDate?: string | null;
  failFirstMembers?: boolean;
}

const brl = (cents: number) => formatBrlCents(cents);

function makeTeam(
  overrides: Partial<Team> & { paymentFrequency?: PaymentFrequency; paymentDueDay?: number | null } = {}
): Team & { paymentFrequency?: PaymentFrequency; paymentDueDay?: number | null } {
  return {
    id: 'team-a',
    name: 'Racha Âncora',
    kind: 'racha_ancora',
    weekday: 'sábado',
    startTime: '20:00',
    venueName: 'Arena Central',
    rentAmountCents: 20000,
    welcomeText: '',
    inviteCode: 'ANCHOR9',
    role: 'presidente',
    createdBy: 'user-1',
    createdAt: '2026-12-01T12:00:00Z',
    ...overrides
  };
}

function makeGame(overrides: Partial<GameSummaryItem> = {}): GameSummaryItem {
  return {
    id: 'game-1',
    startsAt: '2027-01-15T20:00:00-03:00',
    venueName: 'Arena Central',
    rentAmountCents: 20000,
    confirmedCount: 9,
    ...overrides
  };
}

function charge(amountCents: number, status: GameChargeItem['status'], id: string, userId?: string): GameChargeItem {
  return { id, amountCents, status, userId: userId ?? `u-${id}` };
}

function rawMembers(count: number, prefix = 'Membro'): RawMember[] {
  return Array.from({ length: count }, (_, i) => ({
    userId: `user-${i + 1}`,
    name: `${prefix} ${i + 1}`,
    email: `pessoa${i + 1}@exemplo.com`,
    role: i === 0 ? 'presidente' : i === 1 ? 'tesoureira' : 'membro'
  }));
}

function el<T extends Element>(fixture: ComponentFixture<unknown>, selector: string): T {
  const found = (fixture.nativeElement as HTMLElement).querySelector<T>(selector);
  if (!found) throw new Error(`Elemento não encontrado: ${selector}`);
  return found;
}

function buttonWithText(fixture: ComponentFixture<unknown>, text: string): HTMLButtonElement {
  const buttons = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('button'));
  const found = buttons.find((btn) => btn.textContent?.trim().includes(text));
  if (!found) throw new Error(`Botão não encontrado: ${text}`);
  return found;
}

function buttonByLabel(fixture: ComponentFixture<unknown>, label: string): HTMLButtonElement {
  return el<HTMLButtonElement>(fixture, `button[aria-label="${label}"]`);
}

async function typeInto(fixture: ComponentFixture<unknown>, selector: string, value: string): Promise<void> {
  const input = el<HTMLInputElement>(fixture, selector);
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await fixture.whenStable();
}

describe('Rachas', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Rachas>;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      imports: [Rachas],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  function flushOpenGets(teams: Team[], config: SummaryMockConfig): void {
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      const url = req.request.url;
      if (req.request.url.endsWith('/api/teams')) {
        req.flush({ teams });
      } else if (url.endsWith('/monthly-fees')) {
        req.flush(config.monthly ?? {});
      } else if (url.endsWith('/venue-accounts')) {
        req.flush({
          accounts: [],
          highlight: config.venueHighlightDueDate
            ? {
                id: 'va-1',
                teamId: 'team-a',
                referenceMonth: '2027-01',
                amountCents: config.monthly?.monthlyTargetCents ?? 140000,
                dueDate: config.venueHighlightDueDate,
                status: 'PENDING',
                paidAt: null,
                isOverdue: false
              }
            : null,
          overdueCount: 0
        });
      } else if (url.endsWith('/externals')) {
        req.flush({ externals: config.externals ?? [] });
      } else if (url.includes('/games/') && url.endsWith('/charges')) {
        if (config.chargesFail) {
          req.flush({ error: { message: 'Falha no rateio' } }, { status: 500, statusText: 'Server Error' });
        } else {
          req.flush({ gameId: 'game-1', rentAmountCents: 20000, charges: config.charges ?? [] });
        }
      } else if (url.endsWith('/games')) {
        req.flush({ games: config.games ?? [] });
      } else if (url.includes('/payment-tasks')) {
        req.flush({ items: [] });
      } else if (url.endsWith('/members')) {
        const teamId = url.split('/').at(-2) ?? '';
        if (config.failFirstMembers) {
          config.failFirstMembers = false;
          req.flush({ error: { code: 'INTERNAL', message: 'Erro interno' } }, { status: 500, statusText: 'Server Error' });
        } else {
          const members = config.membersByTeam?.[teamId] ?? config.members ?? [];
          req.flush({ members });
        }
      } else {
        req.flush({});
      }
    }
  }

  async function settle(teams: Team[], config: SummaryMockConfig = {}): Promise<void> {
    for (let i = 0; i < 6; i++) {
      flushOpenGets(teams, config);
      await new Promise((resolve) => setTimeout(resolve, 0));
      fixture.detectChanges();
    }
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function mount(teams: Team[], config: SummaryMockConfig = {}): Promise<void> {
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await settle(teams, config);
  }

  it('mantém o helper de conversão de aluguel exportado', () => {
    expect(parseRentAmountToCents('200,50')).toBe(20050);
    expect(parseRentAmountToCents('1.200,99')).toBe(120099);
    expect(parseRentAmountToCents('-10')).toBeNull();
  });

  it('limpa os painéis antigos com racha ativo e mostra resumo, data e membros sem e-mail', async () => {
    const game = makeGame();
    await mount([makeTeam()], {
      games: [game],
      members: rawMembers(2),
      charges: [charge(2223, 'PENDING', 'c1', 'user-1'), charge(2222, 'PAID', 'c2', 'user-2')]
    });

    const host = fixture.nativeElement as HTMLElement;
    const text = host.textContent ?? '';
    expect(text).toContain('Resumo da quadra');
    expect(text).toContain('Quanto falta para pagar a quadra');
    expect(text).toContain(formatDateBr(game.startsAt));
    expect(text).not.toContain('Rachas que participo');
    expect(text).not.toContain('Racha ativo');
    expect(text).not.toContain('Criar racha');
    expect(text).not.toContain('Entrar por código');
    expect(text).not.toContain('Copiar código');
    expect(text).not.toContain('pessoa1@exemplo.com');
    expect(text).toContain('Membro 1');
    expect(text).toContain('Pendente');
    expect(text).toContain('Pago');
    expect(host.querySelector('#team-name')).toBeNull();
    expect(host.querySelector('#invite-code')).toBeNull();
    expect(host.querySelector('.teams-list')).toBeNull();
    expect(host.querySelector('.active-panel')).toBeNull();
    expect(host.querySelector('app-create-racha-form')).toBeNull();
  });

  it('sem racha preserva criação e entrada por código, saindo para o resumo ao entrar', async () => {
    await mount([]);
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('Você ainda não participa de um racha');
    expect(el(fixture, '#team-name')).toBeTruthy();
    expect(text).toContain('Entrar por código');
    expect(el(fixture, '#invite-code')).toBeTruthy();

    await typeInto(fixture, '#invite-code', 'NOVO123');
    buttonWithText(fixture, 'Entrar no racha').click();
    await fixture.whenStable();

    const joined = makeTeam({ id: 'team-new', name: 'Racha Novo', inviteCode: 'NOVO123' });
    httpMock.expectOne((r) => r.url === '/api/teams/join' && r.method === 'POST').flush(joined);
    await new Promise((resolve) => setTimeout(resolve, 0));
    await settle([joined], { members: rawMembers(2, 'Integrante') });

    const context = TestBed.inject(TeamContext);
    expect(context.activeTeamId()).toBe('team-new');
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('Integrante 1');
    expect((fixture.nativeElement as HTMLElement).querySelector('#invite-code')).toBeNull();
  });

  it('criação de racha em 0 rachas continua funcionando e abre o resumo', async () => {
    await mount([]);
    await typeInto(fixture, '#team-name', 'Racha Criado');
    const weekdaySlot = el<HTMLSelectElement>(fixture, '#schedule-weekday-0');
    weekdaySlot.value = 'sábado';
    weekdaySlot.dispatchEvent(new Event('change', { bubbles: true }));
    await fixture.whenStable();
    const timeSlot = el<HTMLInputElement>(fixture, '#schedule-time-0');
    timeSlot.value = '19:30';
    timeSlot.dispatchEvent(new Event('change', { bubbles: true }));
    await fixture.whenStable();
    await typeInto(fixture, '#team-venue', 'Quadra Norte');
    await typeInto(fixture, '#team-rent', '200,50');
    await typeInto(fixture, '#team-member-monthly-fee', '160,00');
    el<HTMLButtonElement>(fixture, 'app-create-racha-form button[type="submit"]').click();
    await fixture.whenStable();

    const created = makeTeam({ id: 'team-created', name: 'Racha Criado', rentAmountCents: 20050 });
    httpMock.expectOne((r) => r.url === '/api/teams' && r.method === 'POST').flush(created, { status: 201, statusText: 'Created' });
    await new Promise((resolve) => setTimeout(resolve, 0));
    await settle([created], { members: rawMembers(2) });

    expect(TestBed.inject(TeamContext).activeTeamId()).toBe('team-created');
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('Resumo da quadra');
  });

  it('mostra role="alert" em join 4xx', async () => {
    await mount([]);
    await typeInto(fixture, '#invite-code', 'CODIGO-ERRADO');
    buttonWithText(fixture, 'Entrar no racha').click();
    await fixture.whenStable();
    httpMock.expectOne((r) => r.url === '/api/teams/join' && r.method === 'POST').flush(
      { error: { code: 'INVITE_NOT_FOUND', message: 'Código de convite não encontrado.' } },
      { status: 404, statusText: 'Not Found' }
    );
    await fixture.whenStable();
    fixture.detectChanges();
    const alerts = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('[role="alert"]'));
    expect(alerts.map((node) => node.textContent).join(' ')).toContain('Código de convite não encontrado');
  });

  it('rateio gerado mostra cota base exata e nota de centavos, sem tag de estimativa', async () => {
    const charges = [
      charge(2223, 'PENDING', 'c1'),
      charge(2223, 'PENDING', 'c2'),
      ...Array.from({ length: 7 }, (_, i) => charge(2222, 'PENDING', `c${i + 3}`))
    ];
    await mount([makeTeam()], { games: [makeGame()], members: rawMembers(10), charges });
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain(brl(2222));
    expect(text).toContain('0,01');
    expect(text).not.toContain('Estimativa');
  });

  it('quanto falta soma apenas PAID e usa menor cota válida no card', async () => {
    const charges = [
      charge(5000, 'PAID', 'c1'),
      charge(5000, 'PAID', 'c2'),
      charge(5000, 'PENDING', 'c3'),
      charge(5000, 'PENDING', 'c4')
    ];
    await mount([makeTeam()], { games: [makeGame()], members: rawMembers(4), charges });
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain(brl(5000));
    expect(text).toContain(brl(10000));
    expect(text).not.toContain('Estimativa');
  });

  it('sem rateio mostra Estimativa por confirmados; se charges falhar, mantém lista', async () => {
    await mount([makeTeam()], {
      games: [makeGame({ confirmedCount: 8 })],
      members: rawMembers(4),
      chargesFail: true
    });
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain(brl(2500));
    expect(text).toContain('Estimativa');
    expect(el(fixture, '.members-list').querySelectorAll('li')).toHaveLength(4);
  });

  it('sem jogo futuro exibe estado vazio amigável e a lista de membros', async () => {
    await mount([makeTeam()], { games: [], members: rawMembers(3) });
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('Nenhum jogo futuro agendado para este racha.');
    expect(text).toContain('Jogo');
    expect(el(fixture, '.members-list').querySelectorAll('li')).toHaveLength(3);
  });

  it('pagina 5 itens por vez com Anterior/Próxima e reinicia na página 1 ao trocar racha', async () => {
    const membersA = rawMembers(12, 'Racha A');
    const membersB = rawMembers(7, 'Racha B').map((m) => ({ ...m, name: m.name.replace('Racha B', 'Pessoa B') }));
    const teamB = makeTeam({ id: 'team-b', name: 'Segundo Racha', role: 'membro' });
    await mount([makeTeam(), teamB], { games: [], members: membersA, membersByTeam: { 'team-a': membersA, 'team-b': membersB } });

    const listNames = () => Array.from(el(fixture, '.members-list').querySelectorAll('li strong')).map((n) => n.textContent);
    const host = fixture.nativeElement as HTMLElement;
    expect(listNames()).toEqual(membersA.slice(0, 5).map((m) => m.name));
    expect(host.textContent).toContain('Página 1 de 3');

    buttonByLabel(fixture, 'Próxima página').click();
    fixture.detectChanges();
    expect(listNames()).toEqual(membersA.slice(5, 10).map((m) => m.name));
    expect(host.textContent).toContain('Página 2 de 3');

    buttonByLabel(fixture, 'Próxima página').click();
    fixture.detectChanges();
    expect(listNames()).toEqual(membersA.slice(10).map((m) => m.name));
    expect(listNames()).toHaveLength(2);
    expect(buttonByLabel(fixture, 'Próxima página').disabled).toBe(true);

    buttonByLabel(fixture, 'Página anterior').click();
    fixture.detectChanges();
    expect(listNames()).toHaveLength(5);
    expect(host.textContent).toContain('Página 2 de 3');

    TestBed.inject(TeamContext).selectTeam('team-b');
    await settle([makeTeam(), teamB], { games: [], membersByTeam: { 'team-a': membersA, 'team-b': membersB } });
    expect(host.textContent).toContain('Página 1 de 2');
    expect(listNames()).toEqual(membersB.slice(0, 5).map((m) => m.name));
    expect(host.textContent).not.toContain('Racha A 1');
  });

  it('exibe apenas as três funções traduzidas e reflete papel por racha', async () => {
    const teamB = makeTeam({ id: 'team-b', role: 'membro' });
    await mount([makeTeam(), teamB], { games: [], members: rawMembers(3) });
    let badges = Array.from(el(fixture, '.members-list').querySelectorAll('.role-badge')).map((n) => n.textContent?.trim());
    expect(badges).toEqual(['Presidente', 'Tesoureira', 'Membro']);
    expect(TestBed.inject(TeamContext).activeRole()).toBe('presidente');

    TestBed.inject(TeamContext).selectTeam('team-b');
    await settle([makeTeam(), teamB], { games: [], members: rawMembers(3) });
    expect(TestBed.inject(TeamContext).activeRole()).toBe('membro');
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('Resumo da quadra');
    badges = Array.from(el(fixture, '.members-list').querySelectorAll('.role-badge')).map((n) => n.textContent?.trim());
    expect(badges).toEqual(['Presidente', 'Tesoureira', 'Membro']);
  });

  it('modo mensal usa tabela clean com monthly-fees/members/externals, card da quadra e sem paginação antiga', async () => {
    const fees: MonthlyFeeSummaryItem[] = Array.from({ length: 7 }, (_, i) => ({
      userId: `fee-user-${i}`,
      name: `Mensalista ${i + 1}`,
      role: i === 0 ? 'presidente' : i === 1 ? 'tesoureira' : 'membro',
      amountCents: 20000,
      status: i === 0 ? 'PAID' : 'PENDING',
      paidAt: i === 0 ? '2027-01-05T10:00:00Z' : null
    }));
    const monthly: MonthlyFeesSummaryResponse = {
      month: '2027-01',
      paymentFrequency: 'mensal',
      dueDay: 10,
      dueDate: '2027-01-10',
      monthlyTargetCents: 140000,
      baseAmountCents: 20000,
      paidCents: 20000,
      remainingCents: 120000,
      fees
    };
    await mount([makeTeam({ paymentFrequency: 'mensal', paymentDueDay: 10 })], {
      monthly,
      venueHighlightDueDate: '2027-01-10'
    });

    const host = fixture.nativeElement as HTMLElement;
    const text = host.textContent ?? '';
    expect(text).toContain('Janeiro de 2027');
    expect(text).toContain('10/01/2027');
    expect(text).toContain(brl(20000));
    expect(text).toContain(brl(120000));
    expect(text).toContain('Pago');
    expect(text).toContain('Pendente');
    expect(text).toContain('Presidente');
    expect(text).toContain('Tesoureira');
    expect(host.querySelector('app-venue-summary')).toBeTruthy();
    expect(host.querySelector('.per-member-card')).toBeNull();
    expect(text).not.toContain('Valor por membro');
    expect(host.querySelector('app-members-table')).not.toBeNull();
    expect(host.querySelectorAll('app-members-table tr.member-row')).toHaveLength(7);
    expect(host.querySelector('.members-list')).toBeNull();
    expect(host.querySelector('.pagination-bar')).toBeNull();
    expect(host.querySelector('.remaining-card')?.textContent).toContain('Valor de mensalidades restante para receber');
    expect(text).not.toContain('Pagar com tarefa');
    httpMock.expectNone((r) => r.url.includes('/games'));
    // FUT-65: payment-tasks pode ser lido só para hint de texto, nunca como overlay de status/badge.
    expect(text).not.toContain('Pago via tarefa');
    expect(host.querySelector('button[aria-label="Estornar mensalidade de Mensalista 1"]')).not.toBeNull();
  });

  it('erro principal exibe role="alert" e Tentar novamente recarrega com sucesso', async () => {
    const config: SummaryMockConfig = { games: [], members: rawMembers(2), failFirstMembers: true };
    await mount([makeTeam()], config);
    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('[role="alert"]')).toBeTruthy();
    expect(host.textContent).not.toContain('Membro 1');

    buttonWithText(fixture, 'Tentar novamente').click();
    await settle([makeTeam()], config);
    expect(host.querySelector('[role="alert"]')).toBeNull();
    expect(host.textContent).toContain('Membro 1');
  });
});
