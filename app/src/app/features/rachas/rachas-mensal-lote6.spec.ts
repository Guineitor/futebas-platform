import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { Role, Team } from '../../core/team/team.model';
import { Rachas } from './rachas';
import { formatBrlCents } from './summary/summary-calc';
import { GameChargeItem, GameSummaryItem, MonthlyFeeSummaryItem, MonthlyFeesSummaryResponse } from './summary/summary.model';
import { VenueMonthlyAccount } from './venue-summary/venue-summary.model';

function makeTeam(overrides: Partial<Team> = {}): Team {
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
    paymentFrequency: 'mensal',
    ...overrides
  };
}

function fee(overrides: Partial<MonthlyFeeSummaryItem> = {}): MonthlyFeeSummaryItem {
  return {
    userId: 'user-1',
    name: 'Ana',
    role: 'membro',
    amountCents: 15000,
    status: 'PENDING',
    paidAt: null,
    ...overrides
  };
}

function externalFee(externalId: string, name: string, status: 'PENDING' | 'PAID'): MonthlyFeeSummaryItem {
  return {
    userId: null,
    externalId,
    isExternal: true,
    name,
    role: null,
    amountCents: 15000,
    status,
    paidAt: status === 'PAID' ? '2027-01-05T10:00:00Z' : null
  } as unknown as MonthlyFeeSummaryItem;
}

function monthlyResponse(fees: MonthlyFeeSummaryItem[]): MonthlyFeesSummaryResponse {
  const paidCents = fees.filter((item) => item.status === 'PAID').reduce((sum, item) => sum + item.amountCents, 0);
  return {
    month: '2027-01',
    paymentFrequency: 'mensal',
    dueDay: 10,
    dueDate: '2027-01-10',
    monthlyTargetCents: fees.length * 15000,
    baseAmountCents: 15000,
    paidCents,
    remainingCents: fees.length * 15000 - paidCents,
    fees
  };
}

function venueAccount(overrides: Partial<VenueMonthlyAccount> = {}): VenueMonthlyAccount {
  return {
    id: 'va-1',
    teamId: 'team-a',
    referenceMonth: '2027-01',
    amountCents: 45000,
    dueDate: '2027-01-10',
    status: 'PENDING',
    paidAt: null,
    isOverdue: false,
    ...overrides
  };
}

interface MountConfig {
  team: Team;
  monthly: MonthlyFeesSummaryResponse;
  venueHighlight?: VenueMonthlyAccount | null;
  games?: GameSummaryItem[];
  charges?: GameChargeItem[];
  members?: { userId: string; name: string; role: Role }[];
}

