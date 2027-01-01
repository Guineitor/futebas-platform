import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AuthService } from '../../../core/auth/auth.service';
import { TeamContext } from '../../../core/team/team-context';
import { Role, Team } from '../../../core/team/team.model';
import { nextProjectedDates } from './jogos-schedule';
import { ProximosJogos } from './proximos-jogos';
import { GameView, NextGameInfo } from './proximos-jogos.model';

const WEEKDAY_LABELS = [
  'domingo',
  'segunda-feira',
  'terça-feira',
  'quarta-feira',
  'quinta-feira',
  'sexta-feira',
  'sábado'
];

function makeTeam(overrides: Partial<Team> = {}): Team {
  const future = new Date(Date.now() + 2 * 24 * 3600 * 1000);
  return {
    id: 't1',
    name: 'Racha Feminino',
    kind: 'racha_ancora',
    weekday: WEEKDAY_LABELS[future.getDay()],
    startTime: '19:00',
    venueName: 'Quadra Central',
    rentAmountCents: 20000,
    welcomeText: '',
    inviteCode: 'abc',
    role: 'presidente',
    createdBy: 'u1',
    createdAt: '2026-12-01T12:00:00.000Z',
    paymentFrequency: 'mensal',
    ...overrides
  };
}

function makeGame(id: string, daysAhead: number, overrides: Partial<GameView> = {}): GameView {
  const start = new Date(Date.now() + daysAhead * 24 * 3600 * 1000);
  start.setSeconds(0, 0);
  const close = new Date(start.getTime() - 48 * 3600 * 1000);
  return {
    id,
    teamId: 't1',
    startsAt: start.toISOString(),
    closesAt: close.toISOString(),
    venueName: 'Quadra Central',
    rentAmountCents: 20000,
    listClosed: false,
    confirmedCount: 2,
    firstTimeCount: 0,
    confirmed: [{ rsvpId: 'r1', name: 'Bia', isFirstTime: false, userId: 'other-user' }],
    createdBy: 'u1',
    createdAt: '2026-12-01T12:00:00.000Z',
    ...overrides
  };
}

interface SetupOptions {
  team?: Team | null;
  activeTeamId?: string | null;
  role?: Role | null;
  userId?: string | null;
}

