import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Role, Team } from '../../core/team/team.model';
import { Rachas } from './rachas';
import { formatBrlCents } from './summary/summary-calc';
import { GameChargeItem, GameSummaryItem, MonthlyFeeSummaryItem, MonthlyFeesSummaryResponse } from './summary/summary.model';
import { PaymentTaskItem } from './task-payment/task-payment.model';
import { buttonByAriaLabel, tableRowByName } from './rachas-test-helpers';

interface MockMember {
  userId: string;
  name: string;
  role: Role;
}

interface MockConfig {
  teams: Team[];
  monthlyByTeam?: Record<string, MonthlyFeesSummaryResponse>;
  membersByTeam?: Record<string, MockMember[]>;
  gamesByTeam?: Record<string, GameSummaryItem[]>;
  chargesByTeam?: Record<string, GameChargeItem[]>;
  tasks?: PaymentTaskItem[];
  tasksFail?: boolean;
  manualTasks?: boolean;
}

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-a',
    name: 'Racha A',
    kind: 'racha_ancora',
    weekday: 'sábado',
    startTime: '20:00',
    venueName: 'Arena',
    rentAmountCents: 20000,
    welcomeText: '',
    inviteCode: 'RACHA1',
    role: 'presidente',
    createdBy: 'user-1',
    createdAt: '2027-01-01T12:00:00Z',
    paymentFrequency: 'mensal',
    ...overrides
  } as Team;
}

function fee(overrides: Partial<MonthlyFeeSummaryItem> = {}): MonthlyFeeSummaryItem {
  return {
    userId: 'user-1',
    name: 'Ana',
    role: 'presidente',
    amountCents: 20000,
    status: 'PENDING',
    paidAt: null,
    ...overrides
  };
}

function monthly(overrides: Partial<MonthlyFeesSummaryResponse> = {}): MonthlyFeesSummaryResponse {
  return {
    month: '2027-01',
    paymentFrequency: 'mensal',
    dueDay: 10,
    dueDate: '2027-01-10',
    monthlyTargetCents: 40000,
    baseAmountCents: 20000,
    paidCents: 0,
    remainingCents: 120000,
    fees: [fee(), fee({ userId: 'user-2', name: 'Bia', role: 'membro' })],
    ...overrides
  };
}

function makeTask(overrides: Partial<PaymentTaskItem> = {}): PaymentTaskItem {
  return {
    id: 'pt-1',
    targetType: 'member',
    targetId: 'user-2',
    targetName: 'Bia',
    taskKey: 'lavar_coletes',
    taskLabel: 'Lavar coletes',
    note: 'Entregar na sexta',
    confirmedBy: 'user-1',
    createdAt: '2027-01-05T12:00:00Z',
    ...overrides
  };
}

function membersForFees(m: MonthlyFeesSummaryResponse): MockMember[] {
  return m.fees.map((f) => ({ userId: f.userId, name: f.name, role: f.role }));
}

