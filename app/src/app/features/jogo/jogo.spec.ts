import { computed, provideZonelessChangeDetection, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { PaymentFrequency, Role, Team } from '../../core/team/team.model';
import { Game } from './jogo.model';
import { Jogo, formatBRL } from './jogo';

function futureIso(days: number): string {
  return new Date(Date.now() + days * 24 * 60 * 60 * 1000).toISOString();
}

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-1', name: 'Racha Âncora', kind: 'racha_ancora', weekday: 'sábado', startTime: '20:00',
    venueName: 'Arena Central', rentAmountCents: 20000, welcomeText: 'Bem-vinda ao racha!',
    inviteCode: 'ANCHOR9', role: 'presidente', createdBy: 'user-1', createdAt: '2026-12-28T12:00:00Z',
    ...overrides
  };
}

function makeGame(overrides: Partial<Game> = {}): Game {
  const base: Game = {
    id: 'game-1', teamId: 'team-1', startsAt: futureIso(7), closesAt: futureIso(5),
    venueName: 'Arena Central', rentAmountCents: 20000, listClosed: false, confirmedCount: 5,
    firstTimeCount: 1, createdBy: 'user-1', createdAt: '2026-12-28T12:00:00Z',
    confirmed: [
      { rsvpId: 'r1', userId: 'u1', name: 'Ana', isFirstTime: true },
      { rsvpId: 'r2', userId: 'u2', name: 'Carla', isFirstTime: false }
    ]
  };
  return { ...base, ...overrides };
}