describe('Rachas — Home mensal Lote 6 (FUT-50)', () => {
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
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      if (req.cancelled) continue;
      if (req.request.url.endsWith('/venue-accounts')) {
        req.flush({ accounts: [], highlight: null, overdueCount: 0 });
      } else if (req.request.url.includes('/payment-tasks')) {
        req.flush({ items: [] });
      }
    }
    httpMock.verify();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  function host(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function flushKnownGets(config: MountConfig): void {
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      const url = req.request.url;
      if (url.endsWith('/api/teams')) req.flush({ teams: [config.team] });
      else if (url.endsWith('/venue-accounts')) {
        const highlight = config.venueHighlight ?? null;
        req.flush({ accounts: highlight ? [highlight] : [], highlight, overdueCount: 0 });
      } else if (url.endsWith('/monthly-fees')) req.flush(config.monthly);
      else if (url.endsWith('/members')) req.flush({ members: config.members ?? [] });
      else if (url.endsWith('/externals')) req.flush({ externals: [] });
      else if (url.includes('/payment-tasks')) req.flush({ items: [] });
      else if (url.includes('/charges')) {
        req.flush({
          gameId: config.games?.[0]?.id ?? 'game-1',
          rentAmountCents: config.games?.[0]?.rentAmountCents ?? 20000,
          charges: config.charges ?? []
        });
      } else if (url.endsWith('/games')) req.flush({ games: config.games ?? [] });
    }
  }

  async function pump(config: MountConfig, rounds = 6): Promise<void> {
    for (let i = 0; i < rounds; i++) {
      flushKnownGets(config);
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function mount(config: MountConfig): Promise<void> {
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(config);
  }

  function rowByName(name: string): HTMLElement {
    const row = Array.from(host().querySelectorAll<HTMLElement>('.members-list li'))
      .find((item) => item.querySelector('.member-name-row strong')?.textContent?.trim() === name);
    if (!row) throw new Error(`Linha não encontrada: ${name}`);
    return row;
  }

  function allRowMoneyButtons(): HTMLButtonElement[] {
    return Array.from(host().querySelectorAll<HTMLButtonElement>('.settle-monthly-btn, .reverse-monthly-btn'));
  }

  async function waitForReloadGet(): Promise<TestRequest> {
    for (let i = 0; i < 20; i++) {
      const found = httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/monthly-fees'));
      if (found.length > 0) return found[0];
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    throw new Error('GET /monthly-fees de recarga não disparado');
  }

  function flushTasksGets(): void {
    for (const req of httpMock.match((r) => r.method === 'GET' && r.url.includes('/payment-tasks'))) {
      if (!req.cancelled) req.flush({ items: [] });
    }
  }

  it('mensal oculta .per-member-card, monta app-venue-summary e expõe configuração da quadra para presidente', async () => {
    const highlight = venueAccount();
    await mount({
      team: makeTeam({ role: 'presidente', paymentFrequency: 'mensal' }),
      monthly: monthlyResponse([fee(), fee({ userId: 'user-2', name: 'Bia' })]),
      venueHighlight: highlight
    });

    expect(host().querySelector('.per-member-card')).toBeNull();
    expect(host().textContent).not.toContain('Valor por membro');
    const venue = host().querySelector('app-venue-summary');
    expect(venue).not.toBeNull();
    expect(venue?.textContent).toContain('Mensalidade da quadra');
    expect(venue?.textContent).toContain('10/01/2027');
    expect(host().querySelector('.remaining-card')).toBeTruthy();

    const detail = host().querySelector('app-racha-detail');
    expect(detail).not.toBeNull();
    detail?.querySelector<HTMLButtonElement>('.detail-toggle')?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(host().querySelector('app-racha-detail app-team-config-panel .edit-config-btn')?.textContent?.trim())
      .toBe('Editar configurações');
    flushKnownGets({
      team: makeTeam(),
      monthly: monthlyResponse([]),
      venueHighlight: highlight
    });
  });

  it('diária mantém .per-member-card com rateio diário e não monta nem busca app-venue-summary', async () => {
    const game: GameSummaryItem = {
      id: 'game-1',
      startsAt: '2027-01-15T20:00:00-03:00',
      venueName: 'Arena Central',
      rentAmountCents: 20000,
      confirmedCount: 4
    };
    const charges: GameChargeItem[] = [
      { id: 'c1', userId: 'user-1', amountCents: 5000, status: 'PENDING' },
      { id: 'c2', userId: 'user-2', amountCents: 5000, status: 'PENDING' },
      { id: 'c3', userId: 'user-3', amountCents: 5000, status: 'PENDING' },
      { id: 'c4', userId: 'user-4', amountCents: 5000, status: 'PENDING' }
    ];
    await mount({
      team: makeTeam({ paymentFrequency: 'diaria' }),
      monthly: monthlyResponse([]),
      games: [game],
      charges,
      members: [
        { userId: 'user-1', name: 'Ana', role: 'presidente' },
        { userId: 'user-2', name: 'Bia', role: 'membro' }
      ]
    });

    const perMember = host().querySelector('.per-member-card');
    expect(perMember).not.toBeNull();
    expect(perMember?.textContent).toContain('Valor por membro');
    expect(perMember?.querySelector('.value-amount')?.textContent?.trim()).toBe(formatBrlCents(5000));
    expect(host().querySelector('app-venue-summary')).toBeNull();
    expect(host().textContent).toContain('Data do próximo jogo');
    httpMock.expectNone((r) => r.url.endsWith('/venue-accounts'));
  });

  for (const role of ['presidente', 'tesoureira'] as const) {
    it(`exibe Dar baixa em PENDING e Estornar só em PAID com valor fixo igual para ${role} (membro e externo)`, async () => {
      await mount({
        team: makeTeam({ role }),
        monthly: monthlyResponse([
          fee({ userId: 'user-1', name: 'Ana', status: 'PENDING' }),
          externalFee('ext-1', 'Externo Pendente', 'PENDING'),
          fee({ userId: 'user-2', name: 'Bia', status: 'PAID', paidAt: '2027-01-05T10:00:00Z' }),
          externalFee('ext-2', 'Externo Pago', 'PAID')
        ])
      });

      expect(rowByName('Ana').querySelector('.settle-monthly-btn')?.textContent?.trim()).toBe('Dar baixa');
      expect(rowByName('Externo Pendente').querySelector('.settle-monthly-btn')?.textContent?.trim()).toBe('Dar baixa');
      expect(rowByName('Ana').querySelector('.reverse-monthly-btn')).toBeNull();
      expect(rowByName('Externo Pendente').querySelector('.reverse-monthly-btn')).toBeNull();

      expect(rowByName('Bia').querySelector('.reverse-monthly-btn')?.textContent?.trim()).toBe('Estornar');
      expect(rowByName('Externo Pago').querySelector('.reverse-monthly-btn')?.textContent?.trim()).toBe('Estornar');
      expect(rowByName('Bia').querySelector('.settle-monthly-btn')).toBeNull();
      expect(rowByName('Externo Pago').querySelector('.settle-monthly-btn')).toBeNull();

      for (const name of ['Ana', 'Externo Pendente', 'Bia', 'Externo Pago']) {
        expect(rowByName(name).querySelector('.member-amount')?.textContent?.trim()).toBe(formatBrlCents(15000));
      }
    });
  }

  it('membro comum não vê Dar baixa nem Estornar no mensal', async () => {
    await mount({
      team: makeTeam({ role: 'membro' }),
      monthly: monthlyResponse([
        fee({ userId: 'user-1', name: 'Ana', status: 'PENDING' }),
        fee({ userId: 'user-2', name: 'Bia', status: 'PAID' })
      ])
    });
    expect(host().querySelectorAll('.settle-monthly-btn')).toHaveLength(0);
    expect(host().querySelectorAll('.reverse-monthly-btn')).toHaveLength(0);
  });

  it('Estornar de membro chama /reverse, mantém todos os botões travados até GET de recarga concluir e volta Dar baixa', async () => {
    const initialFees = [fee({ userId: 'user-ana', name: 'Ana', status: 'PAID' }), fee({ userId: 'user-bia', name: 'Bia', status: 'PENDING' })];
    const config: MountConfig = { team: makeTeam({ role: 'tesoureira' }), monthly: monthlyResponse(initialFees) };
    await mount(config);

    const reverseBtn = rowByName('Ana').querySelector<HTMLButtonElement>('.reverse-monthly-btn')!;
    expect(reverseBtn.getAttribute('aria-label')).toBe('Estornar mensalidade de Ana');
    reverseBtn.click();
    fixture.detectChanges();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url === '/api/teams/team-a/monthly-fees/user-ana/reverse');
    expect(post.request.body).toEqual({ month: '2027-01' });
    post.flush({ userId: 'user-ana', externalId: null, isExternal: false, month: '2027-01', amountCents: 15000, status: 'PENDING', paidAt: null });

    const reloadGet = await waitForReloadGet();
    fixture.detectChanges();
    const lockedButtons = allRowMoneyButtons();
    expect(lockedButtons.length).toBeGreaterThanOrEqual(2);
    expect(lockedButtons.every((btn) => btn.disabled)).toBe(true);
    expect(fixture.componentInstance.settlingUserId()).not.toBeNull();

    const updated = monthlyResponse([
      fee({ userId: 'user-ana', name: 'Ana', status: 'PENDING' }),
      fee({ userId: 'user-bia', name: 'Bia', status: 'PENDING' })
    ]);
    config.monthly = updated;
    reloadGet.flush(updated);
    flushTasksGets();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(fixture.componentInstance.settlingUserId()).toBeNull();
    expect(rowByName('Ana').querySelector('.settle-monthly-btn')?.textContent?.trim()).toBe('Dar baixa');
    expect(rowByName('Ana').querySelector('.reverse-monthly-btn')).toBeNull();
    expect(allRowMoneyButtons().every((btn) => !btn.disabled)).toBe(true);
  });

  it('Estornar de externo chama rota externals/{externalId}/reverse e recarrega mensalidades', async () => {
    const config: MountConfig = {
      team: makeTeam({ role: 'presidente' }),
      monthly: monthlyResponse([externalFee('ext-9', 'Externo Nove', 'PAID'), fee({ userId: 'user-bia', name: 'Bia', status: 'PENDING' })])
    };
    await mount(config);

    rowByName('Externo Nove').querySelector<HTMLButtonElement>('.reverse-monthly-btn')!.click();
    fixture.detectChanges();

    const post = httpMock.expectOne(
      (r) => r.method === 'POST' && r.url === '/api/teams/team-a/monthly-fees/externals/ext-9/reverse'
    );
    expect(post.request.body).toEqual({ month: '2027-01' });
    post.flush({ userId: null, externalId: 'ext-9', isExternal: true, month: '2027-01', amountCents: 15000, status: 'PENDING', paidAt: null });

    const reloadGet = await waitForReloadGet();
    const updated = monthlyResponse([externalFee('ext-9', 'Externo Nove', 'PENDING'), fee({ userId: 'user-bia', name: 'Bia', status: 'PENDING' })]);
    config.monthly = updated;
    reloadGet.flush(updated);
    flushTasksGets();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(rowByName('Externo Nove').querySelector('.settle-monthly-btn')?.textContent?.trim()).toBe('Dar baixa');
    expect(rowByName('Externo Nove').querySelector('.reverse-monthly-btn')).toBeNull();
  });

  it('erros 403 e 409 no Estornar exibem mensagem clara em role="alert" e liberam botões', async () => {
    const config: MountConfig = {
      team: makeTeam({ role: 'presidente' }),
      monthly: monthlyResponse([fee({ userId: 'user-ana', name: 'Ana', status: 'PAID' })])
    };
    await mount(config);

    for (const [status, expected] of [
      [403, 'Sem permissão para estornar mensalidade.'],
      [409, 'Não foi possível estornar: verifique se a mensalidade está paga ou já foi estornada.']
    ] as const) {
      rowByName('Ana').querySelector<HTMLButtonElement>('.reverse-monthly-btn')!.click();
      fixture.detectChanges();
      httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/monthly-fees/user-ana/reverse'))
        .flush({ error: { message: 'erro' } }, { status, statusText: 'Error' });
      await fixture.whenStable();
      fixture.detectChanges();

      expect(host().querySelector('.members-block [role="alert"]')?.textContent?.trim()).toBe(expected);
      expect(host().querySelector<HTMLButtonElement>('.reverse-monthly-btn')?.disabled).toBe(false);
      expect(httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/monthly-fees'))).toHaveLength(0);
    }
  });

  it('racha com lockedAt exibe aviso somente leitura, oculta Dar baixa/Estornar/papel e mantém leitura', async () => {
    await mount({
      team: makeTeam({ role: 'presidente', lockedAt: '2026-12-20T12:00:00Z' }),
      monthly: monthlyResponse([
        fee({ userId: 'user-1', name: 'Ana', status: 'PENDING' }),
        fee({ userId: 'user-2', name: 'Bia', status: 'PAID' })
      ]),
      venueHighlight: venueAccount()
    });

    const note = host().querySelector('.locked-team-note');
    expect(note?.getAttribute('role')).toBe('status');
    expect(note?.textContent).toContain('Racha antigo — somente leitura. Os registros históricos estão preservados.');
    expect(host().querySelectorAll('.settle-monthly-btn')).toHaveLength(0);
    expect(host().querySelectorAll('.reverse-monthly-btn')).toHaveLength(0);
    expect(host().querySelector('.member-role-select')).toBeNull();
    expect(rowByName('Ana').textContent).toContain('Pendente');
    expect(rowByName('Bia').textContent).toContain('Pago');
    expect(host().textContent).toContain(formatBrlCents(15000));
  });

  it('onVenueAccountChanged recarrega summaryResource após Pagar racha no card da quadra', async () => {
    const config: MountConfig = {
      team: makeTeam({ role: 'presidente' }),
      monthly: monthlyResponse([fee({ userId: 'user-1', name: 'Ana', status: 'PENDING' })]),
      venueHighlight: venueAccount()
    };
    await mount(config);
    const beforeRemaining = host().querySelector('.remaining-value')?.textContent;

    host().querySelector<HTMLButtonElement>('app-venue-summary .btn-pay-venue')!.click();
    fixture.detectChanges();
    const post = httpMock.expectOne(
      (r) => r.method === 'POST' && r.url === '/api/teams/team-a/venue-accounts/va-1/settle'
    );
    post.flush({ account: venueAccount({ status: 'PAID', paidAt: '2027-01-08T10:00:00Z' }), overdueCount: 0 });

    const reloadGet = await waitForReloadGet();
    const updated = monthlyResponse([
      fee({ userId: 'user-1', name: 'Ana', status: 'PAID', paidAt: '2027-01-08T10:00:00Z' })
    ]);
    config.monthly = updated;
    reloadGet.flush(updated);
    flushTasksGets();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(host().querySelector('.remaining-value')?.textContent).not.toBe(beforeRemaining);
    expect(host().querySelector('.per-member-card')).toBeNull();
  });
});
