import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { Team } from '../../core/team/team.model';
import { Rachas } from './rachas';
import { formatBrlCents } from './summary/summary-calc';
import { ExternalParticipantItem, MonthlyFeeSummaryItem, MonthlyFeesSummaryResponse } from './summary/summary.model';
import { buttonByAriaLabel, tableRowByName, tableRows } from './rachas-test-helpers';

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-m',
    name: 'Racha Mensal',
    kind: 'racha_ancora',
    weekday: 'quarta',
    startTime: '20:00',
    venueName: 'Arena',
    rentAmountCents: 60000,
    welcomeText: '',
    inviteCode: 'MENSAL1',
    role: 'presidente',
    createdBy: 'user-1',
    createdAt: '2027-01-01T12:00:00Z',
    paymentFrequency: 'mensal',
    paymentDueDay: 10,
    ...overrides
  } as Team;
}

function memberFee(userId: string, name: string, status: 'PENDING' | 'PAID', role: 'presidente' | 'tesoureira' | 'membro' = 'membro'): MonthlyFeeSummaryItem {
  return { userId, name, role, amountCents: 15000, status, paidAt: status === 'PAID' ? '2027-01-05T10:00:00Z' : null };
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

function monthlyOf(fees: MonthlyFeeSummaryItem[], remainingCents = 90000): MonthlyFeesSummaryResponse {
  const paidCents = fees.filter((f) => f.status === 'PAID').reduce((sum, f) => sum + f.amountCents, 0);
  return {
    month: '2027-01',
    paymentFrequency: 'mensal',
    dueDay: 10,
    dueDate: '2027-01-10',
    monthlyTargetCents: 150000,
    baseAmountCents: 15000,
    paidCents,
    remainingCents,
    fees
  };
}

interface MonthlyState {
  monthly: MonthlyFeesSummaryResponse;
  members: { userId: string; name: string; role: string; hasBall?: boolean }[];
  externals: ExternalParticipantItem[];
}

describe('FUT-65 — UX e integração HOME → Racha mensal (e não-regressão diária)', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Rachas>;
  let state: MonthlyState;
  let team: Team;
  let game: { id: string; startsAt: string; venueName: string; rentAmountCents: number; confirmedCount: number };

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
    team = makeTeam();
    game = { id: 'game-1', startsAt: '2027-01-15T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 3 };
    state = {
      monthly: monthlyOf([memberFee('user-1', 'Ana', 'PENDING', 'presidente')]),
      members: [{ userId: 'user-1', name: 'Ana', role: 'presidente', hasBall: false }],
      externals: []
    };
  });

  afterEach(() => {
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      if (req.cancelled) continue;
      const url = req.request.url;
      if (url.endsWith('/api/teams')) req.flush({ teams: [team] });
      else if (url.endsWith('/monthly-fees')) req.flush(state.monthly);
      else if (url.endsWith('/members')) req.flush({ members: state.members });
      else if (url.endsWith('/externals')) req.flush({ externals: state.externals });
      else if (url.endsWith('/games')) req.flush({ games: [game] });
      else req.flush({});
    }
    httpMock.verify();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  function host(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function flushGets(): void {
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      const url = req.request.url;
      if (url.endsWith('/api/teams')) req.flush({ teams: [team] });
      else if (url.endsWith('/monthly-fees')) req.flush(state.monthly);
      else if (url.endsWith('/members')) req.flush({ members: state.members });
      else if (url.endsWith('/externals')) req.flush({ externals: state.externals });
      else if (url.endsWith('/venue-accounts')) req.flush({ accounts: [], highlight: null, overdueCount: 0 });
      else if (url.includes('/payment-tasks')) req.flush({ items: [] });
      else if (url.includes('/charges')) {
        req.flush({ gameId: game.id, rentAmountCents: game.rentAmountCents, charges: [
          { id: 'c1', userId: 'user-1', amountCents: 10000, status: 'PENDING' },
          { id: 'c2', userId: 'user-2', amountCents: 10000, status: 'PENDING' }
        ] });
      } else if (url.endsWith('/games')) req.flush({ games: [game] });
      else req.flush({});
    }
  }

  async function pump(rounds = 6): Promise<void> {
    for (let i = 0; i < rounds; i++) {
      flushGets();
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function mountWith(currentTeam: Team, initial: MonthlyState): Promise<void> {
    team = currentTeam;
    state = initial;
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(8);
  }

  it('1) mensal: tabela clean, Detalhe abaixo da lista e limpo (sem bola/externos), botão externo acima abre modal e salva com reload', async () => {
    await mountWith(makeTeam(), {
      monthly: monthlyOf([memberFee('user-1', 'Ana', 'PENDING', 'presidente'), memberFee('user-2', 'Bia', 'PENDING')]),
      members: [
        { userId: 'user-1', name: 'Ana', role: 'presidente' },
        { userId: 'user-2', name: 'Bia', role: 'membro' }
      ],
      externals: []
    });

    const membersBlock = host().querySelector('.members-block') as HTMLElement;
    const detail = host().querySelector('app-racha-detail') as HTMLElement;
    const table = host().querySelector('app-members-table') as HTMLElement;
    expect(table).not.toBeNull();
    expect(membersBlock).not.toBeNull();
    expect(detail).not.toBeNull();
    expect(membersBlock.compareDocumentPosition(detail) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(host().querySelectorAll('app-racha-detail')).toHaveLength(1);

    detail.querySelector<HTMLButtonElement>('.detail-toggle')!.click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(detail.querySelector('.ball-section')).toBeNull();
    expect(detail.querySelector('.externals-section')).toBeNull();
    expect(detail.textContent).toContain('Detalhe do racha');

    const openBtn = host().querySelector<HTMLButtonElement>('[data-testid="open-external-modal"]')!;
    expect(openBtn.textContent?.trim()).toContain('Adicionar membro externo');
    expect(openBtn.compareDocumentPosition(table) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    openBtn.click();
    fixture.detectChanges();
    const modal = host().querySelector('app-external-member-modal [role="dialog"]') as HTMLElement;
    expect(modal).not.toBeNull();
    expect(modal.querySelector('h2')?.textContent?.trim()).toBe('Adicionar membro externo');

    const input = modal.querySelector<HTMLInputElement>('#external-member-nickname')!;
    input.value = 'Zé Novo';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    modal.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    await fixture.whenStable();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url === '/api/teams/team-m/externals');
    expect(post.request.body).toEqual({ nickname: 'Zé Novo' });
    post.flush({ id: 'ext-novo', nickname: 'Zé Novo', active: true }, { status: 201, statusText: 'Created' });

    state.externals = [{ id: 'ext-novo', nickname: 'Zé Novo', active: true }];
    state.monthly = monthlyOf([
      memberFee('user-1', 'Ana', 'PENDING', 'presidente'),
      memberFee('user-2', 'Bia', 'PENDING'),
      externalFee('ext-novo', 'Zé Novo', 'PENDING')
    ]);
    await pump(6);

    expect(host().querySelector('app-external-member-modal [role="dialog"]')).toBeNull();
    expect(tableRowByName(host(), 'Zé Novo').querySelector('.external-tag')?.textContent?.trim()).toBe('Externo');
  });

  it('1b) mensal: tabela carrega lotes de 10 (botão Carregar mais) sem paginador antigo', async () => {
    const fees = Array.from({ length: 12 }, (_, i) => memberFee(`user-${i + 1}`, `Pessoa ${i + 1}`, 'PENDING'));
    await mountWith(makeTeam(), {
      monthly: monthlyOf(fees),
      members: fees.map((f) => ({ userId: f.userId, name: f.name, role: f.role })),
      externals: []
    });
    expect(tableRows(host())).toHaveLength(10);
    host().querySelector<HTMLButtonElement>('[data-testid="load-more-members"]')!.click();
    fixture.detectChanges();
    expect(tableRows(host())).toHaveLength(12);
    expect(host().querySelector('.pagination-bar')).toBeNull();
  });

  it('2) label do card no mensal é exato e mantém remainingCents do backend sem recalcular', async () => {
    await mountWith(makeTeam(), {
      monthly: monthlyOf([memberFee('user-1', 'Ana', 'PENDING')], 77777),
      members: [{ userId: 'user-1', name: 'Ana', role: 'presidente' }],
      externals: []
    });
    const card = host().querySelector('.remaining-card')!;
    expect(card.querySelector('.label-text')?.textContent?.trim()).toBe('Valor de mensalidades restante para receber');
    expect(card.querySelector('.remaining-value')?.textContent?.trim()).toBe(formatBrlCents(77777));
    expect(card.querySelector('small')?.textContent).toContain('Meta do mês');
    expect(host().textContent).not.toContain('Quanto falta para pagar a quadra');
  });

  it('3) múltiplas bolas: hasBall de members/externals reflete na tabela e toggle emite PUT /ball-holders e recarrega', async () => {
    await mountWith(makeTeam(), {
      monthly: monthlyOf([
        memberFee('user-1', 'Ana', 'PENDING', 'presidente'),
        memberFee('user-2', 'Bia', 'PENDING'),
        memberFee('user-3', 'Caio', 'PENDING')
      ]),
      members: [
        { userId: 'user-1', name: 'Ana', role: 'presidente', hasBall: true },
        { userId: 'user-2', name: 'Bia', role: 'membro', hasBall: true },
        { userId: 'user-3', name: 'Caio', role: 'membro', hasBall: false }
      ],
      externals: []
    });

    const activeBalls = () => Array.from(host().querySelectorAll('app-members-table .ball-btn[aria-pressed="true"]'));
    expect(activeBalls()).toHaveLength(2);
    expect(buttonByAriaLabel(host(), 'Remover bola de Ana').getAttribute('aria-pressed')).toBe('true');
    expect(buttonByAriaLabel(host(), 'Dar bola a Caio').getAttribute('aria-pressed')).toBe('false');

    buttonByAriaLabel(host(), 'Dar bola a Caio').click();
    fixture.detectChanges();
    const put = httpMock.expectOne((r) => r.method === 'PUT' && r.url === '/api/teams/team-m/ball-holders');
    expect(put.request.body).toEqual({ targetType: 'member', targetId: 'user-3', hasBall: true });
    put.flush({});
    state.members = state.members.map((m) => (m.userId === 'user-3' ? { ...m, hasBall: true } : m));
    await pump(6);
    expect(activeBalls()).toHaveLength(3);
  });

  it('4) fluxo baixa com tarefa → PAID/Pago → Estornar → PENDING/Pendente sem DELETE de tarefa e preservando bolinha', async () => {
    await mountWith(makeTeam(), {
      monthly: monthlyOf([memberFee('user-1', 'Ana', 'PENDING'), memberFee('user-2', 'Bia', 'PENDING')], 30000),
      members: [
        { userId: 'user-1', name: 'Ana', role: 'membro', hasBall: true },
        { userId: 'user-2', name: 'Bia', role: 'membro', hasBall: false }
      ],
      externals: []
    });

    buttonByAriaLabel(host(), 'Dar baixa na mensalidade de Bia').click();
    fixture.detectChanges();
    let dialog = host().querySelector('app-settle-confirm-modal [role="dialog"]') as HTMLElement;
    expect(dialog).not.toBeNull();
    Array.from(dialog.querySelectorAll('button')).find((b) => b.textContent?.trim() === 'Dar baixa com tarefa')!.click();
    fixture.detectChanges();

    expect(host().querySelector('app-settle-confirm-modal [role="dialog"]')).toBeNull();
    const select = host().querySelector<HTMLSelectElement>('#task-payment-key')!;
    expect(select).not.toBeNull();
    select.value = 'lavar_coletes';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    select.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    host().querySelector('app-task-payment-modal form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    await fixture.whenStable();

    const taskPosts = httpMock.match((r) => r.method === 'POST' && r.url === '/api/teams/team-m/monthly-fees/task-settle');
    expect(taskPosts).toHaveLength(1);
    expect(taskPosts[0].request.body).toMatchObject({ month: '2027-01', targetType: 'member', targetId: 'user-2' });
    taskPosts[0].flush({ id: 'pt-9', targetType: 'member', targetId: 'user-2', taskKey: 'lavar_coletes', status: 'CONFIRMED' });

    state.monthly = monthlyOf([
      memberFee('user-1', 'Ana', 'PENDING'),
      memberFee('user-2', 'Bia', 'PAID')
    ], 15000);
    await pump(6);

    expect(tableRowByName(host(), 'Bia').textContent).toContain('Pago');
    // bolinha de Ana preservada após reload
    expect(buttonByAriaLabel(host(), 'Remover bola de Ana').getAttribute('aria-pressed')).toBe('true');
    const reverseBtn = buttonByAriaLabel(host(), 'Estornar mensalidade de Bia');
    expect(reverseBtn).not.toBeNull();

    reverseBtn.click();
    fixture.detectChanges();
    const revPost = httpMock.expectOne((r) => r.method === 'POST' && r.url === '/api/teams/team-m/monthly-fees/user-2/reverse');
    expect(revPost.request.body).toEqual({ month: '2027-01' });
    revPost.flush({ userId: 'user-2', externalId: null, isExternal: false, month: '2027-01', amountCents: 15000, status: 'PENDING', paidAt: null });

    const reloads: ReturnType<HttpTestingController['match']> = [];
    for (let i = 0; i < 20; i++) {
      const found = httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/monthly-fees'));
      if (found.length) { reloads.push(...found); break; }
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    state.monthly = monthlyOf([memberFee('user-1', 'Ana', 'PENDING'), memberFee('user-2', 'Bia', 'PENDING')], 30000);
    reloads.forEach((req) => req.flush(state.monthly));
    await fixture.whenStable();
    fixture.detectChanges();

    expect(tableRowByName(host(), 'Bia').querySelector('.status-badge')?.textContent?.trim()).toBe('Pendente');
    expect(buttonByAriaLabel(host(), 'Dar baixa na mensalidade de Bia')).not.toBeNull();
    expect(buttonByAriaLabel(host(), 'Remover bola de Ana').getAttribute('aria-pressed')).toBe('true');
    expect(httpMock.match((r) => r.method === 'DELETE' && r.url.includes('/payment-tasks'))).toHaveLength(0);
  });

  it('5) Não-regressão diária: Detalhe acima da lista com bola/externos, ul.members-list, paginação, label e Pagar com tarefa', async () => {
    await mountWith(makeTeam({ id: 'team-d', name: 'Racha Diário', paymentFrequency: 'diaria' }), {
      monthly: monthlyOf([]),
      members: [
        { userId: 'user-1', name: 'Ana', role: 'presidente' },
        { userId: 'user-2', name: 'Bia', role: 'membro' }
      ],
      externals: [{ id: 'ext-1', nickname: 'Zé', active: true }]
    });

    const membersBlock = host().querySelector('.members-block') as HTMLElement;
    const detail = host().querySelector('app-racha-detail') as HTMLElement;
    expect(host().querySelector('app-members-table')).toBeNull();
    expect(host().querySelectorAll('.members-list li').length).toBeGreaterThan(0);
    expect(host().querySelector('.pagination-bar')).not.toBeNull();
    expect(detail.compareDocumentPosition(membersBlock) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(host().querySelector('.remaining-card .label-text')?.textContent?.trim()).toBe('Quanto falta para pagar a quadra');
    expect(Array.from(host().querySelectorAll('button')).some((b) => b.textContent?.trim() === 'Pagar com tarefa')).toBe(true);

    detail.querySelector<HTMLButtonElement>('.detail-toggle')!.click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(detail.querySelector('.ball-section')).not.toBeNull();
    expect(detail.querySelector('.externals-section')).not.toBeNull();
  });
});
