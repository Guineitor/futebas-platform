import { Component, provideZonelessChangeDetection, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { App } from './app';
import { AUTH_CONFIG } from './core/auth/auth.config';
import { AuthService } from './core/auth/auth.service';
import { STORAGE_KEYS } from './core/constants/storage-keys';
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

const fakeTeam: Team = {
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
  createdAt: '2026-01-01T00:00:00Z'
};

describe('App shell MVP', () => {
  let httpMock: HttpTestingController;

  beforeEach(() => {
    localStorage.clear();
    TestBed.resetTestingModule();
  });

  afterEach(() => {
    flushPending();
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
      if (req.request.url.endsWith('/members')) {
        req.flush({ members: [] });
      } else if (req.request.method === 'GET' && req.request.url.endsWith('/api/teams')) {
        req.flush({ teams });
      } else {
        req.flush({});
      }
    });
  }

  async function settle(fixture: ComponentFixture<App>, teams: Team[] = []): Promise<void> {
    for (let i = 0; i < 4; i++) {
      flushPending(teams);
      fixture.detectChanges();
      await fixture.whenStable();
    }
  }

  function el(fixture: ComponentFixture<App>): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function tabButtons(fixture: ComponentFixture<App>): HTMLButtonElement[] {
    return Array.from(el(fixture).querySelectorAll<HTMLButtonElement>('nav.mvp-tabs button'));
  }

  it('mostra Login quando não autenticada e esconde tudo durante initializing', async () => {
    const authMock = setupApp(false, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();

    expect(el(fixture).querySelector('app-login')).toBeTruthy();
    expect(el(fixture).querySelector('nav')).toBeNull();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();

    authMock.initializing.set(true);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el(fixture).querySelector('app-login')).toBeNull();
    expect(el(fixture).querySelector('.mvp-header')).toBeNull();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();
    expect(el(fixture).querySelector('nav')).toBeNull();
  });

  it('autenticada com onboarding concluído e sem racha vê Rachas e Sair, mas sem abas', async () => {
    setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, []);

    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
    expect(el(fixture).querySelector('.mvp-logout-btn')?.textContent?.trim()).toBe('Sair');
    expect(el(fixture).querySelector('nav[aria-label="Navegação do racha"]')).toBeNull();
    expect(tabButtons(fixture)).toHaveLength(0);
  });

  it('com racha ativo alterna as 4 abas com estado ativo acessível e volta para Rachas', async () => {
    setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, [fakeTeam]);

    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
    expect(el(fixture).querySelector('.mvp-team-name')?.textContent).toContain(fakeTeam.name);
    const labels = tabButtons(fixture).map((btn) => btn.textContent?.trim());
    expect(labels).toEqual(['Racha', 'Jogo', 'Caixa', 'Tarefas']);

    const clickTab = async (label: string) => {
      const button = tabButtons(fixture).find((btn) => btn.textContent?.trim() === label);
      button?.click();
      await settle(fixture, [fakeTeam]);
    };

    await clickTab('Jogo');
    expect(el(fixture).querySelector('app-jogo')?.textContent).toContain('Stub Jogo');
    expect(el(fixture).querySelector('app-rachas')).toBeNull();
    expect(tabButtons(fixture)[1].getAttribute('aria-pressed')).toBe('true');
    expect(tabButtons(fixture)[1].classList.contains('active')).toBe(true);
    expect(tabButtons(fixture)[0].getAttribute('aria-pressed')).toBe('false');

    await clickTab('Caixa');
    expect(el(fixture).querySelector('app-caixa')?.textContent).toContain('Stub Caixa');
    expect(el(fixture).querySelector('app-jogo')).toBeNull();
    expect(tabButtons(fixture)[2].classList.contains('active')).toBe(true);

    await clickTab('Tarefas');
    expect(el(fixture).querySelector('app-tarefas')?.textContent).toContain('Stub Tarefas');
    expect(el(fixture).querySelector('app-caixa')).toBeNull();
    expect(tabButtons(fixture)[3].classList.contains('active')).toBe(true);

    await clickTab('Racha');
    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
    expect(el(fixture).querySelector('app-tarefas')).toBeNull();
    expect(tabButtons(fixture)[0].getAttribute('aria-pressed')).toBe('true');
    expect(tabButtons(fixture)[0].classList.contains('active')).toBe(true);
  });

  it('clicar em Sair chama logout e volta para Login sem shell nem abas', async () => {
    const authMock = setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, [fakeTeam]);

    el(fixture).querySelector<HTMLButtonElement>('.mvp-logout-btn')?.click();
    await settle(fixture, []);

    expect(authMock.logout).toHaveBeenCalledTimes(1);
    expect(el(fixture).querySelector('app-login')).toBeTruthy();
    expect(el(fixture).querySelector('nav')).toBeNull();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();
  });

  it('onboarding pendente mostra Onboarding e entra no MVP pelo botão Acessar meus rachas', async () => {
    setupApp(true, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, []);

    expect(el(fixture).querySelector('app-onboarding')).toBeTruthy();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();

    const skipBtn = Array.from(el(fixture).querySelectorAll<HTMLButtonElement>('button'))
      .find((btn) => btn.textContent?.trim() === 'Acessar meus rachas');
    expect(skipBtn).toBeTruthy();
    skipBtn?.click();
    await settle(fixture, []);

    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
    expect(el(fixture).querySelector('app-onboarding')).toBeNull();
    expect(el(fixture).querySelector('.mvp-header')).toBeTruthy();
  });
});
