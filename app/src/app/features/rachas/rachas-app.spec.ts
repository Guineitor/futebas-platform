import { provideZonelessChangeDetection, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { App } from '../../app';
import { AUTH_CONFIG } from '../../core/auth/auth.config';
import { AuthService } from '../../core/auth/auth.service';
import { STORAGE_KEYS } from '../../core/constants/storage-keys';
import { Team } from '../../core/team/team.model';

const fakeTeam: Team = {
  id: 'team-1',
  name: 'Racha de Teste',
  kind: 'racha_ancora',
  weekday: 'quinta',
  startTime: '20:00',
  venueName: 'Campo Society',
  rentAmountCents: 10000,
  welcomeText: '',
  inviteCode: 'XYZ123',
  role: 'presidente',
  createdBy: 'u1',
  createdAt: '2026-01-01T00:00:00Z'
};

describe('App integração com Rachas', () => {
  let httpMock: HttpTestingController;

  beforeEach(() => {
    localStorage.clear();
    TestBed.resetTestingModule();
  });

  afterEach(() => {
    flushPending([]);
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
      user: signal({ id: 'u1', email: 'ana@exemplo.com', name: 'Ana', avatarUrl: '', provider: 'email' }),
      getAccessToken: () => 'jwt-token',
      refresh: () => Promise.resolve('jwt-token')
    };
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

  function flushPending(teams: Team[]): void {
    httpMock.match(() => true).forEach((req) => {
      if (req.request.url.endsWith('/members')) {
        req.flush({ members: [] });
      } else if (req.request.url.endsWith('/externals')) {
        req.flush({ externals: [] });
      } else if (req.request.url.endsWith('/monthly-fees')) {
        req.flush({ month: '2027-01', paymentFrequency: 'mensal', dueDay: null, dueDate: null, monthlyTargetCents: 0, baseAmountCents: 0, paidCents: 0, remainingCents: 0, fees: [] });
      } else if (req.request.url.endsWith('/venue-accounts')) {
        req.flush({ accounts: [], highlight: null, overdueCount: 0 });
      } else if (req.request.url.includes('/charges')) {
        req.flush({ gameId: 'game-1', rentAmountCents: 0, charges: [] });
      } else if (req.request.url.includes('/games')) {
        req.flush({ games: [] });
      } else if (req.request.url.includes('/payment-tasks')) {
        req.flush({ items: [] });
      } else if (req.request.method === 'GET' && req.request.url.endsWith('/api/teams')) {
        req.flush({ teams });
      } else {
        req.flush({});
      }
    });
  }

  async function settle(fixture: ComponentFixture<App>, teams: Team[]): Promise<void> {
    for (let i = 0; i < 4; i++) {
      flushPending(teams);
      fixture.detectChanges();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    fixture.detectChanges();
  }

  function el(fixture: ComponentFixture<App>): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  it('autenticada com racha vê o shell de abas com Rachas ativo e sem shell legado', async () => {
    const authMock = setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, [fakeTeam]);

    expect(el(fixture).querySelector('.rachas-entry-btn')).toBeNull();
    expect(el(fixture).querySelector('app-shell')).toBeNull();
    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
    expect(el(fixture).querySelector('nav[aria-label="Seções do racha"]')).toBeTruthy();
    expect(el(fixture).querySelector('nav[aria-label="Navegação principal"]')).toBeTruthy();
    expect(el(fixture).querySelector('.mvp-logout-btn')).toBeNull();
    const tabs = Array.from(el(fixture).querySelectorAll<HTMLButtonElement>('nav.home-subtabs button'));
    expect(tabs.map((btn) => btn.textContent?.trim())).toEqual(['Racha', 'Jogos', 'Caixa', 'Tarefas']);
    expect(tabs[0].getAttribute('aria-pressed')).toBe('true');

    authMock.isAuthenticated.set(false);
    fixture.detectChanges();
    await settle(fixture, []);

    expect(el(fixture).querySelector('app-login')).toBeTruthy();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();
    expect(el(fixture).querySelector('nav')).toBeNull();
  });

  it('preserva Onboarding como padrão quando jornada não concluída com entrada clara para o MVP', async () => {
    setupApp(true, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, []);

    expect(el(fixture).querySelector('app-onboarding')).toBeTruthy();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();

    const skipButton = el(fixture).querySelector<HTMLButtonElement>('.mvp-onboarding-skip');
    expect(skipButton?.textContent?.trim()).toBe('Acessar meus rachas');
    skipButton?.click();
    await settle(fixture, []);

    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
    expect(el(fixture).querySelector('app-onboarding')).toBeNull();
  });

  it('autenticada sem racha vê Rachas para criar ou entrar sem barra de abas', async () => {
    setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await settle(fixture, []);

    expect(el(fixture).querySelector('app-rachas')).toBeTruthy();
    expect(el(fixture).querySelector('nav[aria-label="Seções do racha"]')).toBeNull();
    expect(el(fixture).querySelector('nav[aria-label="Navegação principal"]')).toBeTruthy();
  });

  it('usuária não autenticada continua vendo Login e não vê Rachas', async () => {
    setupApp(false, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    await fixture.whenStable();

    expect(el(fixture).querySelector('app-login')).toBeTruthy();
    expect(el(fixture).querySelector('app-rachas')).toBeNull();
    expect(el(fixture).querySelector('nav')).toBeNull();
  });
});
