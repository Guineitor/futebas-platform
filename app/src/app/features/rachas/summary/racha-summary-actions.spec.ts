import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../../core/auth/auth.service';
import { STORAGE_KEYS } from '../../../core/constants/storage-keys';
import { TeamContext } from '../../../core/team/team-context';
import { Role, Team } from '../../../core/team/team.model';
import { Rachas } from '../rachas';
import { formatBrlCents, formatDateBr } from './summary-calc';
import { GameChargeItem, GameSummaryItem, MonthlyFeesSummaryResponse } from './summary.model';

interface MockMember {
  userId: string;
  name: string;
  role: Role;
}

interface TeamMockData {
  games: GameSummaryItem[];
  charges: GameChargeItem[];
  members: MockMember[];
  monthly?: MonthlyFeesSummaryResponse;
}

function makeTeam(
  overrides: Partial<Team> & { paymentFrequency?: PaymentFrequencyName } = {}
): Team & { paymentFrequency?: PaymentFrequencyName } {
  return {
    id: 'team-a',
    name: 'Racha A',
    kind: 'racha_ancora',
    weekday: 'sábado',
    startTime: '20:00',
    venueName: 'Arena Central',
    rentAmountCents: 20000,
    welcomeText: '',
    inviteCode: 'RACHA11',
    role: 'presidente',
    createdBy: 'user-1',
    createdAt: '2026-12-01T12:00:00Z',
    paymentFrequency: 'diaria',
    ...overrides
  };
}

type PaymentFrequencyName = 'diaria' | 'mensal';

function member(userId: string, name: string, role: Role = 'membro'): MockMember {
  return { userId, name, role };
}

function fee(userId: string, name: string, amountCents: number, status: 'PENDING' | 'PAID') {
  return { userId, name, role: 'membro' as Role, amountCents, status, paidAt: status === 'PAID' ? '2027-01-05T10:00:00Z' : null };
}

function monthlyResponse(fees: MonthlyFeesSummaryResponse['fees'], overrides: Partial<MonthlyFeesSummaryResponse> = {}): MonthlyFeesSummaryResponse {
  const paidCents = fees.filter((f) => f.status === 'PAID').reduce((sum, f) => sum + f.amountCents, 0);
  const monthlyTargetCents = fees.reduce((sum, f) => sum + f.amountCents, 0);
  return {
    month: '2027-01',
    paymentFrequency: 'mensal',
    dueDay: 10,
    dueDate: '2027-01-10',
    monthlyTargetCents,
    baseAmountCents: 10000,
    paidCents,
    remainingCents: Math.max(0, monthlyTargetCents - paidCents),
    fees,
    ...overrides
  };
}