describe('Rachas — pagamento por tarefa (FUT-35 / FUT-65)', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Rachas>;
  let config: MockConfig;
  let seenTaskGetQueries: string[];
  let pendingManualTasks: TestRequest[] = [];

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
    seenTaskGetQueries = [];
    pendingManualTasks = [];
  });

  afterEach(() => {
    for (const req of pendingManualTasks) {
      if (!req.cancelled) req.flush({ items: [] });
    }
    pendingManualTasks = [];
    flushOpen(true);
    httpMock.verify();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  function teamIdFromUrl(url: string): string {
    return url.match(/\/api\/teams\/([^/]+)/)?.[1] ?? '';
  }

  function flushOpen(forceTasks = false): void {
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      const url = req.request.url;
      const teamId = teamIdFromUrl(url);
      if (url.endsWith('/api/teams')) {
        req.flush({ teams: config.teams });
      } else if (url.endsWith('/monthly-fees')) {
        req.flush(config.monthlyByTeam?.[teamId] ?? monthly());
      } else if (url.endsWith('/venue-accounts')) {
        req.flush({ accounts: [], highlight: null, overdueCount: 0 });
      } else if (url.endsWith('/externals')) {
        req.flush({ externals: [] });
      } else if (url.includes('/payment-tasks')) {
        seenTaskGetQueries.push(`${teamId}|${req.request.params.toString()}`);
        if (config.manualTasks && !forceTasks) {
          pendingManualTasks.push(req);
          continue;
        }
        if (config.tasksFail) {
          req.flush({ error: { message: 'Falha tarefas' } }, { status: 500, statusText: 'Server Error' });
        } else {
          req.flush({ items: config.tasks ?? [] });
        }
      } else if (url.includes('/charges')) {
        req.flush({ gameId: 'game-1', rentAmountCents: 20000, charges: config.chargesByTeam?.[teamId] ?? [] });
      } else if (url.endsWith('/games')) {
        req.flush({ games: config.gamesByTeam?.[teamId] ?? [] });
      } else if (url.endsWith('/members')) {
        const m = config.monthlyByTeam?.[teamId] ?? monthly();
        req.flush({ members: config.membersByTeam?.[teamId] ?? membersForFees(m) });
      } else {
        req.flush({});
      }
    }
  }

  async function pump(rounds = 5): Promise<void> {
    for (let i = 0; i < rounds; i++) {
      flushOpen();
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function mountDaily(teams: Team[], games: GameSummaryItem[], charges: GameChargeItem[] = [], tasks: PaymentTaskItem[] = []): Promise<void> {
    const members = membersForFees(monthly()).map((m) => ({ ...m, role: 'membro' as Role }));
    config = {
      teams,
      gamesByTeam: Object.fromEntries(teams.map((t) => [t.id, games])),
      chargesByTeam: Object.fromEntries(teams.map((t) => [t.id, charges])),
      membersByTeam: Object.fromEntries(teams.map((t) => [t.id, members])),
      tasks
    };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(6);
  }

  async function mountMonthly(role: Role, m: MonthlyFeesSummaryResponse = monthly()): Promise<void> {
    config = {
      teams: [makeTeam({ role })],
      monthlyByTeam: { 'team-a': m }
    };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(6);
  }

  function rows(): HTMLLIElement[] {
    return Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('.members-list li'));
  }

  function rowByName(name: string): HTMLElement {
    const host = fixture.nativeElement as HTMLElement;
    if (host.querySelector('app-members-table')) return tableRowByName(host, name);
    const found = rows().find((li) => li.querySelector('.member-name-row strong')?.textContent?.trim() === name);
    if (!found) throw new Error(`Linha não encontrada: ${name}`);
    return found;
  }

  function buttonIn(root: ParentNode, text: string): HTMLButtonElement | undefined {
    return Array.from(root.querySelectorAll('button')).find((b) => b.textContent?.trim() === text);
  }

  function buttonByLabel(label: string): HTMLButtonElement {
    return buttonByAriaLabel(fixture.nativeElement as HTMLElement, label);
  }

  function remainingText(): string {
    return (fixture.nativeElement as HTMLElement).querySelector('.remaining-value')?.textContent?.trim() ?? '';
  }

  async function pickLavarColetesAndSubmit(): Promise<void> {
    const host = fixture.nativeElement as HTMLElement;
    const select = host.querySelector<HTMLSelectElement>('#task-payment-key')!;
    select.value = 'lavar_coletes';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    select.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    host.querySelector<HTMLFormElement>('app-task-payment-modal form')!
      .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    await fixture.whenStable();
  }

  for (const role of ['presidente', 'tesoureira', 'membro'] as const) {
    it(`matriz de papéis diária (${role}): gestão vê Pagar com tarefa em PENDING, membro não vê e PAID nunca mostra`, async () => {
      const game: GameSummaryItem = { id: 'game-1', startsAt: '2027-01-20T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 2 };
      await mountDaily([makeTeam({ paymentFrequency: 'diaria', role })], [game], [
        { id: 'c1', userId: 'user-1', amountCents: 10000, status: 'PENDING' },
        { id: 'c2', userId: 'user-2', amountCents: 10000, status: role === 'membro' ? 'PENDING' : 'PAID' }
      ]);
      const pendingRow = rowByName('Ana');
      const paidRow = rowByName('Bia');
      if (role === 'membro') {
        // membro não gerencia: nenhum botão Pagar com tarefa
        expect(Boolean(buttonIn(pendingRow, 'Pagar com tarefa'))).toBe(false);
      } else {
        expect(Boolean(buttonIn(pendingRow, 'Pagar com tarefa'))).toBe(true);
      }
      expect(Boolean(buttonIn(paidRow, 'Pagar com tarefa'))).toBe(false);
      expect((fixture.nativeElement as HTMLElement).querySelectorAll('app-task-payment-modal')).toHaveLength(1);
    });

    it(`matriz de papéis mensal (${role}): gestão vê Dar baixa em PENDING, membro não vê e ninguém vê Pagar com tarefa`, async () => {
      const m = monthly({
        fees: [
          fee({ userId: 'user-1', name: 'Ana', status: 'PENDING' }),
          fee({ userId: 'user-2', name: 'Bia', status: 'PAID', paidAt: '2027-01-03T12:00:00Z' })
        ]
      });
      await mountMonthly(role, m);
      const canManage = role !== 'membro';
      expect(Boolean(buttonIn(rowByName('Ana'), 'Dar baixa'))).toBe(false);
      expect(Boolean((fixture.nativeElement as HTMLElement).querySelector('button[aria-label="Dar baixa na mensalidade de Ana"]'))).toBe(canManage);
      expect((fixture.nativeElement as HTMLElement).querySelectorAll('button[aria-label^="Pagar com tarefa"]')).toHaveLength(0);
      expect((fixture.nativeElement as HTMLElement).querySelector('button[aria-label="Dar baixa na mensalidade de Bia"]')).toBeNull();
    });
  }

  it('diário: overlay Pago via tarefa mostra label/nota, oculta cobrar e Pagar com tarefa e mantém valor restante intacto', async () => {
    const game: GameSummaryItem = { id: 'game-1', startsAt: '2027-01-20T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 3 };
    const charges: GameChargeItem[] = [
      { id: 'c1', userId: 'user-1', amountCents: 6667, status: 'PENDING' },
      { id: 'c2', userId: 'user-2', amountCents: 6667, status: 'PENDING' }
    ];
    await mountDaily([makeTeam({ paymentFrequency: 'diaria', role: 'tesoureira' })], [game], charges, [
      makeTask({ targetId: 'user-2' })
    ]);

    const row = rowByName('Bia');
    expect(row.textContent).toContain('Pago via tarefa');
    expect(row.textContent).toContain('Lavar coletes');
    expect(row.textContent).toContain('Obs.: Entregar na sexta');
    expect(row.textContent).not.toContain('Pendente');
    expect(row.querySelector('app-charge-button')).toBeNull();
    expect(buttonIn(row, 'Pagar com tarefa')).toBeUndefined();
    expect(remainingText()).toBeTruthy();
  });

  it('diário: falha no GET payment-tasks não quebra lista financeira, mostra alerta com retry e recupera', async () => {
    const game: GameSummaryItem = { id: 'game-1', startsAt: '2027-01-20T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 2 };
    config = {
      teams: [makeTeam({ paymentFrequency: 'diaria', role: 'presidente' })],
      gamesByTeam: { 'team-a': [game] },
      chargesByTeam: { 'team-a': [{ id: 'c1', userId: 'user-2', amountCents: 10000, status: 'PENDING' }] },
      tasks: [makeTask()],
      tasksFail: true
    };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(6);

    expect(rows()).toHaveLength(2);
    const alertBox = (fixture.nativeElement as HTMLElement).querySelector('.task-payment-error');
    expect(alertBox?.querySelector('[role="alert"]')).toBeTruthy();
    expect(rowByName('Bia').textContent).not.toContain('Pago via tarefa');

    config.tasksFail = false;
    buttonIn(alertBox as HTMLElement, 'Tentar novamente')!.click();
    await pump(4);
    expect((fixture.nativeElement as HTMLElement).querySelector('.task-payment-error')).toBeNull();
    expect(rowByName('Bia').textContent).toContain('Pago via tarefa');
  });

  it('mensal: Dar baixa abre SettleConfirmModal, Dar baixa com tarefa abre modal e chama /monthly-fees/task-settle com reload real', async () => {
    const beforeRemaining = formatBrlCents(120000);
    await mountMonthly('presidente');
    expect(remainingText()).toBe(beforeRemaining);

    buttonByLabel('Dar baixa na mensalidade de Bia').click();
    fixture.detectChanges();
    const host = fixture.nativeElement as HTMLElement;
    const confirmDialog = host.querySelector('app-settle-confirm-modal [role="dialog"]') as HTMLElement;
    expect(confirmDialog).toBeTruthy();
    expect(confirmDialog.textContent).toContain('Bia');
    expect(confirmDialog.textContent).toContain(formatBrlCents(20000));

    buttonIn(confirmDialog, 'Dar baixa com tarefa')!.click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(host.querySelector('app-settle-confirm-modal [role="dialog"]')).toBeNull();
    const taskDialog = host.querySelector('app-task-payment-modal [role="dialog"]') as HTMLElement;
    expect(taskDialog).toBeTruthy();
    expect(taskDialog.querySelector('.task-settle-note')?.textContent).toContain('dará baixa na mensalidade do mês');
    expect(taskDialog.querySelector('.member-line')?.textContent).toContain('Bia');

    await pickLavarColetesAndSubmit();
    const posts = httpMock.match((r) => r.method === 'POST' && r.url.endsWith('/monthly-fees/task-settle'));
    expect(posts).toHaveLength(1);
    expect(posts[0].request.body).toEqual({
      month: '2027-01',
      targetType: 'member',
      targetId: 'user-2',
      taskKey: 'lavar_coletes',
      note: ''
    });
    posts[0].flush(makeTask({ note: '' }));
    await fixture.whenStable();
    fixture.detectChanges();

    expect(host.querySelector('app-task-payment-modal [role="dialog"]')).toBeNull();
    expect(httpMock.match((r) => r.method === 'POST' && r.url.endsWith('/payment-tasks'))).toHaveLength(0);

    // Antes de responder o GET real, a linha ainda está PENDING (sem otimismo)
    fixture.detectChanges();
    expect(rowByName('Bia').textContent).toContain('Pendente');

    config.monthlyByTeam!['team-a'] = monthly({
      paidCents: 20000,
      remainingCents: 100000,
      fees: [
        fee({ userId: 'user-1', name: 'Ana', status: 'PENDING' }),
        fee({ userId: 'user-2', name: 'Bia', status: 'PAID', paidAt: '2027-01-10T12:00:00Z' })
      ]
    });
    config.tasks = [makeTask({ targetId: 'user-2', taskLabel: 'Lavar coletes', note: 'Entregar na sexta' })];
    await pump(4);

    const biaRow = rowByName('Bia');
    expect(biaRow.textContent).toContain('Pago');
    expect(biaRow.querySelector('.status-badge')?.textContent?.trim()).toBe('Pago');
    expect(biaRow.querySelector('.task-hint')?.textContent?.trim()).toBe('Lavar coletes');
    expect(biaRow.querySelector('.task-note')?.textContent?.trim()).toBe('Entregar na sexta');
    expect(biaRow.textContent).not.toContain('Pago via tarefa');
    expect(buttonByLabel('Estornar mensalidade de Bia')).toBeTruthy();
    expect(remainingText()).toBe(formatBrlCents(100000));
    expect(seenTaskGetQueries.some((q) => q.startsWith('team-a|') && q.includes('month=2027-01'))).toBe(true);
  });

  it('mensal: Dar baixa em dinheiro via Confirmar baixa chama POST settle e recarrega monthly-fees sem overlay de tarefa', async () => {
    await mountMonthly('tesoureira');
    buttonByLabel('Dar baixa na mensalidade de Bia').click();
    fixture.detectChanges();
    const dialog = (fixture.nativeElement as HTMLElement).querySelector('app-settle-confirm-modal [role="dialog"]')!;
    buttonIn(dialog, 'Confirmar baixa')!.click();
    fixture.detectChanges();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url === '/api/teams/team-a/monthly-fees/user-2/settle');
    expect(post.request.body).toEqual({ month: '2027-01' });
    post.flush({ userId: 'user-2', month: '2027-01', amountCents: 20000, status: 'PAID', paidAt: '2027-01-10T12:00:00Z' });
    config.monthlyByTeam!['team-a'] = monthly({
      fees: [fee(), fee({ userId: 'user-2', name: 'Bia', status: 'PAID', paidAt: '2027-01-10T12:00:00Z' })]
    });
    await pump(4);
    expect(rowByName('Bia').textContent).toContain('Pago');
    expect(rowByName('Bia').textContent).not.toContain('Pago via tarefa');
    expect(rowByName('Bia').querySelector('.task-hint')).toBeNull();
    expect(buttonByLabel('Estornar mensalidade de Bia')).toBeTruthy();
  });

  it('mensal: taskLabel/note casam por targetType + targetId, sem colisão entre membro e externo, sem alterar status', async () => {
    const externalPaid = {
      userId: null,
      externalId: 'colide-1',
      isExternal: true,
      name: 'Externo Colidido',
      role: null,
      amountCents: 20000,
      status: 'PAID',
      paidAt: '2027-01-05T10:00:00Z'
    } as unknown as MonthlyFeeSummaryItem;
    const m = monthly({
      paidCents: 60000,
      remainingCents: 40000,
      fees: [
        fee({ userId: 'colide-1', name: 'Membro Colidido', status: 'PAID' }),
        externalPaid,
        fee({ userId: 'user-caio', name: 'Caio', status: 'PENDING' })
      ]
    });
    config = {
      teams: [makeTeam({ role: 'presidente' })],
      monthlyByTeam: { 'team-a': m },
      tasks: [
        makeTask({ targetType: 'external', targetId: 'colide-1', taskLabel: 'Levar a bola', note: 'Bola reserva' }),
        makeTask({ targetType: 'member', targetId: 'user-caio', taskLabel: 'Súmula', note: '' })
      ]
    };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(6);

    const memberRow = rowByName('Membro Colidido');
    expect(memberRow.querySelector('.status-badge')?.textContent?.trim()).toBe('Pago');
    expect(memberRow.querySelector('.task-hint')).toBeNull();
    expect(buttonByLabel('Estornar mensalidade de Membro Colidido')).toBeTruthy();

    const externalRow = rowByName('Externo Colidido');
    expect(externalRow.querySelector('.status-badge')?.textContent?.trim()).toBe('Pago');
    expect(externalRow.querySelector('.task-hint')?.textContent?.trim()).toBe('Levar a bola');
    expect(externalRow.querySelector('.task-note')?.textContent?.trim()).toBe('Bola reserva');
    expect(buttonByLabel('Estornar mensalidade de Externo Colidido')).toBeTruthy();

    const pendingRow = rowByName('Caio');
    expect(pendingRow.querySelector('.status-badge')?.textContent?.trim()).toBe('Pendente');
    expect(buttonByLabel('Dar baixa na mensalidade de Caio')).toBeTruthy();
    expect((fixture.nativeElement as HTMLElement).textContent).not.toContain('Pago via tarefa');
    expect(remainingText()).toBe(formatBrlCents(40000));
  });

  it('mensal: falha no GET /payment-tasks não quebra tabela, não exibe alerta de tarefa e preserva monthly-fees', async () => {
    const m = monthly({
      paidCents: 20000,
      remainingCents: 100000,
      fees: [
        fee({ userId: 'user-1', name: 'Ana', status: 'PENDING' }),
        fee({ userId: 'user-2', name: 'Bia', status: 'PAID', paidAt: '2027-01-10T12:00:00Z' })
      ]
    });
    config = {
      teams: [makeTeam({ role: 'tesoureira' })],
      monthlyByTeam: { 'team-a': m },
      tasksFail: true
    };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(6);

    expect(rowByName('Ana').querySelector('.status-badge')?.textContent?.trim()).toBe('Pendente');
    expect(buttonByLabel('Dar baixa na mensalidade de Ana')).toBeTruthy();
    expect(rowByName('Bia').querySelector('.status-badge')?.textContent?.trim()).toBe('Pago');
    expect(buttonByLabel('Estornar mensalidade de Bia')).toBeTruthy();
    expect(rowByName('Bia').querySelector('.task-hint')).toBeNull();
    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('.task-payment-error')).toBeNull();
    expect(host.querySelector('.members-block [role="alert"]')).toBeNull();
    expect(seenTaskGetQueries.some((q) => q.startsWith('team-a|') && q.includes('month=2027-01'))).toBe(true);
  });

  it('mensal: resposta atrasada de payment-tasks de outro racha não contamina o racha ativo', async () => {
    const teamB = makeTeam({ id: 'team-b', name: 'Racha B', paymentFrequency: 'mensal' });
    config = {
      teams: [makeTeam(), teamB],
      monthlyByTeam: { 'team-a': monthly(), 'team-b': monthly({ month: '2027-02' }) },
      manualTasks: true
    };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    for (let i = 0; i < 6; i++) {
      flushOpen();
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }

    TestBed.inject(TeamContext).selectTeam('team-b');
    for (let i = 0; i < 6; i++) {
      flushOpen();
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }

    const reqA = pendingManualTasks.filter((r) => !r.cancelled && r.request.url.includes('/teams/team-a/payment-tasks'));
    const reqB = pendingManualTasks.filter((r) => !r.cancelled && r.request.url.includes('/teams/team-b/payment-tasks'));
    expect(reqA.length).toBeGreaterThan(0);
    expect(reqB.length).toBeGreaterThan(0);

    reqB.forEach((req) => req.flush({ items: [makeTask({ taskLabel: 'Tarefa do B', note: '' })] }));
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();
    reqA.forEach((req) => req.flush({ items: [makeTask({ taskLabel: 'Tarefa atrasada do A', note: '' })] }));
    const flushedTasks = new Set([...reqA, ...reqB]);
    pendingManualTasks = pendingManualTasks.filter((r) => !flushedTasks.has(r));
    config.manualTasks = false;
    config.tasks = [makeTask({ taskLabel: 'Tarefa do B', note: '' })];
    await pump(4);

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Tarefa do B');
    expect(host.textContent).not.toContain('Tarefa atrasada do A');
  });

  it('fluxo via modal no diário usa gameId do próximo jogo exibido', async () => {
    const game: GameSummaryItem = { id: 'game-99', startsAt: '2027-01-20T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 4 };
    await mountDaily([makeTeam({ paymentFrequency: 'diaria' })], [game], [
      { id: 'c1', userId: 'user-2', amountCents: 5000, status: 'PENDING' }
    ]);
    expect(rowByName('Bia').textContent).toContain('Pendente');

    buttonByLabel('Pagar com tarefa: Bia').click();
    await fixture.whenStable();
    fixture.detectChanges();
    await pickLavarColetesAndSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/payment-tasks'));
    expect(post.request.body).toMatchObject({ targetType: 'member', targetId: 'user-2', gameId: 'game-99' });
    post.flush(makeTask({ note: '' }));
    await fixture.whenStable();

    const listGet = httpMock.expectOne((r) => r.method === 'GET' && r.url.includes('/payment-tasks'));
    expect(listGet.request.params.get('gameId')).toBe('game-99');
    listGet.flush({ items: [makeTask({ note: '' })] });
    await pump(3);
    expect(rowByName('Bia').textContent).toContain('Pago via tarefa');
  });

  it('diário sem jogo futuro persistido não chama list, não renderiza botão e mostra dica única', async () => {
    await mountDaily([makeTeam({ paymentFrequency: 'diaria', role: 'presidente' })], []);
    expect(httpMock.match((r) => r.url.includes('/payment-tasks'))).toHaveLength(0);
    expect((fixture.nativeElement as HTMLElement).querySelectorAll('.pay-task-btn')).toHaveLength(0);
    const hostText = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(hostText.split('Confirme o próximo jogo para vincular uma tarefa.').length - 1).toBe(1);
  });

  it('diário: Desfazer bloqueia duplo clique, aguarda 204 + GET para sumir badge e volta Pendente/cobrar', async () => {
    const game: GameSummaryItem = { id: 'game-1', startsAt: '2027-01-20T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 2 };
    await mountDaily([makeTeam({ paymentFrequency: 'diaria', role: 'tesoureira' })], [game], [
      { id: 'c2', userId: 'user-2', amountCents: 10000, status: 'PENDING' }
    ], [makeTask()]);
    const row = () => rowByName('Bia');
    expect(buttonIn(row(), 'Desfazer')).toBeTruthy();

    buttonByLabel('Desfazer pagamento por tarefa de Bia').click();
    fixture.detectChanges();
    expect(buttonByLabel('Desfazer pagamento por tarefa de Bia').disabled).toBe(true);
    buttonByLabel('Desfazer pagamento por tarefa de Bia').click();

    const deletes = httpMock.match((r) => r.method === 'DELETE');
    expect(deletes).toHaveLength(1);
    expect(deletes[0].request.url).toBe('/api/teams/team-a/payment-tasks/pt-1');
    expect(row().textContent).toContain('Pago via tarefa');

    deletes[0].flush(null, { status: 204, statusText: 'No Content' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(row().textContent).toContain('Pago via tarefa');

    const getAfterDelete = httpMock.match((r) => r.method === 'GET' && r.url.includes('/payment-tasks'));
    expect(getAfterDelete.length).toBeGreaterThanOrEqual(1);
    config.tasks = [];
    getAfterDelete.forEach((req) => req.flush({ items: [] }));
    await pump(3);

    expect(row().textContent).not.toContain('Pago via tarefa');
    expect(row().textContent).toContain('Pendente');
    expect(row().querySelector('app-charge-button')).toBeTruthy();
    expect(buttonIn(row(), 'Pagar com tarefa')).toBeTruthy();
  });

  it('diário: Desfazer com erro 500 mantém badge confirmado e exibe role="alert"', async () => {
    const game: GameSummaryItem = { id: 'game-1', startsAt: '2027-01-20T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 2 };
    await mountDaily([makeTeam({ paymentFrequency: 'diaria', role: 'presidente' })], [game], [], [makeTask()]);
    buttonByLabel('Desfazer pagamento por tarefa de Bia').click();
    fixture.detectChanges();
    const del = httpMock.expectOne((r) => r.method === 'DELETE');
    del.flush({ error: { message: 'Sem permissão' } }, { status: 500, statusText: 'Server Error' });
    await pump(3);

    const row = rowByName('Bia');
    expect(row.textContent).toContain('Pago via tarefa');
    expect(buttonByLabel('Desfazer pagamento por tarefa de Bia').disabled).toBe(false);
    expect((fixture.nativeElement as HTMLElement).querySelector('.task-action-error[role="alert"]')).toBeTruthy();
  });

  it('diário: membro vê badge Pago via tarefa mas nunca vê Desfazer', async () => {
    const game: GameSummaryItem = { id: 'game-1', startsAt: '2027-01-20T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 2 };
    await mountDaily([makeTeam({ paymentFrequency: 'diaria', role: 'membro' })], [game], [], [makeTask()]);
    const row = rowByName('Bia');
    expect(row.textContent).toContain('Pago via tarefa');
    expect(buttonIn(row, 'Desfazer')).toBeUndefined();
    expect(buttonIn(row, 'Pagar com tarefa')).toBeUndefined();
  });

  it('diário: troca de racha limpa tarefas antigas imediatamente e carrega período do novo racha', async () => {
    const teamB = makeTeam({ id: 'team-b', name: 'Racha B', role: 'presidente', paymentFrequency: 'diaria' });
    const gameA: GameSummaryItem = { id: 'game-a', startsAt: '2027-01-20T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 2 };
    const gameB: GameSummaryItem = { id: 'game-b', startsAt: '2027-02-20T20:00:00-03:00', venueName: 'Arena', rentAmountCents: 20000, confirmedCount: 2 };
    config = {
      teams: [makeTeam({ paymentFrequency: 'diaria' }), teamB],
      gamesByTeam: { 'team-a': [gameA], 'team-b': [gameB] },
      tasks: [makeTask()]
    };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(6);
    expect(rowByName('Bia').textContent).toContain('Pago via tarefa');

    config.tasks = [];
    TestBed.inject(TeamContext).selectTeam('team-b');
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).not.toContain('Pago via tarefa');

    await pump(6);
    expect(seenTaskGetQueries.some((q) => q.startsWith('team-b|') && q.includes('gameId=game-b'))).toBe(true);
    expect(rowByName('Bia').textContent).not.toContain('Pago via tarefa');
  });
});
