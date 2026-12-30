import { computed, provideZonelessChangeDetection, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../../core/auth/auth.service';
import { TeamContext } from '../../../core/team/team-context';
import { Role, Team } from '../../../core/team/team.model';
import { GameAvulso } from './avulsos.model';
import { JogoAvulsos } from './jogo-avulsos';

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-1', name: 'Racha Mensal', kind: 'racha_ancora', weekday: 'quarta', startTime: '20:00',
    venueName: 'Arena Central', rentAmountCents: 20000, welcomeText: '', inviteCode: 'ANCHOR9',
    role: 'presidente', paymentFrequency: 'mensal', createdBy: 'user-1',
    createdAt: '2026-12-28T12:00:00Z', ...overrides
  };
}

function makeAvulso(overrides: Partial<GameAvulso> = {}): GameAvulso {
  return {
    id: 'av-1', gameId: 'game-1', name: 'Patrícia', isFirstTime: true, amountCents: 3550,
    status: 'PENDING', paidAt: null, createdAt: '2027-01-10T12:00:00Z', ...overrides
  };
}

describe('JogoAvulsos', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<JogoAvulsos>;
  let teamState: ReturnType<typeof signal<Team | null>>;
  let roleState: ReturnType<typeof signal<Role>>;

  beforeEach(() => {
    teamState = signal<Team | null>(makeTeam());
    roleState = signal<Role>('presidente');
    TestBed.configureTestingModule({
      imports: [JogoAvulsos],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } },
        {
          provide: TeamContext,
          useValue: {
            activeTeamId: computed(() => teamState()?.id ?? null),
            activeTeam: teamState.asReadonly(),
            activeRole: computed(() => roleState())
          }
        }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
    vi.restoreAllMocks();
  });

  function el(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function text(): string {
    return el().textContent ?? '';
  }

  function buttonWithText(label: string, root: ParentNode = el()): HTMLButtonElement {
    const found = Array.from(root.querySelectorAll('button'))
      .find((b) => b.textContent?.includes(label));
    if (!found) throw new Error(`Botão não encontrado: ${label}`);
    return found;
  }

  async function mountAndFlush(list: GameAvulso[] = [], gameId = 'game-1'): Promise<void> {
    fixture = TestBed.createComponent(JogoAvulsos);
    fixture.componentRef.setInput('gameId', gameId);
    fixture.componentRef.setInput('referenceDate', '15/01/2027');
    fixture.detectChanges();
    const get = httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === `/api/teams/team-1/games/${gameId}/avulsos`
    );
    expect(get.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    get.flush({ avulsos: list });
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function typeInto(selector: string, value: string): Promise<void> {
    const input = el().querySelector<HTMLInputElement>(selector);
    if (!input) throw new Error(`Input não encontrado: ${selector}`);
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
  }

  it('renderiza lista com nome, selo 1ª vez, valor BRL, badges e estado vazio', async () => {
    await mountAndFlush([
      makeAvulso({ name: 'Patrícia', isFirstTime: true, amountCents: 3550, status: 'PENDING' }),
      makeAvulso({ id: 'av-2', name: 'Joana', isFirstTime: false, amountCents: 4000, status: 'PAID' })
    ]);
    const items = el().querySelectorAll('.avulso-item');
    expect(items).toHaveLength(2);
    expect(items[0].textContent).toContain('Patrícia');
    expect(items[0].textContent).toContain('1ª vez');
    expect(items[0].textContent).toContain('R$ 35,50');
    expect(items[0].textContent).toContain('Pendente');
    expect(items[1].textContent).not.toContain('1ª vez');
    expect(items[1].textContent).toContain('Pago');

    fixture.destroy();
    await mountAndFlush([]);
    expect(text()).toContain('Nenhum avulso adicionado ainda.');
  });

  it('mostra loading e loadError com Tentar novamente que recarrega', async () => {
    fixture = TestBed.createComponent(JogoAvulsos);
    fixture.componentRef.setInput('gameId', 'game-1');
    fixture.componentRef.setInput('referenceDate', '15/01/2027');
    fixture.detectChanges();
    expect(el().querySelector('[role="status"]')?.textContent).toContain('Carregando avulsos');
    httpMock.expectOne('/api/teams/team-1/games/game-1/avulsos')
      .flush({ error: { message: 'falha' } }, { status: 500, statusText: 'Error' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el().querySelector('[role="alert"]')?.textContent).toContain('Não foi possível carregar');

    buttonWithText('Tentar novamente').click();
    httpMock.expectOne('/api/teams/team-1/games/game-1/avulsos').flush({ avulsos: [makeAvulso()] });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text()).toContain('Patrícia');
  });

  it('em racha diaria não renderiza nada e não faz requests', async () => {
    teamState.set(makeTeam({ paymentFrequency: 'diaria' }));
    fixture = TestBed.createComponent(JogoAvulsos);
    fixture.componentRef.setInput('gameId', 'game-1');
    fixture.componentRef.setInput('referenceDate', '15/01/2027');
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text().trim()).toBe('');
    expect(el().querySelector('section')).toBeNull();
    httpMock.expectNone(() => true);
  });

  it('modal valida nome trimado entre 2 e 80 chars e só envia POST válido com nome trimado', async () => {
    await mountAndFlush([]);
    buttonWithText('Adicionar avulso').click();
    await fixture.whenStable();
    fixture.detectChanges();
    const dialog = el().querySelector('[role="dialog"]');
    expect(dialog?.getAttribute('aria-modal')).toBe('true');
    expect(dialog?.getAttribute('aria-labelledby')).toBe('avulso-modal-title');
    expect(dialog?.textContent).toContain('Adicionar avulso ao próximo jogo');
    expect(dialog?.textContent).not.toContain('Acolhimento:');

    await typeInto('#avulso-name', ' J ');
    buttonWithText('Adicionar', dialog!).click();
    await fixture.whenStable();
    fixture.detectChanges();
    httpMock.expectNone((r) => r.method === 'POST');
    expect(dialog!.textContent).toContain('entre 2 e 80');
    expect(el().querySelector('[role="dialog"]')).not.toBeNull();

    await typeInto('#avulso-name', ' Jo ');
    buttonWithText('Adicionar', dialog!).click();
    await fixture.whenStable();
    const post = httpMock.expectOne(
      (r) => r.method === 'POST' && r.url === '/api/teams/team-1/games/game-1/avulsos'
    );
    expect(post.request.body).toEqual({ name: 'Jo', isFirstTime: false });
    post.flush(makeAvulso({ name: 'Jo', isFirstTime: false }), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    httpMock.expectOne('/api/teams/team-1/games/game-1/avulsos').flush({
      avulsos: [makeAvulso({ name: 'Jo do Servidor', isFirstTime: false })]
    });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el().querySelector('[role="dialog"]')).toBeNull();
    expect(text()).toContain('Jo do Servidor');
  });

  it('checkbox É a primeira vez jogando mostra acolhimento e envia isFirstTime true', async () => {
    await mountAndFlush([]);
    buttonWithText('Adicionar avulso').click();
    await fixture.whenStable();
    fixture.detectChanges();

    el().querySelector<HTMLInputElement>('#avulso-first-time')?.click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text()).toContain('É a primeira vez jogando');
    expect(text()).toContain('Acolhimento:');

    await typeInto('#avulso-name', 'Marina');
    buttonWithText('Adicionar', el().querySelector('[role="dialog"]')!).click();
    await fixture.whenStable();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/avulsos'));
    expect(post.request.body).toEqual({ name: 'Marina', isFirstTime: true });
    post.flush(makeAvulso({ name: 'Marina' }), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    httpMock.expectOne((r) => r.method === 'GET' && r.url.endsWith('/avulsos')).flush({
      avulsos: [makeAvulso({ name: 'Marina' })]
    });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el().querySelector('[role="dialog"]')).toBeNull();
    expect(text()).toContain('Marina');
  });

  it('erro 409 exibe role=alert no modal, mantém dados digitados e não fecha nem recarrega', async () => {
    await mountAndFlush([]);
    buttonWithText('Adicionar avulso').click();
    await fixture.whenStable();
    fixture.detectChanges();
    await typeInto('#avulso-name', 'Patrícia');

    buttonWithText('Adicionar', el().querySelector('[role="dialog"]')!).click();
    await fixture.whenStable();
    httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/avulsos')).flush(
      { error: { code: 'AVULSO_EXISTS', message: 'Já existe avulso com este nome no jogo.' } },
      { status: 409, statusText: 'Conflict' }
    );
    await fixture.whenStable();
    fixture.detectChanges();

    const dialog = el().querySelector('[role="dialog"]');
    expect(dialog).not.toBeNull();
    expect(dialog?.querySelector('p[role="alert"]')?.textContent).toContain(
      'Já existe avulso com este nome no jogo.'
    );
    expect(dialog?.querySelector<HTMLInputElement>('#avulso-name')?.value).toBe('Patrícia');
    httpMock.expectNone((r) => r.method === 'GET');

    buttonWithText('Cancelar', dialog!).click();
    fixture.detectChanges();
    expect(el().querySelector('[role="dialog"]')).toBeNull();
  });

  for (const role of ['presidente', 'tesoureira', 'membro'] as const) {
    it(`matriz RBAC para ${role}: cobrar e Dar baixa só para presidente/tesoureira em PENDING`, async () => {
      roleState.set(role);
      await mountAndFlush([
        makeAvulso({ id: 'av-p', name: 'Pendente Pessoa', status: 'PENDING' }),
        makeAvulso({ id: 'av-paid', name: 'Paga Pessoa', status: 'PAID', paidAt: '2027-01-10T13:00:00Z' })
      ]);
      const items = el().querySelectorAll('.avulso-item');
      const canManage = role === 'presidente' || role === 'tesoureira';
      expect(items[0].querySelectorAll('app-charge-button')).toHaveLength(canManage ? 1 : 0);
      expect(items[0].querySelectorAll('.settle-btn')).toHaveLength(canManage ? 1 : 0);
      expect(items[1].querySelectorAll('app-charge-button')).toHaveLength(0);
      expect(items[1].querySelectorAll('.settle-btn')).toHaveLength(0);
      if (canManage) {
        const chargeBtn = items[0].querySelector('app-charge-button');
        expect(chargeBtn?.querySelector('button[aria-label^="Cobrar pagamento"]')).not.toBeNull();
        expect(chargeBtn?.querySelector('svg.lucide-hand-coins, svg')).not.toBeNull();
      }
    });
  }

  for (const role of ['presidente', 'tesoureira'] as const) {
    it(`Dar baixa por ${role} bloqueia duplo clique e só vira Pago após POST e GET atualizados`, async () => {
      roleState.set(role);
      await mountAndFlush([makeAvulso({ id: 'av-1', status: 'PENDING' })]);

      const btn = buttonWithText('Dar baixa');
      btn.click();
      btn.click();
      await fixture.whenStable();
      const post = httpMock.expectOne(
        (r) => r.method === 'POST' && r.url === '/api/teams/team-1/avulsos/av-1/settle'
      );
      expect(post.request.body).toEqual({});
      expect(post.request.headers.get('Authorization')).toBe('Bearer jwt-token');

      post.flush({
        id: 'av-1', gameId: 'game-1', amountCents: 3550, status: 'PAID',
        paidAt: '2027-01-10T14:00:00Z'
      });
      await fixture.whenStable();
      fixture.detectChanges();

      // Antes do GET responder, a UI continua mostrando Pendente e botões bloqueados.
      const rowBefore = el().querySelector('.avulso-item')!;
      expect(rowBefore.textContent).toContain('Pendente');
      expect(rowBefore.textContent).not.toContain('Pago');
      expect(rowBefore.querySelector<HTMLButtonElement>('.settle-btn')?.disabled).toBe(true);

      httpMock.expectOne((r) => r.method === 'GET' && r.url.endsWith('/avulsos')).flush({
        avulsos: [makeAvulso({ id: 'av-1', status: 'PAID', paidAt: '2027-01-10T14:00:00Z' })]
      });
      await fixture.whenStable();
      fixture.detectChanges();

      const rowAfter = el().querySelector('.avulso-item')!;
      expect(rowAfter.textContent).toContain('Pago');
      expect(rowAfter.querySelector('app-charge-button')).toBeNull();
      expect(rowAfter.querySelector('.settle-btn')).toBeNull();
    });
  }

  it('erro 403 no Dar baixa exibe role=alert e mantém Pendente após recarregar GET real', async () => {
    await mountAndFlush([makeAvulso({ id: 'av-1', status: 'PENDING' })]);
    buttonWithText('Dar baixa').click();
    await fixture.whenStable();
    httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/settle')).flush(
      { error: { code: 'FORBIDDEN_ROLE', message: 'Sem permissão para dar baixa.' } },
      { status: 403, statusText: 'Forbidden' }
    );
    await fixture.whenStable();
    httpMock.expectOne((r) => r.method === 'GET' && r.url.endsWith('/avulsos')).flush({
      avulsos: [makeAvulso({ id: 'av-1', status: 'PENDING' })]
    });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el().querySelector('p[role="alert"]')?.textContent).toContain('Sem permissão para dar baixa.');
    const row = el().querySelector('.avulso-item')!;
    expect(row.textContent).toContain('Pendente');
    expect(row.querySelector('app-charge-button')).not.toBeNull();
    expect(row.querySelector<HTMLButtonElement>('.settle-btn')?.disabled).toBe(false);
  });
});