describe('Rachas — ações de cobrança e baixa mensal (FUT-18)', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Rachas>;
  let openSpy: ReturnType<typeof vi.spyOn>;
  let teams: Team[];
  let dataByTeam: Record<string, TeamMockData>;

  beforeEach(() => {
    localStorage.clear();
    teams = [];
    dataByTeam = {};
    openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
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
    for (const req of httpMock.match((r) => r.method === 'GET' && r.url.includes('/payment-tasks'))) {
      if (!req.cancelled) req.flush({ items: [] });
    }
    httpMock.verify();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  function bodyForGet(url: string): object {
    const teamId = url.match(/\/api\/teams\/([^/]+)/)?.[1] ?? '';
    const data = dataByTeam[teamId];
    if (url.endsWith('/api/teams')) return { teams };
    if (url.endsWith('/monthly-fees')) return data?.monthly ?? {};
    if (url.includes('/payment-tasks')) return { items: [] };
    if (url.includes('/games/') && url.endsWith('/charges')) {
      return { gameId: data?.games[0]?.id ?? 'game-1', rentAmountCents: 20000, charges: data?.charges ?? [] };
    }
    if (url.endsWith('/games')) return { games: data?.games ?? [] };
    if (url.endsWith('/members')) return { members: data?.members ?? [] };
    return {};
  }

  function flushOpenGets(): void {
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      req.flush(bodyForGet(req.request.url));
    }
  }

  async function settleGets(): Promise<void> {
    for (let i = 0; i < 8; i++) {
      flushOpenGets();
      await new Promise((resolve) => setTimeout(resolve, 0));
      fixture.detectChanges();
    }
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function mount(activeTeamId?: string): Promise<void> {
    if (activeTeamId) localStorage.setItem(STORAGE_KEYS.activeTeamId, activeTeamId);
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await settleGets();
  }

  function host(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function memberRow(name: string): HTMLElement {
    const rows = host().querySelector('app-members-table')
      ? Array.from(host().querySelectorAll<HTMLElement>('app-members-table tr.member-row'))
      : Array.from(host().querySelectorAll<HTMLElement>('.members-list li'));
    const found = rows.find((row) =>
      row.tagName === 'TR'
        ? row.querySelector('.member-name')?.textContent?.trim() === name
        : row.querySelector('.member-info strong')?.textContent?.trim() === name
    );
    if (!found) throw new Error(`Linha não encontrada para ${name}`);
    return found;
  }

  function chargeButtons(scope: ParentNode = host()): HTMLButtonElement[] {
    return Array.from(scope.querySelectorAll<HTMLButtonElement>('button.charge-btn'));
  }

  function settleButtons(scope: ParentNode = host()): HTMLButtonElement[] {
    return Array.from(scope.querySelectorAll<HTMLButtonElement>('button[aria-label^="Dar baixa na mensalidade de"]'));
  }

  function confirmMoneyButton(): HTMLButtonElement {
    const btn = Array.from(
      host().querySelectorAll<HTMLButtonElement>('app-settle-confirm-modal [role="dialog"] button')
    ).find((b) => b.textContent?.trim() === 'Confirmar baixa');
    if (!btn) throw new Error('Botão Confirmar baixa não encontrado no modal');
    return btn;
  }

  async function tickAsync(): Promise<void> {
    for (let i = 0; i < 4; i++) {
      await new Promise((resolve) => setTimeout(resolve, 0));
      fixture.detectChanges();
    }
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('cena central: presidente em teamA e membro em teamB só vê cobrança nos PENDING de teamA com valor/data exatos e sem telefone', async () => {
    const teamA = makeTeam({ id: 'team-a', role: 'presidente', paymentFrequency: 'diaria' });
    const teamB = makeTeam({ id: 'team-b', role: 'membro', paymentFrequency: 'diaria' });
    teams = [teamA, teamB];
    const gameA: GameSummaryItem = { id: 'game-a', startsAt: '2027-01-15T12:00:00.000Z', venueName: 'Arena A', rentAmountCents: 20000, confirmedCount: 4 };
    const gameB: GameSummaryItem = { id: 'game-b', startsAt: '2027-01-16T12:00:00.000Z', venueName: 'Arena B', rentAmountCents: 20000, confirmedCount: 4 };
    dataByTeam['team-a'] = {
      games: [gameA],
      members: [member('member-1', 'Ana'), member('member-2', 'Bia'), member('member-3', 'Caio'), member('member-4', 'Duda')],
      charges: [
        { id: 'c1', userId: 'member-1', amountCents: 2223, status: 'PENDING' },
        { id: 'c2', userId: 'member-2', amountCents: 2222, status: 'PENDING' },
        { id: 'c3', userId: 'member-3', amountCents: 2222, status: 'PAID' }
      ]
    };
    dataByTeam['team-b'] = {
      games: [gameB],
      members: [member('member-1', 'Ana'), member('member-2', 'Bia')],
      charges: [
        { id: 'cb1', userId: 'member-1', amountCents: 5000, status: 'PENDING' },
        { id: 'cb2', userId: 'member-2', amountCents: 5000, status: 'PENDING' }
      ]
    };

    await mount('team-a');
    const context = TestBed.inject(TeamContext);
    expect(context.activeTeamId()).toBe('team-a');
    expect(context.activeRole()).toBe('presidente');
    expect(chargeButtons()).toHaveLength(2);
    expect(chargeButtons(memberRow('Ana'))).toHaveLength(1);
    expect(chargeButtons(memberRow('Bia'))).toHaveLength(1);
    expect(chargeButtons(memberRow('Caio'))).toHaveLength(0);
    expect(chargeButtons(memberRow('Duda'))).toHaveLength(0);
    expect(memberRow('Ana').querySelector('.copy-charge-btn')).not.toBeNull();

    chargeButtons(memberRow('Ana'))[0].click();
    expect(openSpy).toHaveBeenCalledTimes(1);
    const [url, target, features] = openSpy.mock.calls[0] as [string, string, string];
    expect(url.startsWith('https://wa.me/?text=')).toBe(true);
    expect(target).toBe('_blank');
    expect(features).toBe('noopener');
    const expectedMessage = `Olá, Ana! Sua cota da quadra (${formatDateBr(gameA.startsAt)}) é de R$ 22,23. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!`;
    expect(expectedMessage).toBe('Olá, Ana! Sua cota da quadra (15/01/2027) é de R$ 22,23. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!');
    expect(url).toBe(`https://wa.me/?text=${encodeURIComponent(expectedMessage)}`);
    expect(decodeURIComponent(url.slice('https://wa.me/?text='.length))).toBe(expectedMessage);

    context.selectTeam('team-b');
    await settleGets();
    expect(context.activeRole()).toBe('membro');
    expect(host().textContent).toContain('Bia');
    expect(chargeButtons()).toHaveLength(0);

    context.selectTeam('team-a');
    await settleGets();
    expect(context.activeRole()).toBe('presidente');
    expect(chargeButtons()).toHaveLength(2);
  });

  it('VOID também não exibe botão de cobrança no diário', async () => {
    teams = [makeTeam({ id: 'team-a', role: 'tesoureira' })];
    dataByTeam['team-a'] = {
      games: [{ id: 'game-a', startsAt: '2027-01-15T12:00:00.000Z', venueName: 'Arena', rentAmountCents: 5000, confirmedCount: 2 }],
      members: [member('u1', 'Ana'), member('u2', 'Bia')],
      charges: [
        { id: 'c1', userId: 'u1', amountCents: 2500, status: 'VOID' },
        { id: 'c2', userId: 'u2', amountCents: 2500, status: 'PENDING' }
      ]
    };
    await mount('team-a');
    expect(chargeButtons()).toHaveLength(1);
    expect(chargeButtons(memberRow('Ana'))).toHaveLength(0);
    expect(chargeButtons(memberRow('Bia'))).toHaveLength(1);
    expect(memberRow('Ana').textContent).toContain('Estornado');
  });

  it('modo mensal: presidente e tesoureira veem ambos; membro não vê nenhum; respeita dueDate e paginação', async () => {
    teams = [
      makeTeam({ id: 'team-p', name: 'Racha Pres', role: 'presidente', paymentFrequency: 'mensal' }),
      makeTeam({ id: 'team-t', name: 'Racha Tes', role: 'tesoureira', paymentFrequency: 'mensal' }),
      makeTeam({ id: 'team-m', name: 'Racha Mem', role: 'membro', paymentFrequency: 'mensal' })
    ];
    const fourFees = [
      fee('u1', 'Paulo', 10000, 'PAID'),
      fee('u2', 'Rita', 10000, 'PENDING'),
      fee('u3', 'Sara', 10001, 'PENDING'),
      fee('u4', 'Tadeu', 9999, 'PENDING')
    ];
    const monthlyFour = monthlyResponse(fourFees, {
      month: '2027-01',
      dueDay: 10,
      dueDate: '2027-01-10',
      monthlyTargetCents: 40000,
      baseAmountCents: 10000,
      paidCents: 10000,
      remainingCents: 30000
    });
    dataByTeam['team-p'] = { games: [], charges: [], members: [], monthly: monthlyFour };
    dataByTeam['team-t'] = { games: [], charges: [], members: [], monthly: monthlyFour };
    dataByTeam['team-m'] = { games: [], charges: [], members: [], monthly: monthlyFour };

    await mount('team-p');
    expect(TestBed.inject(TeamContext).activeRole()).toBe('presidente');
    expect(chargeButtons()).toHaveLength(3);
    expect(settleButtons()).toHaveLength(3);
    expect(chargeButtons(memberRow('Paulo'))).toHaveLength(0);

    chargeButtons(memberRow('Sara'))[0].click();
    expect(openSpy).toHaveBeenCalledTimes(1);
    const url = openSpy.mock.calls[0][0] as string;
    const msg = decodeURIComponent(url.slice('https://wa.me/?text='.length));
    expect(msg).toBe('Olá, Sara! Sua cota da quadra (10/01/2027) é de R$ 100,01. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!');

    TestBed.inject(TeamContext).selectTeam('team-t');
    await settleGets();
    expect(TestBed.inject(TeamContext).activeRole()).toBe('tesoureira');
    expect(chargeButtons()).toHaveLength(3);
    expect(settleButtons()).toHaveLength(3);

    TestBed.inject(TeamContext).selectTeam('team-m');
    await settleGets();
    expect(TestBed.inject(TeamContext).activeRole()).toBe('membro');
    expect(chargeButtons()).toHaveLength(0);
    expect(settleButtons()).toHaveLength(0);

    const twelvePending = Array.from({ length: 12 }, (_, i) =>
      fee(`up-${i + 1}`, `Devedor ${i + 1}`, 10000, 'PENDING')
    );
    dataByTeam['team-t'].monthly = monthlyResponse(twelvePending);
    TestBed.inject(TeamContext).selectTeam('team-t');
    await settleGets();
    expect(host().querySelector('app-members-table')).not.toBeNull();
    expect(chargeButtons()).toHaveLength(10);
    expect(settleButtons()).toHaveLength(10);
    expect(host().querySelector('button[aria-label="Dar baixa na mensalidade de Devedor 11"]')).toBeNull();

    const loadMoreBtn = host().querySelector<HTMLButtonElement>('[data-testid="load-more-members"]')!;
    expect(loadMoreBtn).not.toBeNull();
    loadMoreBtn.click();
    fixture.detectChanges();
    expect(chargeButtons()).toHaveLength(12);
    expect(settleButtons()).toHaveLength(12);
    expect(settleButtons()[10].getAttribute('aria-label')).toBe('Dar baixa na mensalidade de Devedor 11');
  });

  it('baixa mensal: bloqueia duplo clique, envia month do resumo, só reflete Pago após GET recarregado e reabilita botões', async () => {
    teams = [makeTeam({ id: 'team-t', role: 'tesoureira', paymentFrequency: 'mensal' })];
    const initialFees = [fee('user-ana', 'Ana', 10000, 'PENDING'), fee('user-bia', 'Bia', 10000, 'PENDING'), fee('user-caio', 'Caio', 10000, 'PAID')];
    dataByTeam['team-t'] = {
      games: [],
      charges: [],
      members: [],
      monthly: monthlyResponse(initialFees, { month: '2027-01', remainingCents: 20000, paidCents: 10000 })
    };

    await mount('team-t');
    const anaSettle = settleButtons(memberRow('Ana'))[0];
    expect(anaSettle.getAttribute('title')).toBe('Dar baixa');
    expect(anaSettle.getAttribute('type')).toBe('button');
    expect(anaSettle.getAttribute('aria-label')).toBe('Dar baixa na mensalidade de Ana');
    anaSettle.click();
    fixture.detectChanges();

    const confirmBtn = confirmMoneyButton();
    confirmBtn.click();
    fixture.detectChanges();
    expect(confirmMoneyButton().disabled).toBe(true);
    expect(settleButtons(memberRow('Ana'))[0].disabled).toBe(true);
    confirmMoneyButton().click();
    void fixture.componentInstance.settleMonthly('user-ana');
    void fixture.componentInstance.settleMonthly('user-bia');

    const posts = httpMock.match((r) => r.method === 'POST');
    expect(posts).toHaveLength(1);
    expect(posts[0].request.url).toBe('/api/teams/team-t/monthly-fees/user-ana/settle');
    expect(posts[0].request.body).toEqual({ month: '2027-01' });
    expect(posts[0].request.headers.get('Authorization')).toBe('Bearer jwt-token');
    posts[0].flush({ userId: 'user-ana', month: '2027-01', amountCents: 10000, status: 'PAID', paidAt: '2027-01-08T12:00:00Z' });

    let reloadGets: TestRequest[] = [];
    for (let i = 0; i < 20; i++) {
      reloadGets = httpMock.match((r) => r.method === 'GET' && r.url.includes('/monthly-fees'));
      if (reloadGets.length > 0) break;
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    expect(reloadGets).toHaveLength(1);
    fixture.detectChanges();
    expect(memberRow('Ana').querySelector('.status-badge')?.textContent?.trim()).toBe('Pendente');
    expect(host().querySelector('.remaining-value')?.textContent).toContain(formatBrlCents(20000));

    const paidFees = [
      fee('user-ana', 'Ana', 10000, 'PAID'),
      fee('user-bia', 'Bia', 10000, 'PENDING'),
      fee('user-caio', 'Caio', 10000, 'PAID')
    ];
    reloadGets[0].flush(monthlyResponse(paidFees, { month: '2027-01', remainingCents: 10000, paidCents: 20000 }));
    await tickAsync();

    expect(memberRow('Ana').querySelector('.status-badge')?.textContent?.trim()).toBe('Pago');
    expect(host().querySelector('.remaining-value')?.textContent).toContain(formatBrlCents(10000));
    expect(settleButtons(memberRow('Ana'))).toHaveLength(0);
    expect(chargeButtons(memberRow('Ana'))).toHaveLength(0);
    expect(settleButtons(memberRow('Bia'))[0].disabled).toBe(false);
    expect(fixture.componentInstance.settlingUserId()).toBeNull();
  });

  it('erro 403 na baixa exibe role="alert" com mensagem da API, reabilita botão e mantém Pendente', async () => {
    teams = [makeTeam({ id: 'team-t', role: 'tesoureira', paymentFrequency: 'mensal' })];
    dataByTeam['team-t'] = {
      games: [],
      charges: [],
      members: [],
      monthly: monthlyResponse([fee('user-ana', 'Ana', 10000, 'PENDING')])
    };
    await mount('team-t');

    settleButtons()[0].click();
    fixture.detectChanges();
    confirmMoneyButton().click();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.includes('/settle'));
    post.flush(
      { error: { code: 'FORBIDDEN_ROLE', message: 'Somente a tesoureira pode executar esta ação.' } },
      { status: 403, statusText: 'Forbidden' }
    );
    await tickAsync();
    flushOpenGets();
    await fixture.whenStable();
    fixture.detectChanges();

    const alert = host().querySelector('.members-block [role="alert"]');
    expect(alert?.textContent?.trim()).toBe('Somente a tesoureira pode executar esta ação.');
    expect(settleButtons()[0].disabled).toBe(false);
    expect(memberRow('Ana').querySelector('.status-badge')?.textContent?.trim()).toBe('Pendente');
  });

  it('erro 500 na baixa exibe role="alert" com fallback, reabilita botão e mantém Pendente', async () => {
    teams = [makeTeam({ id: 'team-t', role: 'tesoureira', paymentFrequency: 'mensal' })];
    dataByTeam['team-t'] = {
      games: [],
      charges: [],
      members: [],
      monthly: monthlyResponse([fee('user-ana', 'Ana', 10000, 'PENDING')])
    };
    await mount('team-t');

    settleButtons()[0].click();
    fixture.detectChanges();
    confirmMoneyButton().click();
    httpMock.expectOne((r) => r.method === 'POST' && r.url.includes('/settle')).flush(
      {},
      { status: 500, statusText: 'Internal Server Error' }
    );
    await tickAsync();
    flushOpenGets();
    await fixture.whenStable();
    fixture.detectChanges();

    const alert = host().querySelector('.members-block [role="alert"]');
    expect(alert?.textContent?.trim()).toBe('Não foi possível dar baixa. Tente novamente.');
    expect(settleButtons()[0].disabled).toBe(false);
    expect(memberRow('Ana').querySelector('.status-badge')?.textContent?.trim()).toBe('Pendente');
  });

  it('privacidade ponta a ponta: DOM sem e-mail/telefone e URL wa.me apenas com text', async () => {
    teams = [makeTeam({ id: 'team-a', role: 'presidente' })];
    dataByTeam['team-a'] = {
      games: [{ id: 'game-a', startsAt: '2027-01-15T12:00:00.000Z', venueName: 'Arena', rentAmountCents: 5000, confirmedCount: 1 }],
      members: [member('u1', 'Ana')],
      charges: [{ id: 'c1', userId: 'u1', amountCents: 5000, status: 'PENDING' }]
    };
    await mount('team-a');
    const text = host().textContent ?? '';
    expect(text).not.toContain('@');
    expect(text).not.toMatch(/\(\d{2}\)\s?\d{4,5}/);

    chargeButtons()[0].click();
    const url = openSpy.mock.calls[0][0] as string;
    const expected = 'Olá, Ana! Sua cota da quadra (15/01/2027) é de R$ 50,00. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!';
    expect(url).toBe('https://wa.me/?text=' + encodeURIComponent(expected));
    expect(new URL(url).searchParams.size).toBe(1);
  });
});