describe('ProximosJogos', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<ProximosJogos>;
  let activeTeamState: ReturnType<typeof signal<Team | null>>;
  let activeRoleState: ReturnType<typeof signal<Role | null>>;
  let activeTeamIdState: ReturnType<typeof signal<string | null>>;
  let emitted: Array<NextGameInfo | null>;

  function setup(opts: SetupOptions = {}): void {
    const initialTeam = opts.team === undefined ? makeTeam() : opts.team;
    activeTeamState = signal<Team | null>(initialTeam);
    activeRoleState = signal<Role | null>(opts.role ?? initialTeam?.role ?? 'presidente');
    activeTeamIdState = signal<string | null>(
      opts.activeTeamId !== undefined ? opts.activeTeamId : (initialTeam?.id ?? null)
    );
    const userId = opts.userId === undefined ? 'user-1' : opts.userId;

    TestBed.configureTestingModule({
      imports: [ProximosJogos],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: TeamContext,
          useValue: {
            activeTeamId: activeTeamIdState.asReadonly(),
            activeTeam: activeTeamState.asReadonly(),
            activeRole: activeRoleState.asReadonly()
          }
        },
        {
          provide: AuthService,
          useValue: {
            getAccessToken: () => 'token-abc',
            user: signal(userId ? { id: userId } : null).asReadonly()
          }
        }
      ]
    });

    httpMock = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(ProximosJogos);
    emitted = [];
    fixture.componentInstance.nextGameChange.subscribe((value) => emitted.push(value));
  }

  async function flushInitialMonthly(games: GameView[], teamId = 't1'): Promise<void> {
    fixture.detectChanges();
    await settle();
    const req = httpMock.expectOne(`/api/teams/${teamId}/games/ensure-next`);
    expect(req.request.method).toBe('POST');
    expect(req.request.headers.get('Authorization')).toBe('Bearer token-abc');
    req.flush({ games });
    await settle();
  }

  function findButton(text: string, root: ParentNode = fixture.nativeElement): HTMLButtonElement | null {
    const buttons = Array.from(root.querySelectorAll('button'));
    return (
      buttons.find((btn) => (btn.textContent ?? '').replace(/\s+/g, ' ').trim().includes(text)) ?? null
    );
  }

  function findButtonExact(text: string, root: ParentNode = fixture.nativeElement): HTMLButtonElement | null {
    const buttons = Array.from(root.querySelectorAll('button'));
    return (
      buttons.find((btn) => (btn.textContent ?? '').replace(/\s+/g, ' ').trim() === text) ?? null
    );
  }

  async function flushInitialDaily(games: GameView[], teamId = 't1'): Promise<void> {
    fixture.detectChanges();
    await settle();
    const req = httpMock.expectOne(
      (r) => r.url === `/api/teams/${teamId}/games` && r.params.get('upcoming') === 'true'
    );
    expect(req.request.method).toBe('GET');
    req.flush({ games });
    await settle();
  }

  function cardsEls(): HTMLElement[] {
    return Array.from(fixture.nativeElement.querySelectorAll('article.game-card'));
  }

  async function settle(): Promise<void> {
    await new Promise((resolve) => setTimeout(resolve, 0));
    await fixture.whenStable();
    fixture.detectChanges();
  }

  afterEach(() => {
    try {
      httpMock?.verify();
    } finally {
      TestBed.resetTestingModule();
      vi.useRealTimers();
      vi.restoreAllMocks();
    }
  });

  it('mensal: chama ensure-next 1x, exibe só 2 cards e presença apenas no 1º persistido', async () => {
    setup({ team: makeTeam({ paymentFrequency: 'mensal' }) });
    const confirmed = [{ rsvpId: 'r1', name: 'Eu', isFirstTime: false, userId: 'user-1' }];
    const games = [
      makeGame('g1', 7, { confirmed }),
      makeGame('g2', 14, { confirmed }),
      makeGame('g3', 21)
    ];
    await flushInitialMonthly(games);

    const cards = cardsEls();
    expect(cards).toHaveLength(2);
    expect(findButtonExact('Não vou comparecer', cards[0])).not.toBeNull();
    expect(findButtonExact('Vou comparecer', cards[0])).toBeNull();
    expect(findButtonExact('Não vou', cards[0])).toBeNull();
    expect(findButtonExact('Não vou comparecer', cards[1])).toBeNull();
    expect(findButtonExact('Desfazer', cards[1])).toBeNull();
    expect(httpMock.match('/api/teams/t1/games')).toHaveLength(0);
    expect(emitted.at(-1)?.id).toBe('g1');
  });

  it('mensal: Não vou comparecer envia declined e recarrega mostrando Desfazer e nota', async () => {
    setup({ team: makeTeam({ paymentFrequency: 'mensal' }) });
    const confirmed = [{ rsvpId: 'r1', name: 'Eu', isFirstTime: false, userId: 'user-1' }];
    const initial = makeGame('g1', 7, { confirmedCount: 1, confirmed });
    await flushInitialMonthly([initial]);

    expect(fixture.nativeElement.textContent).toContain('Presença confirmada');
    const declineBtn = findButtonExact('Não vou comparecer')!;
    expect(declineBtn).not.toBeNull();
    expect(findButtonExact('Vou comparecer')).toBeNull();
    expect(findButtonExact('Não vou')).toBeNull();

    declineBtn.click();
    await settle();
    const rsvpReq = httpMock.expectOne('/api/teams/t1/games/g1/rsvp');
    expect(rsvpReq.request.method).toBe('POST');
    expect(rsvpReq.request.body).toEqual({ status: 'declined' });
    // Sem otimismo: antes do POST/reload ainda mostra o botão anterior
    expect(findButtonExact('Desfazer')).toBeNull();
    rsvpReq.flush({ status: 'declined' });
    await settle();

    const reloadReq = httpMock.expectOne('/api/teams/t1/games/ensure-next');
    reloadReq.flush({
      games: [
        {
          ...initial,
          confirmedCount: 0,
          confirmed: [{ rsvpId: 'r2', name: 'Bia', isFirstTime: false, userId: 'other-user' }]
        }
      ]
    });
    await settle();

    expect(fixture.nativeElement.textContent).not.toContain('Presença confirmada');
    expect(fixture.nativeElement.textContent).toContain('Você marcou que não vai comparecer.');
    expect(findButtonExact('Desfazer')).not.toBeNull();
    expect(findButtonExact('Não vou comparecer')).toBeNull();
  });

  it('mensal: Desfazer com lista aberta envia confirmed e volta para Não vou comparecer', async () => {
    setup({ team: makeTeam({ paymentFrequency: 'mensal' }) });
    const declinedGame = makeGame('g1', 7, {
      listClosed: false,
      closesAt: new Date(Date.now() + 5 * 24 * 3600 * 1000).toISOString()
    });
    await flushInitialMonthly([declinedGame]);

    const undoBtn = findButtonExact('Desfazer') as HTMLButtonElement;
    expect(undoBtn).not.toBeNull();
    expect(undoBtn.disabled).toBe(false);

    undoBtn.click();
    await settle();
    const rsvpReq = httpMock.expectOne('/api/teams/t1/games/g1/rsvp');
    expect(rsvpReq.request.body).toEqual({ status: 'confirmed' });
    expect(findButtonExact('Não vou comparecer')).toBeNull();
    rsvpReq.flush({ status: 'confirmed' });
    await settle();

    httpMock.expectOne('/api/teams/t1/games/ensure-next').flush({
      games: [
        {
          ...declinedGame,
          confirmed: [{ rsvpId: 'r3', name: 'Eu', isFirstTime: false, userId: 'user-1' }]
        }
      ]
    });
    await settle();

    expect(findButtonExact('Não vou comparecer')).not.toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Presença confirmada');
    expect(findButtonExact('Desfazer')).toBeNull();
  });

  it('mensal: Desfazer com lista fechada fica desabilitado e mostra aviso com início sem 48h', async () => {
    setup({ team: makeTeam({ paymentFrequency: 'mensal' }) });
    await flushInitialMonthly([
      makeGame('g1', 7, { listClosed: true, closesAt: new Date(Date.now() - 3600 * 1000).toISOString() })
    ]);
    const undo = findButtonExact('Desfazer') as HTMLButtonElement;
    expect(undo).not.toBeNull();
    expect(cardsEls()).toHaveLength(1);
    expect(undo.disabled).toBe(true);
    expect(emitted.at(-1)?.id).toBe('g1');
    expect(cardsEls()[0].textContent).toContain('Lista fechada');
    expect(cardsEls()[0].textContent).toContain('Você marcou que não vai comparecer.');
    const hint = cardsEls()[0].querySelector('.closed-hint')?.textContent ?? '';
    expect(hint).toContain('início');
    expect(hint).not.toContain('48 horas');
  });

  it('diário: mantém Vou comparecer e Não vou com chamadas confirmed/declined', async () => {
    setup({ team: makeTeam({ paymentFrequency: 'diaria' }) });
    const initial = makeGame('g1', 7);
    await flushInitialDaily([initial]);

    expect(findButtonExact('Não vou comparecer')).toBeNull();
    const attend = findButtonExact('Vou comparecer')!;
    const decline = findButtonExact('Não vou')!;
    expect(attend).not.toBeNull();
    expect(decline).not.toBeNull();
    expect(attend.querySelector('svg')).not.toBeNull();

    attend.click();
    await settle();
    const confirmReq = httpMock.expectOne('/api/teams/t1/games/g1/rsvp');
    expect(confirmReq.request.body).toEqual({ status: 'confirmed' });
    confirmReq.flush({});
    await settle();
    httpMock.expectOne((r) => r.url === '/api/teams/t1/games').flush({ games: [initial] });
    await settle();

    findButtonExact('Não vou')!.click();
    await settle();
    const declineReq = httpMock.expectOne('/api/teams/t1/games/g1/rsvp');
    expect(declineReq.request.body).toEqual({ status: 'declined' });
    declineReq.flush({});
    await settle();
    httpMock.expectOne((r) => r.url === '/api/teams/t1/games').flush({ games: [initial] });
    await settle();
    expect(findButtonExact('Vou comparecer')).not.toBeNull();
  });

  it('listClosed no diário mantém aviso de 48 horas', async () => {
    setup({ team: makeTeam({ paymentFrequency: 'diaria' }) });
    fixture.detectChanges();
    await settle();
    httpMock
      .expectOne((req) => req.url === '/api/teams/t1/games' && req.params.get('upcoming') === 'true')
      .flush({ games: [makeGame('g1', 7, { listClosed: true })] });
    await settle();
    expect((findButton('Vou comparecer') as HTMLButtonElement).disabled).toBe(true);
    const hint = fixture.nativeElement.querySelector('.closed-hint')?.textContent ?? '';
    expect(hint).toContain('48 horas');
  });

  it('diário: mostra projeções sem persistir, sem presença; membro não vê Confirmar data', async () => {
    setup({ team: makeTeam({ paymentFrequency: 'diaria', role: 'membro' }), role: 'membro' });
    fixture.detectChanges();
    await settle();
    const getReq = httpMock.expectOne((req) =>
      req.url === '/api/teams/t1/games' && req.params.get('upcoming') === 'true'
    );
    expect(getReq.request.method).toBe('GET');
    getReq.flush({ games: [] });
    await settle();

    const cards = cardsEls();
    expect(cards).toHaveLength(2);
    expect(fixture.nativeElement.textContent).toContain('Previsão');
    expect(fixture.nativeElement.textContent).toContain('A confirmar pela gestão');
    expect(findButton('Confirmar data')).toBeNull();
    expect(findButton('Vou comparecer')).toBeNull();
    httpMock.expectNone('/api/teams/t1/games/ensure-next');
    expect(emitted.at(-1)).toBeNull();
  });

  it('diário presidente: Confirmar data chama confirm-date, recarrega e só então libera presença', async () => {
    const team = makeTeam({ paymentFrequency: 'diaria', role: 'presidente' });
    setup({ team, role: 'presidente' });
    fixture.detectChanges();
    await settle();
    httpMock
      .expectOne((req) => req.url === '/api/teams/t1/games')
      .flush({ games: [] });
    await settle();

    const cards = cardsEls();
    expect(cards[0].textContent).not.toContain('Vou comparecer');
    const confirmBtn = findButton('Confirmar data', cards[0])!;
    expect(confirmBtn).not.toBeNull();
    const expectedIso = cards[0].querySelector('.game-date')?.textContent ?? '';
    expect(expectedIso.length).toBeGreaterThan(0);

    confirmBtn.click();
    await settle();
    const confirmReq = httpMock.expectOne('/api/teams/t1/games/confirm-date');
    expect(confirmReq.request.method).toBe('POST');
    expect(typeof (confirmReq.request.body as { startsAt: string }).startsAt).toBe('string');
    const confirmedIso = (confirmReq.request.body as { startsAt: string }).startsAt;
    // Antes do confirm-date terminar, presença ainda não existe
    expect(findButton('Vou comparecer')).toBeNull();

    confirmReq.flush(makeGame('g-conf', 3, { startsAt: confirmedIso }));
    await settle();

    httpMock
      .expectOne((req) => req.url === '/api/teams/t1/games' && req.params.get('upcoming') === 'true')
      .flush({ games: [makeGame('g-conf', 3, { startsAt: confirmedIso })] });
    await settle();

    expect(cardsEls()[0].textContent).toContain('Vou comparecer');
    expect(emitted.at(-1)?.id).toBe('g-conf');
  });

  it('diário com projeção antes de persistido: RSVP e nextGameChange no persistido, projeção com Confirmar data', async () => {
    // Segunda-feira 28/12/2026 12:00 local; projeções de terça em 29/12 e 05/01
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 11, 28, 12, 0, 0));
    const team = makeTeam({ paymentFrequency: 'diaria', weekday: 'terça-feira', startTime: '19:00' });
    setup({ team });
    fixture.detectChanges();
    await settle();

    // Persistido em qui 31/12: fica entre a 1ª projeção (29/12) e a 2ª (05/01)
    const far = new Date(2026, 11, 31, 19, 0, 0);
    const persisted = makeGame('g-far', 3, { startsAt: far.toISOString() });
    httpMock
      .expectOne((req) => req.url === '/api/teams/t1/games')
      .flush({ games: [persisted] });
    await settle();

    const cards = cardsEls();
    expect(cards).toHaveLength(2);
    expect(cards[0].querySelector('.confirm-date-button')).not.toBeNull();
    expect(cards[0].querySelectorAll('.attend-button')).toHaveLength(0);
    expect(cards[0].querySelectorAll('.decline-button')).toHaveLength(0);
    expect(cards[1].querySelectorAll('.attend-button')).toHaveLength(1);
    expect(cards[1].querySelectorAll('.decline-button')).toHaveLength(1);
    expect(emitted.at(-1)?.id).toBe('g-far');
  });

  it('monta com activeTeamId restaurado antes do time: recarrega quando activeTeam mensal chega', async () => {
    setup({ team: null, activeTeamId: 't1' });
    fixture.detectChanges();
    await settle();

    // Sem objeto do time ainda, 1ª carga cai no fluxo diário sem projeções
    httpMock
      .expectOne((req) => req.url === '/api/teams/t1/games' && req.params.get('upcoming') === 'true')
      .flush({ games: [] });
    await settle();
    expect(httpMock.match('/api/teams/t1/games/ensure-next')).toHaveLength(0);

    activeTeamState.set(makeTeam({ id: 't1', paymentFrequency: 'mensal' }));
    fixture.detectChanges();
    await settle();

    const req = httpMock.expectOne('/api/teams/t1/games/ensure-next');
    expect(req.request.method).toBe('POST');
    req.flush({ games: [makeGame('g1', 7), makeGame('g2', 14), makeGame('g3', 21)] });
    await settle();

    const cards = cardsEls();
    expect(cards).toHaveLength(2);
    expect(cards[0].textContent).toContain('Desfazer');
    expect(cards[1].textContent).not.toContain('Desfazer');
    expect(emitted.at(-1)?.id).toBe('g1');
  });

  it('trocar para racha B cuja carga falha emite null e não mantém gameId do racha A', async () => {
    setup({ team: makeTeam({ id: 't1' }) });
    await flushInitialMonthly([makeGame('gA', 7)]);
    expect(emitted.at(-1)?.id).toBe('gA');

    activeTeamState.set(makeTeam({ id: 't2', paymentFrequency: 'mensal' }));
    activeTeamIdState.set('t2');
    fixture.detectChanges();
    await settle();

    // Já limpa e emite null ao trocar de racha
    expect(emitted.at(-1)).toBeNull();
    httpMock
      .expectOne('/api/teams/t2/games/ensure-next')
      .flush('erro', { status: 500, statusText: 'Server Error' });
    await settle();

    expect(emitted.at(-1)).toBeNull();
    expect(cardsEls()).toHaveLength(0);
    expect(fixture.nativeElement.querySelector('[role="alert"]')).not.toBeNull();
  });

  it('troca de racha recarrega, ignora resposta antiga e limpa dados antigos; sem racha não faz HTTP', async () => {
    setup({ team: makeTeam({ id: 't1' }) });
    fixture.detectChanges();
    await settle();
    const reqT1 = httpMock.expectOne('/api/teams/t1/games/ensure-next');

    // Troca rápida antes de t1 responder
    activeTeamState.set(makeTeam({ id: 't2', paymentFrequency: 'mensal' }));
    activeTeamIdState.set('t2');
    fixture.detectChanges();
    await settle();

    const reqT2 = httpMock.expectOne('/api/teams/t2/games/ensure-next');
    reqT1.flush({ games: [makeGame('old-game', 5)] });
    reqT2.flush({ games: [makeGame('new-game', 6, { teamId: 't2' })] });
    await settle();

    expect(emitted.at(-1)?.id).toBe('new-game');
    expect(fixture.nativeElement.textContent).not.toContain('old-game');

    // Limpa racha ativo: sem HTTP
    activeTeamState.set(null);
    activeTeamIdState.set(null);
    fixture.detectChanges();
    await settle();
    expect(cardsEls()).toHaveLength(0);
    expect(fixture.nativeElement.textContent).toContain('Selecione ou crie um racha');
    expect(emitted.at(-1)).toBeNull();
  });

  it('erro HTTP mostra role=alert e botão Tentar novamente recupera', async () => {
    setup();
    fixture.detectChanges();
    await settle();
    httpMock
      .expectOne('/api/teams/t1/games/ensure-next')
      .flush('erro', { status: 500, statusText: 'Server Error' });
    await settle();

    expect(fixture.nativeElement.querySelector('[role="alert"]')).not.toBeNull();
    const retryBtn = findButton('Tentar novamente')!;
    expect(retryBtn).not.toBeNull();

    retryBtn.click();
    await settle();
    httpMock
      .expectOne('/api/teams/t1/games/ensure-next')
      .flush({ games: [makeGame('g-retry', 4)] });
    await settle();
    expect(fixture.nativeElement.querySelector('[role="alert"]')).toBeNull();
    expect(cardsEls()).toHaveLength(1);
    expect(emitted.at(-1)?.id).toBe('g-retry');
  });

  it('sem racha ativo no arranque não faz HTTP, mostra estado vazio e emite null', async () => {
    setup({ team: null });
    fixture.detectChanges();
    await settle();
    expect(httpMock.match(() => true)).toHaveLength(0);
    expect(fixture.nativeElement.textContent).toContain('Selecione ou crie um racha');
    expect(emitted).toContain(null);
  });

  it('emite null quando mensal retorna vazio e exibe orientação', async () => {
    setup();
    await flushInitialMonthly([]);
    expect(emitted.at(-1)).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Verifique dia da semana e horário');
  });

  it('diário mostra cards projetados com datas corretas do schedule puro', async () => {
    const now = new Date();
    const targetDay = (now.getDay() + 1) % 7;
    setup({
      team: makeTeam({
        paymentFrequency: 'diaria',
        weekday: WEEKDAY_LABELS[targetDay],
        startTime: '19:00'
      })
    });
    fixture.detectChanges();
    await settle();
    httpMock.expectOne((req) => req.url === '/api/teams/t1/games').flush({ games: [] });
    await settle();
    expect(cardsEls()).toHaveLength(2);
    expect(nextProjectedDates(WEEKDAY_LABELS[targetDay], '19:00', 2, now).length).toBe(2);
  });
});
