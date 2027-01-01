import { Component, provideZonelessChangeDetection, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { App } from './app';
import { AUTH_CONFIG } from './core/auth/auth.config';
import { AuthService } from './core/auth/auth.service';
import { STORAGE_KEYS } from './core/constants/storage-keys';
import { TeamContext } from './core/team/team-context';
import { Team } from './core/team/team.model';
import { Jogo } from './features/jogo/jogo';
import { Caixa } from './features/caixa/caixa';
import { Tarefas } from './features/tarefas/tarefas';

@Component({ selector: 'app-jogo', template: '<p>Stub Jogo</p>' })
class StubJogo {}

@Component({ selector: 'app-caixa', template: '<p>Stub Caixa</p>' })
class StubCaixa {}

@Component({ selector: 'app-tarefas', template: '<p>Stub Tarefas</p>' })
class StubTarefas {}

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-1',
    name: 'Racha das Quartas',
    kind: 'racha_ancora',
    weekday: 'quarta',
    startTime: '20:00',
    venueName: 'Arena Central',
    rentAmountCents: 12000,
    welcomeText: '',
    inviteCode: 'ABCD12',
    role: 'presidente',
    createdBy: 'u1',
    createdAt: '2026-01-01T00:00:00Z',
    ...overrides
  };
}

const fakeTeam = makeTeam();
const secondTeam = makeTeam({ id: 'team-2', name: 'Racha de Sábado', role: 'membro', inviteCode: 'EFGH34' });

