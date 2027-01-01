import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { By } from '@angular/platform-browser';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Role, Team } from '../../core/team/team.model';
import { ChargeButton } from './charge-button/charge-button';
import { RachaDetail } from './racha-detail/racha-detail';
import { Rachas } from './rachas';
import { formatDateBr } from './summary/summary-calc';
import {
  ExternalParticipantItem,
  GameChargeItem,
  GameSummaryItem,
  MonthlyFeeSummaryItem,
  MonthlyFeesSummaryResponse
} from './summary/summary.model';

interface RawMember {
  userId: string;
  name: string;
  role: Role;
}

interface TeamMock {
  games?: GameSummaryItem[];
  charges?: GameChargeItem[];
  members?: RawMember[];
  externals?: ExternalParticipantItem[];
  monthly?: MonthlyFeesSummaryResponse;
}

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
    paymentFrequency: 'diaria',
    ...overrides
  } as Team;
}

function makeGame(): GameSummaryItem {
  return {
    id: 'game-1',
    startsAt: '2027-01-15T20:00:00-03:00',
    venueName: 'Arena Central',
    rentAmountCents: 20000,
    confirmedCount: 4
  };
}

function memberFee(userId: string, name: string, amountCents: number, status: 'PENDING' | 'PAID'): MonthlyFeeSummaryItem {
  return { userId, name, role: 'membro', amountCents, status, paidAt: null };
}

function externalFee(externalId: string, name: string, amountCents: number, status: 'PENDING' | 'PAID'): MonthlyFeeSummaryItem {
  // O backend envia userId/role null para externos; mantemos MonthlyFeeSummaryItem compatível com literais antigos.
  return {
    userId: null,
    externalId,
    isExternal: true,
    name,
    role: null,
    amountCents,
    status,
    paidAt: status === 'PAID' ? '2027-01-05T10:00:00Z' : null
  } as unknown as MonthlyFeeSummaryItem;
}

function monthlyResponse(fees: MonthlyFeeSummaryItem[]): MonthlyFeesSummaryResponse {
  return {
    month: '2027-01',
    paymentFrequency: 'mensal',
    dueDay: 10,
    dueDate: '2027-01-10',
    monthlyTargetCents: fees.reduce((sum, f) => sum + f.amountCents, 0),
    baseAmountCents: 10000,
    paidCents: 0,
    remainingCents: 20000,
    fees
  };
}