describe('Jogo — guia Jogos integrada', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Jogo>;
  let teamState: ReturnType<typeof signal<Team | null>>;
  let roleState: ReturnType<typeof signal<Role>>;

  beforeEach(() => {
    teamState = signal<Team | null>(makeTeam({ paymentFrequency: 'diaria' }));
    roleState = signal<Role>('presidente');
    TestBed.configureTestingModule({
      imports: [Jogo],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: AuthService,
          useValue: { getAccessToken: () => 'jwt-token', user: signal(null).asReadonly() }
        },
        {
          provide: TeamContext,
          useValue: {
            activeTeamId: computed(() => teamState()?.id ?? null),
            activeTeam: teamState.asReadonly(),
            activeRole: computed(() => roleState()),
            teams: computed(() => (teamState() ? [teamState()!] : []))
          }
        }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
    vi.restoreAllMocks();
  });

  function el(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function text(): string {
    return el().textContent ?? '';
  }

  function buttonWithText(label: string): HTMLButtonElement {
    const found = Array.from(el().querySelectorAll('button'))
      .find((b) => b.textContent?.includes(label));
    if (!found) throw new Error(`Botão não encontrado: ${label}`);
    return found;
  }

  async function flushSchedule(games: Game[], frequency: PaymentFrequency): Promise<void> {
    if (frequency === 'mensal') {
      httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/games/ensure-next'))
        .flush({ games });
    } else {
      const req = httpMock.expectOne(
        (r) => r.method === 'GET' && r.url === '/api/teams/team-1/games'
      );
      expect(req.request.params.get('upcoming')).toBe('true');
      req.flush({ games });
    }
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function mount(
    frequency: PaymentFrequency,
    games: Game[],
    overrides: Partial<Team> = {}
  ): Promise<void> {
    teamState.set(makeTeam({ paymentFrequency: frequency, ...overrides }));
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    await flushSchedule(games, frequency);
    // Recarrega avulsos caso tenha surgido jogo persistido no mensal.
    if (el().querySelector('app-jogo-avulsos')) {
      httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/avulsos'))
        .forEach((r) => r.flush({ avulsos: [] }));
      await fixture.whenStable();
      fixture.detectChanges();
    }
  }

  it('formata BRL normalizando espaço não separável', () => {
    expect(formatBRL(20000)).toBe('R$ 200,00');
    expect(formatBRL(20050)).toBe('R$ 200,50');
  });

  it('mensal com próximo jogo persistido mostra ProximosJogos, SortearTimes e JogoAvulsos sem blocos antigos', async () => {
    await mount('mensal', [makeGame()]);

    expect(el().querySelector('app-proximos-jogos')).not.toBeNull();
    expect(el().querySelector('app-sortear-times')).not.toBeNull();
    expect(el().querySelector('app-jogo-avulsos')).not.toBeNull();
    expect(text()).toContain('Próximos jogos');
    expect(text()).not.toContain('Sua presença');
    expect(text()).not.toContain('Vou jogar');
    expect(el().querySelector('#presence-title')).toBeNull();
    expect(el().querySelector('#own-first-time')).toBeNull();
    expect(el().querySelector('.guest-form')).toBeNull();
    expect(text()).not.toContain('Levar convidada');
    expect(text()).not.toContain('Criar jogo da semana');
    expect(text()).not.toContain('Nova data');
    expect(text()).not.toContain('Primeira vez jogando com a gente');
  });

  it('mensal sem próximo jogo persistido não monta SortearTimes nem JogoAvulsos', async () => {
    await mount('mensal', []);
    expect(el().querySelector('app-proximos-jogos')).not.toBeNull();
    expect(el().querySelector('app-sortear-times')).toBeNull();
    expect(el().querySelector('app-jogo-avulsos')).toBeNull();
  });

  it('diário com próximo jogo persistido mostra SortearTimes e convidada inline, sem avulsos nem criação aberta', async () => {
    await mount('diaria', [makeGame()]);
    expect(el().querySelector('app-proximos-jogos')).not.toBeNull();
    expect(el().querySelector('app-sortear-times')).not.toBeNull();
    expect(el().querySelector('app-jogo-avulsos')).toBeNull();
    expect(el().querySelector('.guest-form')).not.toBeNull();
    expect(text()).toContain('Levar convidada (sem conta)');
    expect(text()).toContain('Nova data');
    expect(text()).not.toContain('Criar jogo da semana');
    expect(text()).not.toContain('Sua presença');
    expect(text()).not.toContain('Primeira vez jogando com a gente');
  });

  it('diário sem próximo persistido mostra form Criar jogo da semana sem textos antigos nem convidada', async () => {
    await mount('diaria', []);
    expect(el().querySelector('app-proximos-jogos')).not.toBeNull();
    expect(el().querySelector('app-sortear-times')).toBeNull();
    expect(el().querySelector('.guest-form')).toBeNull();
    expect(text()).not.toContain('Levar convidada');
    expect(text()).toContain('Criar jogo da semana');
    expect(text()).not.toContain('Nenhum jogo agendado');
    expect(text()).not.toContain('Crie o jogo da semana para começar');
  });

  it('convidada no diário posta RSVP no id do próximo jogo persistido e recarrega cards', async () => {
    await mount('diaria', [makeGame()]);

    const input = el().querySelector<HTMLInputElement>('#guest-name')!;
    input.value = 'Bianca';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    el().querySelector<HTMLInputElement>('#guest-first-time')?.click();
    await fixture.whenStable();

    buttonWithText('Adicionar convidada').click();
    await fixture.whenStable();
    const post = httpMock.expectOne(
      (r) => r.method === 'POST' && r.url === '/api/teams/team-1/games/game-1/rsvp'
    );
    expect(post.request.body).toEqual({
      status: 'confirmed', guestName: 'Bianca', isFirstTime: true
    });
    expect(post.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    post.flush(makeGame({ confirmedCount: 6 }));

    await fixture.whenStable();
    const reload = httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-1/games'
    );
    reload.flush({ games: [makeGame({ confirmedCount: 6 })] });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(input.value).toBe('');
    expect(text()).toContain('6 confirmadas');
  });

  it('erro 500 ao adicionar convidada exibe role=alert', async () => {
    await mount('diaria', [makeGame()]);
    const input = el().querySelector<HTMLInputElement>('#guest-name')!;
    input.value = 'Bianca';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();

    buttonWithText('Adicionar convidada').click();
    await fixture.whenStable();
    httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/rsvp'))
      .flush('erro', { status: 500, statusText: 'Error' });
    await fixture.whenStable();
    httpMock.expectOne((r) => r.method === 'GET' && r.url.endsWith('/games'))
      .flush({ games: [makeGame()] });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el().querySelector('.guest-panel p[role="alert"]')).not.toBeNull();
  });

  it.each(['mensal', 'diaria'] as const)(
    'erro LIST_CLOSED tem mensagem coerente com frequência %s',
    async (frequency) => {
      await mount(frequency, [makeGame()]);
      const component = fixture.componentInstance as unknown as {
        runGuestRsvp: (body: { status: 'confirmed'; guestName: string }) => Promise<boolean>;
      };
      const pending = component.runGuestRsvp({ status: 'confirmed', guestName: 'Bianca' });
      await fixture.whenStable();
      httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/rsvp'))
        .flush({ error: { code: 'LIST_CLOSED' } }, { status: 409, statusText: 'Conflict' });
      await fixture.whenStable();
      if (frequency === 'mensal') {
        httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/games/ensure-next'))
          .flush({ games: [makeGame()] });
      } else {
        httpMock.expectOne((r) => r.method === 'GET' && r.url.endsWith('/games'))
          .flush({ games: [makeGame()] });
      }
      await pending;
      await fixture.whenStable();
      fixture.detectChanges();

      const rsvpError = (fixture.componentInstance as unknown as { rsvpError: () => string }).rsvpError();
      if (frequency === 'mensal') {
        expect(rsvpError).toContain('início');
        expect(rsvpError).not.toContain('48 horas');
      } else {
        expect(rsvpError).toContain('48 horas');
      }
    }
  );

  it('mensal com múltiplos weekdays exibe dias fixos e nota de mensalidade sem HTTP extra nem rateio', async () => {
    await mount('mensal', [makeGame()], {
      weekday: 'terça-feira',
      weekdays: ['terça-feira', 'quinta-feira']
    });

    const block = el().querySelector<HTMLElement>('[data-testid="fixed-weekdays"]');
    expect(block).not.toBeNull();
    expect(block?.textContent).toContain('Dias fixos');
    expect(block?.textContent).toContain('Terça-feira');
    expect(block?.textContent).toContain('Quinta-feira');
    expect(block?.textContent).toContain('A mensalidade mensal cobre todos os dias selecionados, sem custo adicional.');
    expect(text()).not.toContain('Gerar rateio');
    expect(text()).not.toContain('Rateio de aluguel');
    expect(el().querySelector('#game-rent')).toBeNull();
    expect(httpMock.match(() => true)).toHaveLength(0);
  });

  it('mensal com weekday único em weekdays exibe o dia sem nota de múltiplos dias', async () => {
    await mount('mensal', [], { weekday: 'quinta-feira', weekdays: ['quinta-feira'] });

    const block = el().querySelector<HTMLElement>('[data-testid="fixed-weekdays"]');
    expect(block).not.toBeNull();
    expect(block?.textContent).toContain('Dias fixos');
    expect(block?.textContent).toContain('Quinta-feira');
    expect(block?.textContent).not.toContain('sem custo adicional');
  });

  it('mensal sem weekdays usa fallback do weekday legado formatado sem nota de múltiplos dias', async () => {
    await mount('mensal', [], { weekday: 'sábado', weekdays: [] });

    const block = el().querySelector<HTMLElement>('[data-testid="fixed-weekdays"]');
    expect(block).not.toBeNull();
    expect(block?.textContent).toContain('Sábado');
    expect(block?.textContent).not.toContain('sem custo adicional');
  });

  it('mensal renderiza jogos de terça e quinta vindos do backend sem filtrar pelo weekday legado', async () => {
    const nextWeekdayAt20 = (day: number): string => {
      const d = new Date();
      d.setHours(20, 0, 0, 0);
      for (let offset = 1; offset <= 7; offset++) {
        const candidate = new Date(d.getTime() + offset * 24 * 60 * 60 * 1000);
        if (candidate.getDay() === day) return candidate.toISOString();
      }
      return d.toISOString();
    };
    const terca = makeGame({
      id: 'game-terca', venueName: 'Quadra Terça',
      startsAt: nextWeekdayAt20(2), closesAt: futureIso(5)
    });
    const quinta = makeGame({
      id: 'game-quinta', venueName: 'Quadra Quinta',
      startsAt: nextWeekdayAt20(4), closesAt: futureIso(6)
    });

    await mount('mensal', [terca, quinta], {
      weekday: 'terça-feira',
      weekdays: ['terça-feira', 'quinta-feira']
    });

    expect(text()).toContain('Quadra Terça');
    expect(text()).toContain('Quadra Quinta');
    expect(text()).not.toContain('Gerar rateio');
    expect(httpMock.match(() => true)).toHaveLength(0);
  });

  it('diária não exibe bloco de dias fixos e mantém layout e ações diárias', async () => {
    await mount('diaria', [makeGame()], { weekday: 'sábado', weekdays: ['sábado'] });

    expect(el().querySelector('[data-testid="fixed-weekdays"]')).toBeNull();
    expect(text()).not.toContain('Dias fixos');
    expect(text()).toContain('Nova data');
    expect(el().querySelector('.guest-form')).not.toBeNull();
  });

  it('mensal renderiza Sortear e Adicionar avulso dentro do card do próximo jogo sem duplicatas', async () => {
    await mount('mensal', [makeGame()]);

    const card = el().querySelector<HTMLElement>('article.game-card');
    expect(card).not.toBeNull();
    const trigger = card?.querySelector<HTMLButtonElement>('.game-card-inline-actions .draw-trigger');
    expect(trigger?.textContent?.replace(/\s+/g, ' ').trim()).toBe('Sortear');

    const addBtn = card?.querySelector<HTMLButtonElement>('[data-testid="card-add-avulso"]');
    expect(addBtn?.textContent?.trim()).toBe('Adicionar avulso');
    expect(addBtn?.querySelector('svg')).not.toBeNull();

    const sortearHosts = Array.from(el().querySelectorAll('app-sortear-times'));
    expect(sortearHosts).toHaveLength(1);
    expect(card?.contains(sortearHosts[0])).toBe(true);
    expect(el().querySelector('app-jogo-avulsos .add-avulso-btn')).toBeNull();
    expect(el().querySelector('app-jogo-avulsos .avulsos-panel')).not.toBeNull();
    expect(el().querySelector('.game-card-inline-actions')?.contains(addBtn ?? null)).toBe(true);
  });

  it('mensal abre modal existente de avulso pelo botão do card e posta para next.id', async () => {
    await mount('mensal', [makeGame()]);
    const card = el().querySelector('article.game-card')!;
    card.querySelector<HTMLButtonElement>('[data-testid="card-add-avulso"]')!.click();
    await fixture.whenStable();
    fixture.detectChanges();

    const dialog = el().querySelector<HTMLElement>('app-jogo-avulsos [role="dialog"]');
    expect(dialog?.getAttribute('aria-labelledby')).toBe('avulso-modal-title');
    expect(dialog?.querySelector('#avulso-name')).not.toBeNull();
    expect(dialog?.querySelector('#avulso-first-time')).not.toBeNull();

    const nameInput = dialog!.querySelector<HTMLInputElement>('#avulso-name')!;
    nameInput.value = 'Marina';
    nameInput.dispatchEvent(new Event('input', { bubbles: true }));
    dialog!.querySelector<HTMLInputElement>('#avulso-first-time')!.click();
    await fixture.whenStable();

    const submitBtn = Array.from(dialog!.querySelectorAll('button'))
      .find((b) => b.textContent?.trim() === 'Adicionar')!;
    submitBtn.click();
    await fixture.whenStable();

    const post = httpMock.expectOne(
      (r) => r.method === 'POST' && r.url === '/api/teams/team-1/games/game-1/avulsos'
    );
    expect(post.request.body).toEqual({ name: 'Marina', isFirstTime: true });
    post.flush(
      { id: 'av-1', gameId: 'game-1', name: 'Marina', isFirstTime: true, amountCents: 3550, status: 'PENDING' },
      { status: 201, statusText: 'Created' }
    );
    await fixture.whenStable();
    httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-1/games/game-1/avulsos'
    ).flush({
      avulsos: [
        { id: 'av-1', gameId: 'game-1', name: 'Marina', isFirstTime: true, amountCents: 3550, status: 'PENDING' }
      ]
    });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el().querySelector('app-jogo-avulsos [role="dialog"]')).toBeNull();
    expect(el().querySelector('app-jogo-avulsos .avulsos-list')?.textContent).toContain('Marina');
  });

  it('mensal abre modal de sorteio pelo botão Sortear do card e carrega participantes', async () => {
    await mount('mensal', [makeGame()]);
    const card = el().querySelector('article.game-card')!;
    card.querySelector<HTMLButtonElement>('.draw-trigger')!.click();
    await fixture.whenStable();
    fixture.detectChanges();

    const dialog = card.querySelector('[role="dialog"]');
    expect(dialog?.querySelector('#sortear-times-title')?.textContent).toBe('Sortear times');
    httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-1/games/game-1'
    ).flush({ startsAt: makeGame().startsAt, confirmed: [{ name: 'Ana' }] });
    httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-1/games/game-1/avulsos'
    ).flush({ avulsos: [{ name: 'Bia' }] });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(dialog?.textContent).toContain('Participantes: 2');
    Array.from(dialog!.querySelectorAll('button'))
      .find((b) => b.textContent?.trim() === 'Fechar')!.click();
    fixture.detectChanges();
    expect(el().querySelector('[role="dialog"]')).toBeNull();
  });

  it('Racha diária mantém o comportamento atual: Sortear times externo, Convidadas e presença diária', async () => {
    await mount('diaria', [makeGame()]);

    const article = Array.from(el().querySelectorAll<HTMLElement>('article.game-card'))
      .find((cardEl) => cardEl.querySelector('.attend-button'));
    const drawHost = el().querySelector<HTMLElement>('app-sortear-times');
    const guestPanel = el().querySelector<HTMLElement>('.guest-panel');
    expect(article).not.toBeNull();
    expect(drawHost).not.toBeNull();
    expect(guestPanel).not.toBeNull();
    expect(article!.contains(drawHost)).toBe(false);
    expect(drawHost!.querySelector('.draw-trigger')?.textContent?.replace(/\s+/g, ' ').trim())
      .toBe('Sortear times');
    expect(el().querySelector('[gameCardActions]')).toBeNull();
    expect(el().querySelector('app-jogo-avulsos')).toBeNull();
    expect(guestPanel?.textContent).toContain('Convidadas');
    expect(guestPanel?.querySelector('#guest-name')).not.toBeNull();
    expect(article?.textContent).toContain('Vou comparecer');
    expect(article?.textContent).toContain('Não vou');
    expect(article?.textContent).not.toContain('Não vou comparecer');
    expect(
      drawHost!.compareDocumentPosition(guestPanel!) & Node.DOCUMENT_POSITION_FOLLOWING
    ).not.toBe(0);
  });

  it('sem activeTeamId orienta escolher racha e não renderiza ProximosJogos nem HTTP próprio', async () => {
    teamState.set(null);
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text()).toContain('Selecione ou crie um racha');
    expect(el().querySelector('app-proximos-jogos')).toBeNull();
    httpMock.expectNone(() => true);
  });
});
