import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Role, Team } from '../../core/team/team.model';
import { Rachas } from './rachas';
import { MonthlyFeesSummaryResponse } from './summary/summary.model';

const baseMembers = [
  { userId: 'user-1', name: 'Ana Pres', email: 'ana@exemplo.com', role: 'presidente' as Role, joinedAt: '2026-12-01T12:00:00Z' },
  { userId: 'user-2', name: 'Bia Mem', email: 'bia@exemplo.com', role: 'membro' as Role, joinedAt: '2026-12-01T12:00:00Z' }
];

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
    ...overrides
  };
}

function monthlyWithPending(): MonthlyFeesSummaryResponse {
  return {
    month: '2027-01',
    paymentFrequency: 'mensal',
    dueDay: 10,
    dueDate: '2027-01-10',
    monthlyTargetCents: 20000,
    baseAmountCents: 10000,
    paidCents: 0,
    remainingCents: 20000,
    fees: [
      { userId: 'user-2', name: 'Bia Mem', role: 'membro', amountCents: 10000, status: 'PENDING', paidAt: null }
    ]
  };
}

describe('Rachas — gestão de papel e baixa mensal (CORR1-FE-ROLE)', () => {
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
      if (req.request.url.endsWith('/api/teams')) req.flush({ teams: [] });
      else if (req.request.url.endsWith('/monthly-fees')) req.flush(monthlyWithPending());
      else if (req.request.url.endsWith('/members')) req.flush({ members: baseMembers });
      else if (req.request.url.endsWith('/externals')) req.flush({ externals: [] });
      else req.flush({ items: [], accounts: [], games: [] });
    }
    httpMock.verify();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  function host(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function flushGets(teams: Team[], monthly?: MonthlyFeesSummaryResponse): void {
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      const url = req.request.url;
      if (url.endsWith('/api/teams')) req.flush({ teams });
      else if (url.includes('/monthly-fees')) req.flush(monthly ?? monthlyWithPending());
      else if (url.includes('/payment-tasks')) req.flush({ items: [] });
      else if (url.endsWith('/games')) req.flush({ games: [] });
      else if (url.endsWith('/members')) req.flush({ members: baseMembers });
      else if (url.endsWith('/venue-accounts')) req.flush({ accounts: [], highlight: null, overdueCount: 0 });
      else req.flush({ externals: [] });
    }
  }

  async function mount(teams: Team[], monthly?: MonthlyFeesSummaryResponse): Promise<void> {
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    for (let i = 0; i < 6; i++) {
      flushGets(teams, monthly);
      await new Promise((resolve) => setTimeout(resolve, 0));
      fixture.detectChanges();
    }
    await fixture.whenStable();
    fixture.detectChanges();
  }

  function rowByName(name: string): HTMLElement {
    const rows = host().querySelector('app-members-table')
      ? Array.from(host().querySelectorAll<HTMLElement>('app-members-table tr.member-row'))
      : Array.from(host().querySelectorAll<HTMLElement>('.members-list li'));
    const row = rows.find((item) => item.textContent?.includes(name));
    if (!row) throw new Error(`Linha não encontrada: ${name}`);
    return row;
  }

  function selectFor(name: string): HTMLSelectElement {
    const select = rowByName(name).querySelector<HTMLSelectElement>('.member-role-select');
    if (!select) throw new Error(`Seletor não encontrado para ${name}`);
    return select;
  }

  function changeRole(select: HTMLSelectElement, role: string): void {
    select.value = role;
    select.dispatchEvent(new Event('change', { bubbles: true }));
    fixture.detectChanges();
  }

  it('presidente vê .member-role-select com opções corretas; tesoureira e membro não veem', async () => {
    await mount([makeTeam({ role: 'presidente' })]);
    const select = selectFor('Bia Mem');
    expect(select.getAttribute('aria-label')).toContain('Papel');
    const options = Array.from(select.options);
    expect(options.map((o) => o.value)).toEqual(['presidente', 'tesoureira', 'membro']);
    expect(options.map((o) => o.textContent?.trim())).toEqual(['Presidente', 'Tesoureira', 'Membro']);

    TestBed.inject(TeamContext).selectTeam('team-tes');
    await mount([makeTeam({ id: 'team-tes', role: 'tesoureira' })]);
    expect(host().querySelector('.member-role-select')).toBeNull();

    TestBed.inject(TeamContext).selectTeam('team-mem');
    await mount([makeTeam({ id: 'team-mem', role: 'membro' })]);
    expect(host().querySelector('.member-role-select')).toBeNull();
  }, 15000);

  it('promove membro a tesoureira via PATCH, atualiza badge e select sem mutar array antigo', async () => {
    await mount([makeTeam({ role: 'presidente' })]);
    const select = selectFor('Bia Mem');
    changeRole(select, 'tesoureira');

    expect(select.disabled).toBe(true);
    const patch = httpMock.expectOne((r) => r.method === 'PATCH' && r.url === '/api/teams/team-a/members/user-2/role');
    expect(patch.request.body).toEqual({ role: 'tesoureira' });
    patch.flush({ ...baseMembers[1], role: 'tesoureira' });
    await fixture.whenStable();
    flushGets([makeTeam({ role: 'presidente' })]);
    await fixture.whenStable();
    fixture.detectChanges();

    expect(selectFor('Bia Mem').disabled).toBe(false);
    expect(selectFor('Bia Mem').value).toBe('tesoureira');
    expect(rowByName('Bia Mem').querySelector('.role-badge')?.textContent?.trim()).toBe('Tesoureira');
    expect(host().textContent).toContain('Papel de Bia Mem atualizado');
  });

  it('409 LAST_PRESIDENT_REQUIRED exibe role="alert" e reverte select para papel atual', async () => {
    await mount([makeTeam({ role: 'presidente' })]);
    const select = selectFor('Ana Pres');
    changeRole(select, 'membro');

    const patch = httpMock.expectOne((r) => r.method === 'PATCH' && r.url.endsWith('/members/user-1/role'));
    patch.flush(
      { error: { code: 'LAST_PRESIDENT_REQUIRED', message: 'LAST_PRESIDENT_REQUIRED' } },
      { status: 409, statusText: 'Conflict' }
    );
    await fixture.whenStable();
    fixture.detectChanges();

    const alert = host().querySelector('.members-block [role="alert"]');
    expect(alert?.textContent).toContain('Não é possível rebaixar o último presidente');
    expect(selectFor('Ana Pres').value).toBe('presidente');
    expect(rowByName('Ana Pres').querySelector('.role-badge')?.textContent?.trim()).toBe('Presidente');
    expect(httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/api/teams'))).toHaveLength(0);
  });

  it('403 no PATCH exibe role="alert", reverte select e reabilita seletor', async () => {
    await mount([makeTeam({ role: 'presidente' })]);
    const select = selectFor('Bia Mem');
    changeRole(select, 'tesoureira');

    httpMock.expectOne((r) => r.method === 'PATCH')
      .flush({ error: { code: 'FORBIDDEN', message: 'Sem permissão para alterar papel.' } }, { status: 403, statusText: 'Forbidden' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(host().querySelector('.members-block [role="alert"]')?.textContent?.trim()).toBe('Sem permissão para alterar papel.');
    expect(selectFor('Bia Mem').value).toBe('membro');
    expect(selectFor('Bia Mem').disabled).toBe(false);
    expect(rowByName('Bia Mem').querySelector('.role-badge')?.textContent?.trim()).toBe('Membro');
  });

  for (const role of ['presidente', 'tesoureira', 'membro'] as const) {
    it(`botão Dar baixa da tabela ${role === 'membro' ? 'não aparece' : 'aparece'} para ${role} em modo mensal com pendência`, async () => {
      await mount([makeTeam({ role, paymentFrequency: 'mensal' })], monthlyWithPending());
      const settleIcons = host().querySelectorAll('app-members-table button[aria-label="Dar baixa na mensalidade de Bia Mem"]');
      expect(settleIcons).toHaveLength(role === 'membro' ? 0 : 1);
    }, 15000);
  }

  function tableRoleSelectFor(name: string): HTMLSelectElement {
    const select = rowByName(name).querySelector<HTMLSelectElement>('select.role-select');
    if (!select) throw new Error(`role-select não encontrado para ${name}`);
    return select;
  }

  it('mensal usa select.role-select da MembersTable para promover membro via PATCH e atualizar papel', async () => {
    const monthlyAll: MonthlyFeesSummaryResponse = {
      ...monthlyWithPending(),
      fees: [
        { userId: 'user-1', name: 'Ana Pres', role: 'presidente', amountCents: 10000, status: 'PENDING', paidAt: null },
        { userId: 'user-2', name: 'Bia Mem', role: 'membro', amountCents: 10000, status: 'PENDING', paidAt: null }
      ]
    };
    await mount([makeTeam({ role: 'presidente', paymentFrequency: 'mensal' })], monthlyAll);
    expect(rowByName('Bia Mem')).not.toBeNull();
    const select = tableRoleSelectFor('Bia Mem');
    changeRole(select, 'tesoureira');

    const patch = httpMock.expectOne((r) => r.method === 'PATCH' && r.url === '/api/teams/team-a/members/user-2/role');
    expect(patch.request.body).toEqual({ role: 'tesoureira' });
    patch.flush({ ...baseMembers[1], role: 'tesoureira' });
    for (let i = 0; i < 4; i++) {
      flushGets([makeTeam({ role: 'presidente', paymentFrequency: 'mensal' })], monthlyAll);
      await new Promise((resolve) => setTimeout(resolve, 0));
      fixture.detectChanges();
    }
    await fixture.whenStable();
    fixture.detectChanges();

    expect(tableRoleSelectFor('Bia Mem').value).toBe('tesoureira');
    expect(rowByName('Bia Mem').querySelector('.role-label')?.textContent?.trim()).toBe('Tesoureira');
    expect(host().textContent).toContain('Papel de Bia Mem atualizado');
  });

  it('mensal 409 LAST_PRESIDENT_REQUIRED exibe role="alert" e mantém papel presidente na tabela', async () => {
    const monthlyAna: MonthlyFeesSummaryResponse = {
      ...monthlyWithPending(),
      fees: [{ userId: 'user-1', name: 'Ana Pres', role: 'presidente', amountCents: 10000, status: 'PENDING', paidAt: null }]
    };
    await mount([makeTeam({ role: 'presidente', paymentFrequency: 'mensal' })], monthlyAna);

    changeRole(tableRoleSelectFor('Ana Pres'), 'membro');
    httpMock.expectOne((r) => r.method === 'PATCH' && r.url.endsWith('/members/user-1/role'))
      .flush({ error: { code: 'LAST_PRESIDENT_REQUIRED', message: 'LAST_PRESIDENT_REQUIRED' } }, { status: 409, statusText: 'Conflict' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(host().querySelector('.members-block [role="alert"]')?.textContent).toContain('Não é possível rebaixar o último presidente');
    expect(rowByName('Ana Pres').querySelector('.role-label')?.textContent?.trim()).toBe('Presidente');
  });
});