describe('Rachas — integração com RachaDetail e externos fixos (FUT-34)', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Rachas>;
  let openSpy: ReturnType<typeof vi.spyOn>;
  let mocks: Record<string, TeamMock>;
  let getCounts: { externals: number; monthlyFees: number };

  beforeEach(() => {
    localStorage.clear();
    mocks = {};
    getCounts = { externals: 0, monthlyFees: 0 };
    openSpy = vi.spyOn(globalThis, 'open').mockImplementation(() => null);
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
    for (const req of httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/venue-accounts'))) {
      if (!req.cancelled) req.flush({ accounts: [], highlight: null, overdueCount: 0 });
    }
    httpMock.verify();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  function flushOpenGets(teams: Team[]): void {
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      const url = req.request.url;
      const teamId = url.match(/\/api\/teams\/([^/]+)/)?.[1] ?? '';
      const data = mocks[teamId] ?? {};
      if (url.endsWith('/api/teams')) {
        req.flush({ teams });
      } else if (url.endsWith('/monthly-fees')) {
        getCounts.monthlyFees++;
        req.flush(data.monthly ?? monthlyResponse([]));
      } else if (url.endsWith('/externals')) {
        getCounts.externals++;
        req.flush({ externals: data.externals ?? [] });
      } else if (url.endsWith('/venue-accounts')) {
        req.flush({ accounts: [], highlight: null, overdueCount: 0 });
      } else if (url.includes('/games/') && url.endsWith('/charges')) {
        req.flush({ gameId: 'game-1', rentAmountCents: 20000, charges: data.charges ?? [] });
      } else if (url.endsWith('/games')) {
        req.flush({ games: data.games ?? [] });
      } else if (url.endsWith('/members')) {
        req.flush({ members: data.members ?? [] });
      } else {
        req.flush({});
      }
    }
  }

  async function settle(teams: Team[]): Promise<void> {
    for (let i = 0; i < 10; i++) {
      flushOpenGets(teams);
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    flushOpenGets(teams);
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function mount(teams: Team[]): Promise<void> {
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await settle(teams);
  }

  function host(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function rowByName(name: string): HTMLElement {
    const isTable = Boolean(host().querySelector('app-members-table'));
    const rows = isTable
      ? Array.from(host().querySelectorAll<HTMLElement>('app-members-table tr.member-row'))
      : Array.from(host().querySelectorAll<HTMLElement>('.members-list li'));
    const found = rows.find((row) =>
      isTable
        ? row.querySelector('.member-name')?.textContent?.trim() === name
        : row.querySelector('.member-info strong')?.textContent?.trim() === name
    );
    if (!found) throw new Error(`Linha não encontrada: ${name}`);
    return found;
  }

  function chargeComponent(name: string): ChargeButton | undefined {
    const target = rowByName(name);
    const debug = fixture.debugElement
      .queryAll(By.directive(ChargeButton))
      .find((node) => {
        const el = node.nativeElement as HTMLElement;
        return el.closest('li') === target || el.closest('tr') === target;
      });
    return debug?.componentInstance as ChargeButton | undefined;
  }

  it('não renderiza app-racha-detail quando usuária está em 0 rachas', async () => {
    await mount([]);
    expect(host().querySelector('app-racha-detail')).toBeNull();
  });

  it('renderiza app-racha-detail com racha ativo abaixo do resumo e acima da lista de membros', async () => {
    mocks['team-a'] = { games: [], members: [{ userId: 'u1', name: 'Ana', role: 'membro' }] };
    await mount([makeTeam()]);

    const detail = host().querySelector('app-racha-detail');
    const summaryGrid = host().querySelector('.summary-grid');
    const membersList = host().querySelector('.members-list');
    expect(detail).not.toBeNull();
    expect(summaryGrid && detail && (summaryGrid.compareDocumentPosition(detail) & Node.DOCUMENT_POSITION_FOLLOWING)).toBeTruthy();
    expect(detail && membersList && (detail.compareDocumentPosition(membersList) & Node.DOCUMENT_POSITION_FOLLOWING)).toBeTruthy();
  });

  it('canEditBall segue activeRole do racha ativo e matriz presidente em A / membro em B', async () => {
    const teamA = makeTeam({ id: 'team-a', role: 'presidente' });
    const teamB = makeTeam({ id: 'team-b', role: 'membro' });
    const teamC = makeTeam({ id: 'team-c', role: 'tesoureira' });
    const teams = [teamA, teamB, teamC];
    for (const t of teams) mocks[t.id] = { games: [], members: [] };

    await mount(teams);
    const detailInput = () => fixture.debugElement.query(By.directive(RachaDetail)).componentInstance as RachaDetail;
    expect(detailInput().canEditBall()).toBe(true);
    expect(detailInput().team().id).toBe('team-a');

    TestBed.inject(TeamContext).selectTeam('team-b');
    await settle(teams);
    expect(detailInput().canEditBall()).toBe(false);
    expect(detailInput().team().id).toBe('team-b');

    TestBed.inject(TeamContext).selectTeam('team-c');
    await settle(teams);
    expect(detailInput().canEditBall()).toBe(true);
  });

  it('externalsChanged no diário recarrega os dados externos do pai', async () => {
    mocks['team-a'] = { games: [], members: [] };
    await mount([makeTeam()]);
    const detail = fixture.debugElement.query(By.directive(RachaDetail)).componentInstance as RachaDetail;
    const beforeDaily = getCounts.externals;
    detail.externalsChanged.emit();
    await settle([makeTeam()]);
    expect(getCounts.externals).toBeGreaterThan(beforeDaily);
  });

  it('externalsChanged no mensal recarrega monthly-fees', async () => {
    mocks['team-m'] = { monthly: monthlyResponse([memberFee('u1', 'Ana', 10000, 'PENDING')]) };
    const monthlyTeam = makeTeam({ id: 'team-m', paymentFrequency: 'mensal' });
    await mount([monthlyTeam]);
    const monthlyDetail = fixture.debugElement.query(By.directive(RachaDetail)).componentInstance as RachaDetail;
    const beforeMonthly = getCounts.monthlyFees;
    monthlyDetail.externalsChanged.emit();
    await settle([monthlyTeam]);
    expect(getCounts.monthlyFees).toBeGreaterThan(beforeMonthly);
  });

  it('modo diário lista externos ativos com badge Externo, sem e-mail/telefone e sem misturar inativos', async () => {
    mocks['team-a'] = {
      games: [],
      members: [{ userId: 'u1', name: 'Ana', role: 'presidente' }],
      externals: [
        { id: 'ext-z', nickname: 'Zé da Bola', active: true },
        { id: 'ext-b', nickname: 'Beta', active: true },
        { id: 'ext-off', nickname: 'Inativo Sumido', active: false }
      ]
    };
    await mount([makeTeam()]);

    const text = host().textContent ?? '';
    expect(text).toContain('Zé da Bola');
    expect(text).toContain('Beta');
    expect(text).not.toContain('Inativo Sumido');
    expect(rowByName('Zé da Bola').querySelector('.role-badge')?.textContent?.trim()).toBe('Externo');
    expect(rowByName('Zé da Bola').textContent).not.toContain('@');
    expect(rowByName('Zé da Bola').textContent).not.toMatch(/\d{2}\s?\d{4,5}-?\d{4}/);
  });

  it('ícone de convite aparece só em linha externa e abre wa.me/?text= com mensagem fixa, código e nome do racha', async () => {
    mocks['team-a'] = {
      games: [],
      members: [{ userId: 'u1', name: 'Ana', role: 'membro' }],
      externals: [{ id: 'ext-1', nickname: 'Zé', active: true }]
    };
    await mount([makeTeam()]);

    expect(rowByName('Ana').querySelector('.invite-external-btn')).toBeNull();
    const inviteBtn = rowByName('Zé').querySelector<HTMLButtonElement>('.invite-external-btn');
    expect(inviteBtn).not.toBeNull();
    expect(inviteBtn?.type).toBe('button');
    expect(inviteBtn?.querySelector('svg')).not.toBeNull();

    inviteBtn?.click();
    expect(openSpy).toHaveBeenCalledTimes(1);
    const [url, target, features] = openSpy.mock.calls[0] as [string, string, string];
    expect(url.startsWith('https://wa.me/?text=')).toBe(true);
    expect(url).not.toMatch(/^https:\/\/wa\.me\/\d/);
    expect(target).toBe('_blank');
    expect(features).toBe('noopener');
    const message = decodeURIComponent(url.slice('https://wa.me/?text='.length));
    expect(message).toContain('Racha Âncora');
    expect(message).toContain('ANCHOR9');
  });

  it('cobrança diária de externo casa userId nulo + displayName normalizado com valor exato; PAID e sem charge não cobram', async () => {
    const game = makeGame();
    mocks['team-a'] = {
      games: [game],
      members: [{ userId: 'u1', name: 'Ana', role: 'membro' }],
      externals: [
        { id: 'ext-ze', nickname: 'Zé', active: true },
        { id: 'ext-bia', nickname: 'Bia', active: true },
        { id: 'ext-caio', nickname: 'Caio', active: true }
      ],
      charges: [
        { id: 'c-mem', userId: 'u1', displayName: 'Ana', amountCents: 20000, status: 'PENDING' },
        { id: 'c-ext-ze', userId: null, displayName: ' zé ', amountCents: 3333, status: 'PENDING' },
        { id: 'c-ext-bia', userId: null, displayName: 'Bia', amountCents: 4444, status: 'PAID' }
      ]
    };
    await mount([makeTeam()]);

    const zeCharge = chargeComponent('Zé');
    expect(zeCharge).toBeDefined();
    expect(zeCharge?.amountCents()).toBe(3333);
    expect(zeCharge?.referenceDate()).toBe(formatDateBr(game.startsAt));
    expect(rowByName('Zé').textContent).toContain('Pendente');

    expect(chargeComponent('Bia')).toBeUndefined();
    expect(rowByName('Bia').textContent).toContain('Pago');
    expect(chargeComponent('Caio')).toBeUndefined();
    expect(rowByName('Caio').querySelector('.status-badge')).toBeNull();
  });

  it('membro (papel) não vê cobrar em linha externa PENDING', async () => {
    mocks['team-a'] = {
      games: [makeGame()],
      members: [],
      externals: [{ id: 'ext-1', nickname: 'Zé', active: true }],
      charges: [{ id: 'c1', userId: null, displayName: 'Zé', amountCents: 3000, status: 'PENDING' }]
    };
    await mount([makeTeam({ role: 'membro' })]);
    expect(rowByName('Zé').querySelector('.status-badge')?.textContent?.trim()).toBe('Pendente');
    expect(chargeComponent('Zé')).toBeUndefined();
  });

  it('modo mensal usa fees com isExternal (sem buscar games/charges) e cobra amountCents exato do fee', async () => {
    const monthly = monthlyResponse([
      memberFee('u1', 'Ana', 10000, 'PAID'),
      externalFee('ext-10', 'Externo Caro', 12345, 'PENDING'),
      externalFee('ext-11', 'Externo Pago', 10000, 'PAID')
    ]);
    mocks['team-m'] = { monthly };
    await mount([makeTeam({ id: 'team-m', paymentFrequency: 'mensal', role: 'presidente' })]);

    expect(rowByName('Externo Caro').querySelector('.external-tag')?.textContent?.trim()).toBe('Externo');
    expect(chargeComponent('Externo Caro')?.amountCents()).toBe(12345);
    expect(chargeComponent('Externo Caro')?.referenceDate()).toBe('10/01/2027');
    expect(chargeComponent('Externo Pago')).toBeUndefined();
    expect(rowByName('Externo Caro').querySelector('button[aria-label="Dar baixa na mensalidade de Externo Caro"]')).not.toBeNull();
    expect(rowByName('Externo Pago').querySelector('button[aria-label^="Dar baixa"]')).toBeNull();
    httpMock.expectNone((r) => r.url.includes('/games') || r.url.includes('/charges'));
  });

  it('tesoureira dá baixa de externa PENDING via modal e rota de externos e não em externa PAID', async () => {
    const fees = [
      memberFee('u1', 'Ana', 10000, 'PENDING'),
      externalFee('ext-10', 'Externo Caro', 12345, 'PENDING'),
      externalFee('ext-11', 'Externo Pago', 10000, 'PAID')
    ];
    mocks['team-t'] = { monthly: monthlyResponse(fees) };
    await mount([makeTeam({ id: 'team-t', paymentFrequency: 'mensal', role: 'tesoureira' })]);

    const settleBtn = rowByName('Externo Caro').querySelector<HTMLButtonElement>(
      'button[aria-label="Dar baixa na mensalidade de Externo Caro"]'
    );
    expect(settleBtn).not.toBeNull();
    expect(rowByName('Externo Pago').querySelector('button[aria-label^="Dar baixa"]')).toBeNull();

    settleBtn!.click();
    fixture.detectChanges();
    const dialog = host().querySelector('app-settle-confirm-modal [role="dialog"]')!;
    Array.from(dialog.querySelectorAll('button')).find((b) => b.textContent?.trim() === 'Confirmar baixa')!.click();
    const post = httpMock.expectOne(
      (r) => r.method === 'POST' && r.url === '/api/teams/team-t/monthly-fees/externals/ext-10/settle'
    );
    expect(post.request.body).toEqual({ month: '2027-01' });
    post.flush({ externalId: 'ext-10', month: '2027-01', amountCents: 12345, status: 'PAID', paidAt: '2027-01-08T10:00:00Z' });
    mocks['team-t'].monthly = monthlyResponse([fees[0], externalFee('ext-10', 'Externo Caro', 12345, 'PAID'), fees[2]]);
    await settle([makeTeam({ id: 'team-t', paymentFrequency: 'mensal', role: 'tesoureira' })]);

    expect(fixture.componentInstance.settlingUserId()).toBeNull();
    expect(rowByName('Externo Caro').querySelector('.status-badge')?.textContent?.trim()).toBe('Pago');
  });

  it('presidente também vê Dar baixa em externa PENDING e vê ChargeButton', async () => {
    const fees = [externalFee('ext-10', 'Externo Caro', 12345, 'PENDING')];
    mocks['team-p'] = { monthly: monthlyResponse(fees) };
    await mount([makeTeam({ id: 'team-p', paymentFrequency: 'mensal', role: 'presidente' })]);
    expect(host().querySelector('button[aria-label="Dar baixa na mensalidade de Externo Caro"]')).not.toBeNull();
    expect(chargeComponent('Externo Caro')).toBeDefined();
  });

  it('paginação global combina membros + externos em 5 por página (4 + 3 = 5 e 2)', async () => {
    mocks['team-a'] = {
      games: [],
      members: Array.from({ length: 4 }, (_, i) => ({ userId: `u${i + 1}`, name: `Membro ${i + 1}`, role: 'membro' as Role })),
      externals: [
        { id: 'e1', nickname: 'Externo A', active: true },
        { id: 'e2', nickname: 'Externo B', active: true },
        { id: 'e3', nickname: 'Externo C', active: true }
      ]
    };
    await mount([makeTeam()]);

    const names = () => Array.from(host().querySelectorAll('.members-list li .member-info strong')).map((n) => n.textContent?.trim());
    expect(names()).toEqual(['Membro 1', 'Membro 2', 'Membro 3', 'Membro 4', 'Externo A']);
    expect(host().textContent).toContain('Página 1 de 2');

    host().querySelector<HTMLButtonElement>('button[aria-label="Próxima página"]')?.click();
    fixture.detectChanges();
    expect(names()).toEqual(['Externo B', 'Externo C']);
    expect(host().textContent).toContain('Página 2 de 2');
  });
});
