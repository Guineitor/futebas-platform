import { computed, provideZonelessChangeDetection, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TeamContext } from '../../core/team/team-context';
import { PaymentFrequency, Team } from '../../core/team/team.model';
import { AuthService } from '../../core/auth/auth.service';
import { Caixa } from './caixa';
import { LedgerEntry, LedgerResponse } from './caixa.model';
import {
  allButtons,
  el,
  findButton,
  flushFinanceLogs,
  makeCharge,
  makeEntry,
  makeGame,
  pageText
} from './caixa-test-utils';

function makePage(prefix: string, count: number): LedgerEntry[] {
  return Array.from({ length: count }, (_, index) =>
    makeEntry({
      id: `${prefix}-${index + 1}`,
      displayName: `Pessoa ${prefix} ${index + 1}`,
      signedAmountCents: 1000 + index
    })
  );
}

describe('Caixa — mensal sem rateio e extrato com scroll infinito', () => {
  let httpMock: HttpTestingController;
  let activeTeamId: ReturnType<typeof signal<string | null>>;
  let activeRole: ReturnType<typeof signal<string | null>>;
  let paymentFrequency: ReturnType<typeof signal<PaymentFrequency>>;
  let originalIntersectionObserver: typeof IntersectionObserver | undefined;

  beforeEach(() => {
    activeTeamId = signal<string | null>('team-1');
    activeRole = signal<string | null>('tesoureira');
    paymentFrequency = signal<PaymentFrequency>('diaria');
    const activeTeam = computed<Team | null>(() =>
      activeTeamId()
        ? {
            id: activeTeamId() as string,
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
    originalIntersectionObserver = globalThis.IntersectionObserver;
  });

  afterEach(() => {
    if (originalIntersectionObserver) {
      globalThis.IntersectionObserver = originalIntersectionObserver;
    } else {
      delete (globalThis as { IntersectionObserver?: unknown }).IntersectionObserver;
    }
    httpMock.verify();
  });

  async function mountMonthly(
    ledger: LedgerResponse,
    options: { teamId?: string } = {}
  ): Promise<ComponentFixture<Caixa>> {
    paymentFrequency.set('mensal');
    const teamId = options.teamId ?? 'team-1';
    activeTeamId.set(teamId);
    const fixture = TestBed.createComponent(Caixa);
    fixture.detectChanges();
    const ledgerReq = httpMock.expectOne((r) => r.method === 'GET' && r.url === `/api/teams/${teamId}/ledger`);
    expect(ledgerReq.request.params.get('limit')).toBe('10');
    expect(ledgerReq.request.params.get('offset')).toBe('0');
    ledgerReq.flush(ledger);
    httpMock
      .expectOne((r) => r.method === 'GET' && r.url === `/api/teams/${teamId}/games`)
      .flush({ games: [makeGame({ id: `game-${teamId}` })] });
    await new Promise((resolve) => setTimeout(resolve, 0));
    httpMock
      .expectOne((r) => r.method === 'GET' && r.url === `/api/teams/${teamId}/games/game-${teamId}/charges`)
      .flush({ gameId: `game-${teamId}`, rentAmountCents: 20000, charges: [] });
    flushFinanceLogs(httpMock);
    await fixture.whenStable();
    flushFinanceLogs(httpMock);
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture;
  }

  it('mensal busca limit=10 offset=0, remove Rateio do aluguel e preserva estrutura do extrato', async () => {
    const fixture = await mountMonthly({ balanceCents: 25000, entries: makePage('p1', 10), hasMore: true });
    const host = fixture.nativeElement as HTMLElement;

    expect(host.querySelector('.charges-section')).toBeNull();
    expect(pageText(fixture)).not.toContain('Rateio do aluguel');
    expect(el(fixture, '.balance-value').textContent).toContain('R$ 250,00');
    expect(el(fixture, '.ledger-section')).toBeTruthy();
    expect(pageText(fixture)).toContain('Extrato do caixa');

    const items = host.querySelectorAll('.ledger-list .ledger-item');
    expect(items).toHaveLength(10);
    expect(items[0].querySelector('time')).not.toBeNull();
    expect(items[0].querySelector('.ledger-kind')?.textContent?.trim()).toBe('Pagamento Pix');
    expect(items[0].querySelector('.ledger-person')?.textContent?.trim()).toContain('Pessoa p1 1');
    expect(items[0].querySelector('.ledger-amount')?.textContent).toContain('+R$ 10,00');
    expect(findButton(fixture, 'Carregar mais').getAttribute('data-testid')).toBe('load-more-ledger');
  });

  it('mensal pagina por offset=10 e offset=20 até hasMore=false deduplicando IDs repetidos', async () => {
    const fixture = await mountMonthly({ balanceCents: 10000, entries: makePage('p1', 10), hasMore: true });

    findButton(fixture, 'Carregar mais').click();
    fixture.detectChanges();
    expect(findButton(fixture, 'Carregando...').disabled).toBe(true);
    const page2 = httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-1/ledger' && r.params.get('offset') === '10'
    );
    expect(page2.request.params.get('limit')).toBe('10');
    page2.flush({ balanceCents: 12000, entries: makePage('p2', 10), hasMore: true });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.ledger-item')).toHaveLength(20);

    findButton(fixture, 'Carregar mais').click();
    const page3 = httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-1/ledger' && r.params.get('offset') === '20'
    );
    expect(page3.request.params.get('limit')).toBe('10');
    // 1 item repetido da página anterior + 3 itens novos: dedup por id deve manter só 23 no total
    const lastBatch = [makeEntry({ id: 'p2-10' }), ...makePage('p3', 3)];
    page3.flush({ balanceCents: 15000, entries: lastBatch, hasMore: false });
    await fixture.whenStable();
    fixture.detectChanges();

    const items = (fixture.nativeElement as HTMLElement).querySelectorAll('.ledger-item');
    expect(items).toHaveLength(23);
    const people = Array.from(items).map((li) => li.querySelector('.ledger-person')?.textContent);
    expect(new Set(people).size).toBe(23);
    expect(el(fixture, '.balance-value').textContent).toContain('R$ 150,00');
    expect(fixture.nativeElement.querySelector('[data-testid="load-more-ledger"]')).toBeNull();
    expect(allButtons(fixture, 'Carregar mais')).toHaveLength(0);
  });

  it('mensal infere hasMore pelo tamanho do lote quando servidor omite o campo', async () => {
    const fixture = await mountMonthly({ balanceCents: 0, entries: makePage('p1', 10) });
    expect(findButton(fixture, 'Carregar mais')).toBeTruthy();

    findButton(fixture, 'Carregar mais').click();
    const next = httpMock.expectOne(
      (r) => r.url === '/api/teams/team-1/ledger' && r.params.get('offset') === '10'
    );
    next.flush({ balanceCents: 0, entries: makePage('p2', 4) });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.ledger-item')).toHaveLength(14);
    expect(fixture.nativeElement.querySelector('[data-testid="load-more-ledger"]')).toBeNull();
  });

  it('IntersectionObserver dispara loadMoreLedger quando sentinela entra na viewport e desconecta no fim', async () => {
    const callbacks: IntersectionObserverCallback[] = [];
    let disconnectCount = 0;
    class FakeIntersectionObserver {
      constructor(cb: IntersectionObserverCallback) {
        callbacks.push(cb);
      }
      observe(): void {}
      unobserve(): void {}
      disconnect(): void {
        disconnectCount += 1;
      }
      takeRecords(): IntersectionObserverEntry[] {
        return [];
      }
      root: Element | Document | null = null;
      rootMargin = '0px';
      thresholds: ReadonlyArray<number> = [];
    }
    globalThis.IntersectionObserver = FakeIntersectionObserver as unknown as typeof IntersectionObserver;

    const fixture = await mountMonthly({ balanceCents: 0, entries: makePage('p1', 10), hasMore: true });
    fixture.detectChanges();
    expect(callbacks.length).toBeGreaterThan(0);

    const cb = callbacks[callbacks.length - 1];
    cb([{ isIntersecting: true } as IntersectionObserverEntry], {} as IntersectionObserver);
    const next = httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-1/ledger' && r.params.get('offset') === '10'
    );
    next.flush({ balanceCents: 0, entries: makePage('p2', 3), hasMore: false });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelectorAll('.ledger-item')).toHaveLength(13);
    expect(disconnectCount).toBeGreaterThan(0);
  });

  it('erro ao carregar mais páginas mantém extrato já exibido e reabilita botão', async () => {
    const fixture = await mountMonthly({ balanceCents: 0, entries: makePage('p1', 10), hasMore: true });
    findButton(fixture, 'Carregar mais').click();
    const next = httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-1/ledger' && r.params.get('offset') === '10'
    );
    next.flush({ error: { code: 'INTERNAL' } }, { status: 500, statusText: 'Error' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelectorAll('.ledger-item')).toHaveLength(10);
    expect(fixture.componentInstance.ledgerLoadingMore()).toBe(false);
    expect(findButton(fixture, 'Carregar mais').disabled).toBe(false);
    expect(el<HTMLElement>(fixture, '[role="alert"]').textContent).toContain('Não foi possível carregar o saldo e o extrato');
  });

  it('trocar de racha reseta páginas acumuladas e recarrega ledger do novo time', async () => {
    const fixture = await mountMonthly({ balanceCents: 10000, entries: makePage('t1', 10), hasMore: true });

    activeTeamId.set('team-2');
    fixture.detectChanges();
    const newLedger = httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-2/ledger'
    );
    expect(newLedger.request.params.get('limit')).toBe('10');
    expect(newLedger.request.params.get('offset')).toBe('0');
    newLedger.flush({ balanceCents: 5000, entries: makePage('t2', 2), hasMore: false });
    httpMock.expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-2/games').flush({ games: [] });
    flushFinanceLogs(httpMock);
    await fixture.whenStable();
    flushFinanceLogs(httpMock);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelectorAll('.ledger-item')).toHaveLength(2);
    expect(fixture.componentInstance.ledgerHasMore()).toBe(false);
    expect(fixture.nativeElement.querySelector('[data-testid="load-more-ledger"]')).toBeNull();
  });

  it('diária preserva Rateio do aluguel completo, GET /ledger sem limit/offset e sem botão de mais', async () => {
    paymentFrequency.set('diaria');
    const fixture = TestBed.createComponent(Caixa);
    fixture.detectChanges();
    const ledgerReq = httpMock.expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/ledger');
    expect(ledgerReq.request.params.keys()).toEqual([]);
    expect(ledgerReq.request.urlWithParams).toBe('/api/teams/team-1/ledger');
    ledgerReq.flush({ balanceCents: 3000, entries: makePage('d1', 3), hasMore: true });
    httpMock.expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/games').flush({ games: [makeGame()] });
    await new Promise((resolve) => setTimeout(resolve, 0));
    httpMock.expectOne((r) => r.method === 'GET' && r.url.endsWith('/games/game-1/charges')).flush({
      gameId: 'game-1',
      rentAmountCents: 20000,
      charges: [makeCharge({ id: 'c1', status: 'PENDING' })]
    });
    flushFinanceLogs(httpMock);
    await fixture.whenStable();
    flushFinanceLogs(httpMock);
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el(fixture, '.charges-section')).toBeTruthy();
    expect(el(fixture, '#charges-title').textContent).toContain('Rateio do aluguel');
    expect(el(fixture, '#game-select')).toBeTruthy();
    expect(findButton(fixture, 'Gerar rateio')).toBeTruthy();
    expect(findButton(fixture, 'Dar baixa Pix')).toBeTruthy();
    expect(fixture.nativeElement.querySelectorAll('.ledger-item')).toHaveLength(3);
    expect(fixture.nativeElement.querySelector('[data-testid="load-more-ledger"]')).toBeNull();
    expect(fixture.nativeElement.querySelector('.ledger-sentinel')).toBeNull();
    expect(fixture.componentInstance.ledgerHasMore()).toBe(false);
  });
});
