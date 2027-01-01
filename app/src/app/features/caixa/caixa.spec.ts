import { computed, provideZonelessChangeDetection, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TeamContext } from '../../core/team/team-context';
import { PaymentFrequency, Team } from '../../core/team/team.model';
import { AuthService } from '../../core/auth/auth.service';
import { Caixa, formatBRL } from './caixa';
import {
  allButtons,
  el,
  findButton,
  flushReloads,
  makeCharge,
  makeEntry,
  makeGame,
  mountCaixa,
  pageText
} from './caixa-test-utils';

describe('Caixa — exibição, permissões e offline', () => {
  let httpMock: HttpTestingController;
  let activeTeamId: ReturnType<typeof signal<string | null>>;
  let activeRole: ReturnType<typeof signal<string | null>>;
  let paymentFrequency: ReturnType<typeof signal<PaymentFrequency>>;

  beforeEach(() => {
    activeTeamId = signal<string | null>('team-1');
    activeRole = signal<string | null>('tesoureira');
    paymentFrequency = signal<PaymentFrequency>('diaria');
    const activeTeam = computed<Team | null>(() =>
      activeTeamId()
        ? {
            id: 'team-1',
            name: 'Racha Teste',
            kind: 'racha_ancora',
            weekday: 'sabado',
            startTime: '20:00',
            venueName: 'Arena Central',
            rentAmountCents: 20000,
            welcomeText: '',
            inviteCode: 'ABC123',
            role: (activeRole() as Team['role']) ?? 'membro',
            createdBy: 'user-1',
            createdAt: '2026-01-01T00:00:00Z',
            paymentFrequency: paymentFrequency()
          }
        : null
    );
    TestBed.configureTestingModule({
      imports: [Caixa],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: TeamContext, useValue: { activeTeamId, activeRole, activeTeam } },
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('formatBRL formata centavos positivos e negativos em BRL determinístico', () => {
    expect(formatBRL(10000)).toBe('R$ 100,00');
    expect(formatBRL(-5000)).toBe('-R$ 50,00');
    expect(formatBRL(2223)).toBe('R$ 22,23');
  });

  it('sem racha ativo orienta a escolher racha e não dispara HTTP', async () => {
    activeTeamId.set(null);
    const fixture = TestBed.createComponent(Caixa);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(pageText(fixture)).toContain('Escolha ou crie um racha');
    expect(httpMock.match(() => true)).toHaveLength(0);
  });

  it('sem jogos exibe orientação para criar jogo da semana sem seletor quebrado', async () => {
    const fixture = await mountCaixa(httpMock, { games: [] });
    expect(pageText(fixture)).toContain('Crie o jogo da semana');
    expect((fixture.nativeElement as HTMLElement).querySelector('#game-select')).toBeNull();
  });

  it('exibe saldo, rótulos do extrato com sinal explícito e badge de anulada', async () => {
    const fixture = await mountCaixa(httpMock, {
      ledger: {
        balanceCents: 10000,
        entries: [
          makeEntry({ id: 'e1', signedAmountCents: 15000, displayName: 'Carla Souza' }),
          makeEntry({ id: 'e2', kind: 'reversal', signedAmountCents: -5000, displayName: undefined, note: 'Estorno devolvido' })
        ]
      },
      charges: [makeCharge({ status: 'VOID' })]
    });
    const text = pageText(fixture);
    expect(text).toContain('Saldo interno do racha');
    expect(text).toContain('R$ 100,00');
    expect(text).toContain('Pagamento Pix');
    expect(text).toContain('+R$ 150,00');
    expect(text).toContain('Estorno');
    expect(text).toContain('-R$ 50,00');
    expect(text).toContain('Carla Souza');
    expect(text).toContain('Estorno devolvido');
    expect(text).toContain('Estornada');
    expect(allButtons(fixture, 'Estornar')).toHaveLength(0);
    expect(text).not.toContain('Stripe');
  });

  it('membro não vê botões de escrita, recebe aviso de permissão mas vê saldo e extrato', async () => {
    activeRole.set('membro');
    const fixture = await mountCaixa(httpMock, {
      charges: [makeCharge({ status: 'PENDING' }), makeCharge({ id: 'c2', status: 'PAID' })]
    });
    expect(allButtons(fixture, 'Gerar rateio')).toHaveLength(0);
    expect(allButtons(fixture, 'Dar baixa Pix')).toHaveLength(0);
    expect(allButtons(fixture, 'Estornar')).toHaveLength(0);
    expect(pageText(fixture)).toContain('Somente a presidente ou a tesoureira registra baixas do aluguel');
    expect(pageText(fixture)).toContain('Ana Beatriz');
  });

  it('presidente vê botões de escrita e gera rateio no racha diário', async () => {
    activeRole.set('presidente');
    const fixture = await mountCaixa(httpMock, {
      charges: [makeCharge({ status: 'PENDING' }), makeCharge({ id: 'c2', status: 'PAID' })]
    });
    expect(pageText(fixture)).not.toContain('Somente a presidente ou a tesoureira registra baixas');
    expect(findButton(fixture, 'Gerar rateio').disabled).toBe(false);
    expect(findButton(fixture, 'Dar baixa Pix').disabled).toBe(false);
    expect(findButton(fixture, 'Estornar').disabled).toBe(false);

    findButton(fixture, 'Gerar rateio').click();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/games/game-1/charges'));
    post.flush({ gameId: 'game-1', rentAmountCents: 20000, charges: [makeCharge()] });
    await flushReloads(httpMock, fixture, 'game-1', { balanceCents: 0, entries: [] }, [makeCharge()]);
  });

  it('listGames chama GET /games com upcoming=true e urlWithParams contém o filtro', async () => {
    const fixture = TestBed.createComponent(Caixa);
    fixture.detectChanges();
    httpMock.expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/ledger')
      .flush({ balanceCents: 0, entries: [] });
    const gamesReq = httpMock.expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/games');
    expect(gamesReq.request.urlWithParams).toContain('upcoming=true');
    gamesReq.flush({ games: [makeGame()] });
    await new Promise((resolve) => setTimeout(resolve, 0));
    httpMock.expectOne((r) => r.method === 'GET' && r.url.endsWith('/games/game-1/charges'))
      .flush({ gameId: 'game-1', rentAmountCents: 20000, charges: [] });
    httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/finance-logs'))
      .forEach((req) => req.flush({ logs: [] }));
    await fixture.whenStable();
  });

  it('ordena jogos futuros por startsAt crescente e seleciona o mais próximo', async () => {
    const later = makeGame({ id: 'game-later', startsAt: '2027-01-09T23:00:00Z' });
    const sooner = makeGame({ id: 'game-2', startsAt: '2027-01-02T23:00:00Z' });
    const fixture = await mountCaixa(httpMock, { games: [later, sooner] });
    expect(fixture.componentInstance.selectedGameId()).toBe('game-2');
    expect(el<HTMLSelectElement>(fixture, '#game-select').value).toBe('game-2');
  });

  it('racha mensal oculta Rateio do aluguel e ações de cobrança mantendo saldo e extrato', async () => {
    activeRole.set('presidente');
    paymentFrequency.set('mensal');
    const fixture = await mountCaixa(httpMock, {
      charges: [makeCharge({ status: 'PENDING' }), makeCharge({ id: 'c2', status: 'PAID' })]
    });
    expect((fixture.nativeElement as HTMLElement).querySelector('.charges-section')).toBeNull();
    expect(pageText(fixture)).not.toContain('Rateio do aluguel');
    expect(pageText(fixture)).not.toContain('monthly-rateio-info');
    expect(pageText(fixture)).toContain('Saldo interno do racha');
    expect(pageText(fixture)).toContain('Extrato do caixa');
    expect(allButtons(fixture, 'Gerar rateio')).toHaveLength(0);
    expect(allButtons(fixture, 'Dar baixa Pix')).toHaveLength(0);
    expect(allButtons(fixture, 'Estornar')).toHaveLength(0);

    await fixture.componentInstance.generateRateio();
    httpMock.expectNone((r) => r.method === 'POST');
  });

  it('422 MONTHLY_USE_MONTHLY_FEES ao gerar rateio mostra mensagem amigável orientando mensalidade', async () => {
    const fixture = await mountCaixa(httpMock, { charges: [] });
    findButton(fixture, 'Gerar rateio').click();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/games/game-1/charges'));
    paymentFrequency.set('mensal');
    post.flush({ error: { code: 'MONTHLY_USE_MONTHLY_FEES' } }, { status: 422, statusText: 'Unprocessable Entity' });
    await flushReloads(httpMock, fixture, 'game-1', { balanceCents: 0, entries: [] }, []);
    const alert = (fixture.nativeElement as HTMLElement).querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('mensalidade');
    expect(alert?.textContent).toContain('Home Racha');
    expect(allButtons(fixture, 'Gerar rateio')).toHaveLength(0);
  });

  it('tesoureira vê botões habilitados conforme status da cobrança', async () => {
    const fixture = await mountCaixa(httpMock, {
      charges: [makeCharge({ status: 'PENDING' }), makeCharge({ id: 'c2', status: 'PAID' })]
    });
    expect(findButton(fixture, 'Gerar rateio').disabled).toBe(false);
    expect(findButton(fixture, 'Dar baixa Pix').disabled).toBe(false);
    expect(findButton(fixture, 'Estornar').disabled).toBe(false);
  });

  it('trocar jogo no select recarrega as cobranças do novo jogo', async () => {
    const game2 = makeGame({ id: 'game-2', venueName: 'Quadra B' });
    const fixture = await mountCaixa(httpMock, {
      games: [makeGame(), game2],
      charges: [makeCharge({ displayName: 'Pessoa Jogo 1' })]
    });
    expect(pageText(fixture)).toContain('Pessoa Jogo 1');
    const select = el<HTMLSelectElement>(fixture, '#game-select');
    select.value = 'game-2';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    httpMock.expectOne((r) => r.method === 'GET' && r.url.endsWith('/games/game-2/charges'))
      .flush({ gameId: 'game-2', rentAmountCents: 20000, charges: [makeCharge({ gameId: 'game-2', displayName: 'Pessoa Jogo 2' })] });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(pageText(fixture)).toContain('Pessoa Jogo 2');
    expect(pageText(fixture)).not.toContain('Pessoa Jogo 1');
  });

  it('offline desabilita ações, exibe mensagem exata e volta ao reconectar', async () => {
    const fixture = await mountCaixa(httpMock, { charges: [makeCharge({ status: 'PENDING' })] });
    window.dispatchEvent(new Event('offline'));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(pageText(fixture)).toContain('Sem conexão: confirme o caixa quando estiver online');
    expect(findButton(fixture, 'Gerar rateio').disabled).toBe(true);
    expect(findButton(fixture, 'Dar baixa Pix').disabled).toBe(true);

    window.dispatchEvent(new Event('online'));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(pageText(fixture)).not.toContain('Sem conexão: confirme o caixa quando estiver online');
    expect(findButton(fixture, 'Gerar rateio').disabled).toBe(false);
  });

  it('422 NO_CONFIRMED_RSVP ao gerar rateio mostra alerta claro e recarrega dados', async () => {
    const fixture = await mountCaixa(httpMock, { charges: [] });
    findButton(fixture, 'Gerar rateio').click();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/games/game-1/charges'));
    expect(post.request.body).toEqual({});
    post.flush({ error: { code: 'NO_CONFIRMED_RSVP' } }, { status: 422, statusText: 'Unprocessable Entity' });
    await flushReloads(httpMock, fixture, 'game-1', { balanceCents: 0, entries: [] }, []);
    const alert = (fixture.nativeElement as HTMLElement).querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('confirmadas');
  });

  it('envia Authorization Bearer nas requisições de caixa', async () => {
    const fixture = await mountCaixa(httpMock, { charges: [makeCharge({ status: 'PENDING' })] });
    httpMock
      .match((r) => r.url.startsWith('/api/teams/team-1/'))
      .forEach((req) => expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token'));
    findButton(fixture, 'Gerar rateio').click();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/games/game-1/charges'));
    expect(post.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    post.flush({ gameId: 'game-1', rentAmountCents: 20000, charges: [makeCharge({ status: 'PENDING' })] });
    await flushReloads(httpMock, fixture, 'game-1', { balanceCents: 0, entries: [] }, [makeCharge({ status: 'PENDING' })]);
    expect(httpMock.match(() => true).length).toBe(0);
  });
});
