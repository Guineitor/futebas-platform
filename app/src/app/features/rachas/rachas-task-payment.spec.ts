import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Role, Team } from '../../core/team/team.model';
import { Rachas } from './rachas';
import { formatBrlCents } from './summary/summary-calc';
import { GameChargeItem, GameSummaryItem, MonthlyFeeSummaryItem, MonthlyFeesSummaryResponse } from './summary/summary.model';
import { PaymentTaskItem } from './task-payment/task-payment.model';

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

describe('Rachas — pagamento por tarefa (FUT-35)', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Rachas>;
  let config: MockConfig;
  let seenTaskGetQueries: string[];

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
  });

  afterEach(() => {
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
        if (config.manualTasks && !forceTasks) continue;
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
      gamesByTeam: { [teams[0].id]: games },
      chargesByTeam: { [teams[0].id]: charges },
      membersByTeam: { [teams[0].id]: members },
      tasks
    };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(6);
  }

  async function mountMonthly(role: Role, m: MonthlyFeesSummaryResponse = monthly(), tasks: PaymentTaskItem[] = []): Promise<void> {
    config = {
      teams: [makeTeam({ role })],
      monthlyByTeam: { 'team-a': m },
      tasks
    };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(6);
  }

  function rows(): HTMLLIElement[] {
    return Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('.members-list li'));
  }

  function rowByName(name: string): HTMLLIElement {
    const found = rows().find((li) => li.querySelector('.member-name-row strong')?.textContent?.trim() === name);
    if (!found) throw new Error(`Linha não encontrada: ${name}`);
    return found;
  }

  function buttonIn(root: ParentNode, text: string): HTMLButtonElement | undefined {
    return Array.from(root.querySelectorAll('button')).find((b) => b.textContent?.trim() === text);
  }

  function buttonByLabel(label: string): HTMLButtonElement {
    return (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!;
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
    it(`matriz de papéis (${role}): gestão vê Pagar com tarefa em PENDING, membro não vê e PAID nunca mostra`, async () => {
      const m = monthly({
        fees: [
          fee({ userId: 'user-1', name: 'Ana', status: 'PENDING' }),
          fee({ userId: 'user-2', name: 'Bia', status: 'PAID', paidAt: '2027-01-03T12:00:00Z' })
        ]
      });
      await mountMonthly(role, m);
      const pendingRow = rowByName('Ana');
      const paidRow = rowByName('Bia');
      expect(Boolean(buttonIn(pendingRow, 'Pagar com tarefa'))).toBe(role !== 'membro');
      expect(Boolean(buttonIn(paidRow, 'Pagar com tarefa'))).toBe(false);
      expect((fixture.nativeElement as HTMLElement).querySelectorAll('app-task-payment-modal')).toHaveLength(1);
    });
  }

  it('overlay Pago via tarefa mostra label/nota, oculta cobrar e Dar baixa e mantém Quanto falta intacto (inclusive em PAID concorrente)', async () => {
    const m = monthly({
      remainingCents: 120000,
      fees: [
        fee({ userId: 'user-1', name: 'Ana', status: 'PENDING' }),
        fee({ userId: 'user-2', name: 'Bia', status: 'PENDING' }),
        fee({ userId: 'user-3', name: 'Caio', status: 'PAID', paidAt: '2027-01-03T12:00:00Z' })
      ]
    });
    await mountMonthly('tesoureira', m, [
      makeTask({ targetId: 'user-2' }),
      makeTask({ id: 'pt-paid', targetId: 'user-3' })
    ]);

    const expectedRemaining = formatBrlCents(120000);
    expect(remainingText()).toBe(expectedRemaining);

    const row = rowByName('Bia');
    expect(row.textContent).toContain('Pago via tarefa');
    expect(row.textContent).toContain('Lavar coletes');
    expect(row.textContent).toContain('Obs.: Entregar na sexta');
    expect(row.textContent).not.toContain('Pendente');
    expect(row.querySelector('app-charge-button')).toBeNull();
    expect(buttonIn(row, 'Dar baixa')).toBeUndefined();
    expect(buttonIn(row, 'Pagar com tarefa')).toBeUndefined();

    const paidRow = rowByName('Caio');
    expect(paidRow.textContent).toContain('Pago');
    expect(paidRow.textContent).not.toContain('Pago via tarefa');
    expect(buttonIn(paidRow, 'Pagar com tarefa')).toBeUndefined();
    expect(remainingText()).toBe(expectedRemaining);
  });

  it('falha no GET payment-tasks não quebra lista financeira, mostra alerta com retry e recupera', async () => {
    config = { teams: [makeTeam({ role: 'presidente' })], tasks: [makeTask()], tasksFail: true };
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    await pump(6);

    expect(rows()).toHaveLength(2);
    const alertBox = (fixture.nativeElement as HTMLElement).querySelector('.task-payment-error');
    expect(alertBox?.querySelector('[role="alert"]')).toBeTruthy();
    expect(rowByName('Bia').textContent).toContain('Pendente');
    expect(rowByName('Bia').textContent).not.toContain('Pago via tarefa');

    config.tasksFail = false;
    buttonIn(alertBox as HTMLElement, 'Tentar novamente')!.click();
    await pump(4);
    expect((fixture.nativeElement as HTMLElement).querySelector('.task-payment-error')).toBeNull();
    expect(rowByName('Bia').textContent).toContain('Pago via tarefa');
  });

  it('fluxo completo via modal no mensal: abre com alvo/mês, 1 POST, fecha, faz GET real e mantém Quanto falta', async () => {
    await mountMonthly('presidente');
    const beforeRemaining = remainingText();
    buttonByLabel('Pagar com tarefa: Bia').click();
    await fixture.whenStable();
    fixture.detectChanges();
    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('[role="dialog"]')).toBeTruthy();
    expect(host.querySelector('.member-line')?.textContent).toContain('Bia');

    await pickLavarColetesAndSubmit();
    const posts = httpMock.match((r) => r.method === 'POST' && r.url.endsWith('/payment-tasks'));
    expect(posts).toHaveLength(1);
    expect(posts[0].request.body).toEqual({
      targetType: 'member',
      targetId: 'user-2',
      taskKey: 'lavar_coletes',
      note: '',
      month: '2027-01'
    });
    posts[0].flush(makeTask({ note: '' }));
    await fixture.whenStable();
    fixture.detectChanges();

    expect(host.querySelector('[role="dialog"]')).toBeNull();
    const gets = httpMock.match((r) => r.method === 'GET' && r.url.includes('/payment-tasks'));
    expect(gets).toHaveLength(1);
    expect(gets[0].request.params.get('month')).toBe('2027-01');
    expect(rowByName('Bia').textContent).not.toContain('Pago via tarefa');

    gets[0].flush({ items: [makeTask({ note: '' })] });
    await pump(3);
    expect(rowByName('Bia').textContent).toContain('Pago via tarefa');
    expect(rowByName('Bia').querySelector('app-charge-button')).toBeNull();
    expect(remainingText()).toBe(beforeRemaining);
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

  it('Desfazer bloqueia duplo clique, aguarda 204 + GET para sumir badge e volta Pendente/cobrar', async () => {
    await mountMonthly('tesoureira', monthly(), [makeTask()]);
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
    expect(buttonIn(row(), 'Dar baixa')).toBeTruthy();
  });

  it('Desfazer com erro 500 mantém badge confirmado e exibe role="alert"', async () => {
    await mountMonthly('presidente', monthly(), [makeTask()]);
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

  it('membro vê badge Pago via tarefa mas nunca vê Desfazer', async () => {
    await mountMonthly('membro', monthly(), [makeTask()]);
    const row = rowByName('Bia');
    expect(row.textContent).toContain('Pago via tarefa');
    expect(buttonIn(row, 'Desfazer')).toBeUndefined();
    expect(buttonIn(row, 'Pagar com tarefa')).toBeUndefined();
  });

  it('troca de racha limpa tarefas antigas imediatamente e carrega período do novo racha', async () => {
    const teamB = makeTeam({ id: 'team-b', name: 'Racha B', role: 'presidente' });
    const mA = monthly({ month: '2027-01' });
    const mB = monthly({ month: '2027-02' });
    config = {
      teams: [makeTeam(), teamB],
      monthlyByTeam: { 'team-a': mA, 'team-b': mB },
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
    expect(seenTaskGetQueries.some((q) => q.startsWith('team-b|') && q.includes('month=2027-02'))).toBe(true);
    expect(rowByName('Bia').textContent).not.toContain('Pago via tarefa');
  });
});
