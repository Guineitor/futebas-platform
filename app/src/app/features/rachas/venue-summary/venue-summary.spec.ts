import { provideZonelessChangeDetection, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../../core/auth/auth.service';
import { TeamContext } from '../../../core/team/team-context';
import { Role, Team } from '../../../core/team/team.model';
import { VenueSummaryCard } from './venue-summary';
import { VenueMonthlyAccount, VenueAccountsResponse } from './venue-summary.model';

function makeTeam(role: Role, lockedAt: string | null = null): Team {
  return {
    id: 'team-a',
    name: 'Racha Âncora',
    kind: 'racha_ancora',
    weekday: 'sábado',
    startTime: '20:00',
    venueName: 'Arena Central',
    rentAmountCents: 15000,
    welcomeText: '',
    inviteCode: 'ANCHOR9',
    role,
    createdBy: 'user-1',
    createdAt: '2026-12-01T12:00:00Z',
    paymentFrequency: 'mensal',
    lockedAt
  };
}

function account(overrides: Partial<VenueMonthlyAccount> = {}): VenueMonthlyAccount {
  return {
    id: 'va-1',
    teamId: 'team-a',
    referenceMonth: '2026-12',
    amountCents: 15000,
    dueDate: '2026-12-05',
    status: 'PENDING',
    paidAt: null,
    isOverdue: true,
    ...overrides
  };
}

describe('VenueSummaryCard', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<VenueSummaryCard>;
  let activeTeamId: ReturnType<typeof signal<string | null>>;
  let activeRole: ReturnType<typeof signal<Role | null>>;
  let activeTeam: ReturnType<typeof signal<Team | null>>;

  function setup(role: Role = 'presidente', team: Team = makeTeam(role)): void {
    localStorage.clear();
    activeTeamId = signal<string | null>('team-a');
    activeRole = signal<Role | null>(role);
    activeTeam = signal<Team | null>(team);
    TestBed.configureTestingModule({
      imports: [VenueSummaryCard],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } },
        {
          provide: TeamContext,
          useValue: { activeTeamId, activeRole, activeTeam }
        }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  }

  afterEach(() => {
    httpMock.verify();
    localStorage.clear();
  });

  function host(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function card(): HTMLElement | null {
    return host().querySelector<HTMLElement>('.venue-account-card');
  }

  function buttonByText(text: string): HTMLButtonElement | undefined {
    return Array.from(host().querySelectorAll<HTMLButtonElement>('button'))
      .find((btn) => btn.textContent?.trim() === text);
  }

  async function tick(times = 3): Promise<void> {
    for (let i = 0; i < times; i++) {
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
  }

  async function mountAndFlush(response: VenueAccountsResponse, teamId = 'team-a'): Promise<void> {
    fixture = TestBed.createComponent(VenueSummaryCard);
    fixture.detectChanges();
    await tick();
    const req = httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === `/api/teams/${teamId}/venue-accounts`
    );
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush(response);
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('exibe vencida em vermelho com rótulo Vencida, valor BRL e vencimento dd/MM/yyyy', async () => {
    setup();
    await mountAndFlush({ accounts: [account()], highlight: account(), overdueCount: 1 });

    expect(card()?.getAttribute('data-tone')).toBe('red');
    expect(card()?.classList.contains('tone-red')).toBe(true);
    expect(card()?.querySelector('.status-badge')?.textContent?.trim()).toBe('Vencida');
    expect(card()?.querySelector('.value-amount')?.textContent?.trim()).toBe('R$ 150,00');
    expect(card()?.querySelector('.due-label')?.textContent?.trim()).toBe('Vencimento: 05/12/2026');
  });

  it('exibe mensalidade a vencer em azul com rótulo A vencer', async () => {
    setup();
    const open = account({ isOverdue: false, dueDate: '2027-01-10' });
    await mountAndFlush({ accounts: [open], highlight: open, overdueCount: 0 });

    expect(card()?.getAttribute('data-tone')).toBe('blue');
    expect(card()?.classList.contains('tone-blue')).toBe(true);
    expect(card()?.querySelector('.status-badge')?.textContent?.trim()).toBe('A vencer');
  });

  it('exibe paga em verde com rótulo Paga e botão Estornar para presidente/tesoureira', async () => {
    setup('tesoureira', makeTeam('tesoureira'));
    const paid = account({ status: 'PAID', paidAt: '2026-12-05T12:00:00Z' });
    await mountAndFlush({ accounts: [paid], highlight: paid, overdueCount: 0 });

    expect(card()?.getAttribute('data-tone')).toBe('green');
    expect(card()?.classList.contains('tone-green')).toBe(true);
    expect(card()?.querySelector('.status-badge')?.textContent?.trim()).toBe('Paga');
    expect(buttonByText('Estornar')).toBeDefined();
    expect(buttonByText('Pagar racha')).toBeUndefined();
  });

  it('mostra a mais antiga e contador textual quando há várias vencidas', async () => {
    setup();
    const oldest = account({ id: 'va-old', dueDate: '2026-10-05' });
    await mountAndFlush({ accounts: [oldest], highlight: oldest, overdueCount: 3 });

    expect(card()?.querySelector('.due-label')?.textContent).toContain('05/10/2026');
    const counter = host().querySelector<HTMLElement>('[data-testid="overdue-count"]');
    expect(counter?.textContent).toContain('3');
  });

  it('oculta botões para role membro e em racha com lockedAt', async () => {
    setup('membro', makeTeam('membro'));
    const paid = account({ status: 'PAID' });
    await mountAndFlush({ accounts: [paid], highlight: paid, overdueCount: 0 });
    expect(buttonByText('Estornar')).toBeUndefined();
    expect(buttonByText('Pagar racha')).toBeUndefined();

    fixture.destroy();
    TestBed.resetTestingModule();
    setup('presidente', makeTeam('presidente', '2026-12-20T00:00:00Z'));
    await mountAndFlush({ accounts: [account()], highlight: account(), overdueCount: 1 });
    expect(buttonByText('Pagar racha')).toBeUndefined();
  });

  it('Pagar racha trava durante o POST, mantém verde sem novo GET, atualiza contador e emite changed', async () => {
    setup();
    let changedCount = 0;
    fixture = TestBed.createComponent(VenueSummaryCard);
    fixture.componentInstance.changed.subscribe(() => { changedCount++; });
    fixture.detectChanges();
    await tick();
    httpMock.expectOne('/api/teams/team-a/venue-accounts').flush({
      accounts: [account()], highlight: account(), overdueCount: 3
    } satisfies VenueAccountsResponse);
    await fixture.whenStable();
    fixture.detectChanges();

    const payBtn = buttonByText('Pagar racha')!;
    payBtn.click();
    fixture.detectChanges();
    expect(payBtn.disabled).toBe(true);

    payBtn.click();
    const posts = httpMock.match((r) => r.method === 'POST');
    expect(posts).toHaveLength(1);
    expect(posts[0].request.url).toBe('/api/teams/team-a/venue-accounts/va-1/settle');
    expect(posts[0].request.body).toEqual({});

    posts[0].flush({
      account: account({ status: 'PAID', paidAt: '2026-12-30T12:00:00Z' }),
      overdueCount: 2
    });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(card()?.getAttribute('data-tone')).toBe('green');
    expect(card()?.querySelector('.status-badge')?.textContent?.trim()).toBe('Paga');
    expect(buttonByText('Estornar')?.disabled).toBe(false);
    expect(host().querySelector('[data-testid="overdue-count"]')?.textContent).toContain('2');
    expect(changedCount).toBe(1);
    expect(httpMock.match((r) => r.method === 'GET')).toHaveLength(0);
  });

  it('Estornar volta o card pago para vermelho quando resposta é PENDING vencida', async () => {
    setup();
    const paid = account({ status: 'PAID', paidAt: '2026-12-05T12:00:00Z' });
    await mountAndFlush({ accounts: [paid], highlight: paid, overdueCount: 0 });

    buttonByText('Estornar')!.click();
    fixture.detectChanges();
    const post = httpMock.expectOne('/api/teams/team-a/venue-accounts/va-1/reverse');
    expect(post.request.method).toBe('POST');
    post.flush({ account: account(), overdueCount: 1 });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(card()?.getAttribute('data-tone')).toBe('red');
    expect(card()?.querySelector('.status-badge')?.textContent?.trim()).toBe('Vencida');
    expect(buttonByText('Pagar racha')).toBeDefined();
  });

  it('exibe mensagem de erro amigável em 403 e 409 TEAM_LOCKED e libera busy', async () => {
    setup();
    await mountAndFlush({ accounts: [account()], highlight: account(), overdueCount: 1 });

    buttonByText('Pagar racha')!.click();
    httpMock.expectOne((r) => r.method === 'POST').flush(
      { error: { code: 'FORBIDDEN_ROLE', message: 'forbidden' } },
      { status: 403, statusText: 'Forbidden' }
    );
    await fixture.whenStable();
    fixture.detectChanges();
    expect(host().querySelector('p.alert-text[role="alert"]')?.textContent?.trim())
      .toBe('Sem permissão: apenas presidente ou tesoureira podem dar baixa ou estornar.');
    expect(buttonByText('Pagar racha')?.disabled).toBe(false);

    buttonByText('Pagar racha')!.click();
    httpMock.expectOne((r) => r.method === 'POST').flush(
      { error: { code: 'TEAM_LOCKED', message: 'locked' } },
      { status: 409, statusText: 'Conflict' }
    );
    await fixture.whenStable();
    fixture.detectChanges();
    expect(host().querySelector('p.alert-text[role="alert"]')?.textContent?.trim())
      .toBe('Racha encerrado: somente leitura.');
  });

  it('troca de activeTeamId dispara novo GET e limpa overrides do pagamento anterior', async () => {
    setup();
    await mountAndFlush({ accounts: [account()], highlight: account(), overdueCount: 2 });

    buttonByText('Pagar racha')!.click();
    httpMock.expectOne((r) => r.method === 'POST').flush({
      account: account({ status: 'PAID' }), overdueCount: 1
    });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(card()?.getAttribute('data-tone')).toBe('green');

    activeTeamId.set('team-b');
    fixture.detectChanges();
    await tick();
    const nextAccount = account({ id: 'va-next', teamId: 'team-b', dueDate: '2027-01-05', isOverdue: false });
    httpMock.expectOne('/api/teams/team-b/venue-accounts').flush({
      accounts: [nextAccount], highlight: nextAccount, overdueCount: 0
    });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(card()?.getAttribute('data-tone')).toBe('blue');
    expect(card()?.querySelector('.due-label')?.textContent).toContain('05/01/2027');
  });

  it('exibe erro de carregamento quando o GET falha', async () => {
    setup();
    fixture = TestBed.createComponent(VenueSummaryCard);
    fixture.detectChanges();
    await tick();
    httpMock.expectOne('/api/teams/team-a/venue-accounts').flush(
      { error: { message: 'erro' } }, { status: 500, statusText: 'Server Error' }
    );
    await fixture.whenStable();
    fixture.detectChanges();

    expect(host().querySelector('p.alert-text[role="alert"]')?.textContent?.trim())
      .toBe('Não foi possível carregar a mensalidade da quadra.');
  });
});