describe('App shell MVP', () => {
  let httpMock: HttpTestingController;

  beforeEach(() => {
    localStorage.clear();
    TestBed.resetTestingModule();
  });

  afterEach(() => {
    flushPending();
    flushAfterEachExtras();
    httpMock.verify();
    localStorage.clear();
    TestBed.resetTestingModule();
  });

  function setupApp(isAuthenticated: boolean, onboardingDone: boolean) {
    if (onboardingDone) {
      localStorage.setItem(
        STORAGE_KEYS.profile,
        JSON.stringify({ name: 'Ana', method: 'email', contact: 'ana@exemplo.com', club: 'FC', role: 'Membro', verified: true })
      );
    }
    const authMock = {
      initializing: signal(false),
      isAuthenticated: signal(isAuthenticated),
      user: signal(isAuthenticated ? { id: 'u1', email: 'ana@exemplo.com', name: 'Ana', avatarUrl: '', provider: 'email' } : null),
      getAccessToken: () => 'jwt-token',
      refresh: () => Promise.resolve('jwt-token'),
      logout: vi.fn(async () => { authMock.isAuthenticated.set(false); })
    };

    TestBed.overrideComponent(App, {
      remove: { imports: [Jogo, Caixa, Tarefas] },
      add: { imports: [StubJogo, StubCaixa, StubTarefas] }
    });
    TestBed.configureTestingModule({
      imports: [App],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: authMock },
        { provide: AUTH_CONFIG, useValue: { googleClientId: '', appleClientId: '', appleRedirectUri: '' } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
    return authMock;
  }

  function flushPending(teams: Team[] = []): void {
    httpMock.match(() => true).forEach((req) => {
      if (req.cancelled) return;
      if (req.request.method === 'POST' && req.request.url.endsWith('/api/teams')) return;
      if (req.request.url.endsWith('/members')) {
        req.flush({ members: [] });
      } else if (req.request.url.includes('/externals')) {
        req.flush({ externals: [] });
      } else if (req.request.url.endsWith('/monthly-fees')) {
        req.flush({ month: '2027-01', paymentFrequency: 'mensal', dueDay: null, dueDate: null, monthlyTargetCents: 0, baseAmountCents: 0, paidCents: 0, remainingCents: 0, fees: [] });
      } else if (req.request.url.endsWith('/venue-accounts')) {
        req.flush({ accounts: [], highlight: null, overdueCount: 0 });
      } else if (req.request.url.includes('/charges')) {
        req.flush({ gameId: 'game-1', rentAmountCents: 0, charges: [] });
      } else if (req.request.url.includes('/games')) {
        req.flush({ games: [] });
      } else if (req.request.method === 'GET' && req.request.url.endsWith('/api/teams')) {
        req.flush({ teams });
      } else {
        req.flush({});
      }
    });
  }

  function flushAfterEachExtras(): void {
    httpMock.match(() => true).forEach((req) => {
      if (req.cancelled) return;
      if (req.request.method === 'GET' && req.request.url.includes('/payment-tasks')) {
        req.flush({ items: [] });
      } else if (req.request.url.endsWith('/games/ensure-next')) {
        req.flush({ games: [] });
      } else if (req.request.method === 'GET' && req.request.url.includes('/avulsos')) {
        req.flush({ avulsos: [] });
      } else if (req.request.method === 'GET' && req.request.url.endsWith('/venue-accounts')) {
        req.flush({ accounts: [], highlight: null, overdueCount: 0 });
      }
    });
  }

  async function settle(fixture: ComponentFixture<App>, teams: Team[] = []): Promise<void> {
    for (let i = 0; i < 8; i++) {
      flushPending(teams);
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    fixture.detectChanges();
  }

  function el(fixture: ComponentFixture<App>): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function subTabButtons(fixture: ComponentFixture<App>): HTMLButtonElement[] {
    return Array.from(el(fixture).querySelectorAll<HTMLButtonElement>('nav.home-subtabs button'));
  }

  function bottomNavButtons(fixture: ComponentFixture<App>): HTMLButtonElement[] {
    return Array.from(el(fixture).querySelectorAll<HTMLButtonElement>('nav.bottom-nav button'));
  }

  async function goToBottomTab(fixture: ComponentFixture<App>, label: string): Promise<void> {
    const btn = bottomNavButtons(fixture).find((b) => b.textContent?.trim() === label);
    btn?.click();
    await settle(fixture);
  }

  it('não autenticada mostra Login sem bottom nav nem Rachas e não dispara GET /api/teams; initializing esconde tudo', async () => {
    const authMock = setupApp(false, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await fixture.whenStable();

    expect(el(fixture).querySelector('app-login')).toBeTruthy();
    expect(el(fixture).querySelector('nav.bottom-nav')).toBeNull();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();
    expect(httpMock.match((r) => r.url.endsWith('/api/teams'))).toHaveLength(0);

    authMock.isAuthenticated.set(true);
    authMock.initializing.set(true);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el(fixture).querySelector('app-login')).toBeNull();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();
    expect(el(fixture).querySelector('nav.bottom-nav')).toBeNull();
  });

  it('autenticada com ≥1 racha suprime onboarding pendente, vai direto à Home com 3 itens e restaura último racha ativo', async () => {
    localStorage.setItem(STORAGE_KEYS.activeTeamId, secondTeam.id);
    setupApp(true, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    expect(el(fixture).querySelector('app-onboarding')).toBeNull();
    await settle(fixture, [fakeTeam, secondTeam]);

    expect(el(fixture).querySelector('app-onboarding')).toBeNull();
    expect(el(fixture).querySelector('app-login')).toBeNull();
    const context = TestBed.inject(TeamContext);
    expect(context.activeTeamId()).toBe('team-2');
    expect(context.activeTeam()?.name).toBe('Racha de Sábado');
    expect(el(fixture).querySelector('.racha-switcher-btn')?.textContent).toContain('Racha de Sábado');
    expect(el(fixture).querySelector('.home-topbar')?.textContent).not.toContain('Sair');

    const bottom = bottomNavButtons(fixture);
    expect(bottom.map((b) => b.textContent?.trim())).toEqual(['Início', 'Estatísticas', 'Ajustes']);
    expect(bottom[0].getAttribute('aria-current')).toBe('page');
  });

  it('seletor minimalista abre lista, troca racha ativo, fecha no clique e fecha com Escape', async () => {
    setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, [fakeTeam, secondTeam]);

    const switcher = el(fixture).querySelector<HTMLButtonElement>('.racha-switcher-btn');
    expect(switcher).toBeTruthy();
    switcher?.click();
    await fixture.whenStable();
    fixture.detectChanges();

    let options = Array.from(el(fixture).querySelectorAll<HTMLButtonElement>('.racha-switcher-list .racha-option'));
    expect(options).toHaveLength(2);
    expect(options[0].textContent).toContain('Presidente');
    expect(options[1].textContent).toContain('Membro');

    options[1].click();
    await settle(fixture, [fakeTeam, secondTeam]);
    const context = TestBed.inject(TeamContext);
    expect(context.activeTeamId()).toBe('team-2');
    expect(el(fixture).querySelector('.racha-switcher-list')).toBeNull();
    expect(bottomNavButtons(fixture)).toHaveLength(3);

    switcher?.click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el(fixture).querySelector('.racha-switcher-list')).toBeTruthy();

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el(fixture).querySelector('.racha-switcher-list')).toBeNull();
    expect(switcher?.getAttribute('aria-expanded')).toBe('false');
  });

  it('sub-abas na Home alternam os 4 componentes e não há botão Sair fora de Ajustes', async () => {
    setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, [fakeTeam]);

    const nav = el(fixture).querySelector('nav[aria-label="Seções do racha"]');
    expect(nav).toBeTruthy();
    expect(subTabButtons(fixture).map((btn) => btn.textContent?.trim())).toEqual(['Racha', 'Jogos', 'Caixa', 'Tarefas']);

    const clickTab = async (label: string) => {
      subTabButtons(fixture).find((btn) => btn.textContent?.trim() === label)?.click();
      await settle(fixture, [fakeTeam]);
    };

    await clickTab('Jogos');
    expect(el(fixture).querySelector('app-jogo')?.textContent).toContain('Stub Jogo');
    expect(el(fixture).querySelector('app-rachas')).toBeNull();
    expect(subTabButtons(fixture)[1].getAttribute('aria-pressed')).toBe('true');

    await clickTab('Caixa');
    expect(el(fixture).querySelector('app-caixa')?.textContent).toContain('Stub Caixa');
    expect(subTabButtons(fixture)[2].classList.contains('active')).toBe(true);

    await clickTab('Tarefas');
    expect(el(fixture).querySelector('app-tarefas')?.textContent).toContain('Stub Tarefas');
    expect(subTabButtons(fixture)[3].classList.contains('active')).toBe(true);

    await clickTab('Racha');
    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
    expect(el(fixture).querySelector('app-tarefas')).toBeNull();

    const sairOutsideSettings = Array.from(el(fixture).querySelectorAll('button')).filter(
      (b) => b.textContent?.trim() === 'Sair'
    );
    expect(sairOutsideSettings).toHaveLength(0);
  });

  it('bottom bar alterna Estatísticas e Ajustes mantendo a barra e com Sair como último botão de Ajustes', async () => {
    setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, [fakeTeam]);

    await goToBottomTab(fixture, 'Estatísticas');
    expect(el(fixture).querySelector('app-stats')).toBeTruthy();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();
    expect(bottomNavButtons(fixture)).toHaveLength(3);
    expect(bottomNavButtons(fixture)[1].getAttribute('aria-current')).toBe('page');
    expect(el(fixture).querySelector('app-overlays')).toBeNull();

    await goToBottomTab(fixture, 'Ajustes');
    expect(el(fixture).querySelector('app-settings')).toBeTruthy();
    expect(el(fixture).querySelector('app-stats')).toBeNull();
    const settingsButtons = Array.from(
      el(fixture).querySelectorAll<HTMLButtonElement>('.settings-page button')
    ).map((b) => b.textContent?.trim());
    expect(settingsButtons).toEqual(['Criar novo racha', 'Sair']);
  });

  it('Ajustes — Criar novo racha faz POST com Bearer, ativa o novo racha e volta para a Home', async () => {
    setupApp(true, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, [fakeTeam]);

    await goToBottomTab(fixture, 'Ajustes');
    const createToggle = Array.from(el(fixture).querySelectorAll<HTMLButtonElement>('button'))
      .find((b) => b.textContent?.trim() === 'Criar novo racha');
    createToggle?.click();
    await fixture.whenStable();
    fixture.detectChanges();

    const setField = async (selector: string, value: string) => {
      const input = el(fixture).querySelector<HTMLInputElement>(selector);
      if (input) {
        input.value = value;
        input.dispatchEvent(new Event('input', { bubbles: true }));
      }
      await fixture.whenStable();
    };
    await setField('#team-name', 'Racha Criado na Ajuste');
    const weekdaySlot = el(fixture).querySelector<HTMLSelectElement>('#schedule-weekday-0');
    if (weekdaySlot) {
      weekdaySlot.value = 'sábado';
      weekdaySlot.dispatchEvent(new Event('change', { bubbles: true }));
    }
    await fixture.whenStable();
    await setField('#team-rent', '200,50');
    await setField('#team-member-monthly-fee', '160,00');

    el(fixture).querySelector<HTMLButtonElement>('app-create-racha-form button[type="submit"]')?.click();
    await fixture.whenStable();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    expect(post.request.body).toMatchObject({ name: 'Racha Criado na Ajuste', rentAmountCents: 20050 });

    const newTeam = makeTeam({ id: 'team-new', name: 'Racha Criado na Ajuste' });
    post.flush(newTeam, { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    await settle(fixture, [fakeTeam, newTeam]);

    expect(TestBed.inject(TeamContext).activeTeamId()).toBe('team-new');
    expect(bottomNavButtons(fixture)[0].getAttribute('aria-current')).toBe('page');
    expect(bottomNavButtons(fixture)[0].classList.contains('active')).toBe(true);
    expect(el(fixture).querySelector('app-settings')).toBeNull();
    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
  });

  it('Ajustes — Sair chama logout, limpa TeamContext e volta para Login sem bottom nav', async () => {
    const authMock = setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, [fakeTeam]);

    await goToBottomTab(fixture, 'Ajustes');
    const sairBtn = Array.from(el(fixture).querySelectorAll<HTMLButtonElement>('app-settings button'))
      .find((b) => b.textContent?.trim() === 'Sair');
    sairBtn?.click();
    await fixture.whenStable();
    fixture.detectChanges();
    await settle(fixture);

    expect(authMock.logout).toHaveBeenCalledTimes(1);
    expect(authMock.isAuthenticated()).toBe(false);
    expect(el(fixture).querySelector('app-login')).toBeTruthy();
    expect(el(fixture).querySelector('nav.bottom-nav')).toBeNull();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();

    const context = TestBed.inject(TeamContext);
    expect(context.teams()).toEqual([]);
    expect(context.activeTeamId()).toBeNull();
    expect(context.loaded()).toBe(false);
    expect(localStorage.getItem(STORAGE_KEYS.activeTeamId)).toBeNull();
  });

  it('autenticada com 0 rachas e onboarding pendente vê Onboarding e skip leva ao shell sem sub-abas', async () => {
    setupApp(true, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, []);

    expect(el(fixture).querySelector('app-onboarding')).toBeTruthy();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();

    const skipBtn = el(fixture).querySelector<HTMLButtonElement>('.mvp-onboarding-skip');
    expect(skipBtn?.textContent?.trim()).toBe('Acessar meus rachas');
    skipBtn?.click();
    await settle(fixture, []);

    expect(el(fixture).querySelector('app-onboarding')).toBeNull();
    expect(bottomNavButtons(fixture)).toHaveLength(3);
    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
    expect(el(fixture).querySelector('nav[aria-label="Seções do racha"]')).toBeNull();
    expect(el(fixture).querySelector('.racha-switcher-btn')).toBeNull();
  });
});
