import { provideZonelessChangeDetection, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { App } from '../../app';
import { AUTH_CONFIG } from '../../core/auth/auth.config';
import { AuthService } from '../../core/auth/auth.service';
import { STORAGE_KEYS } from '../../core/constants/storage-keys';

describe('App integração com Rachas', () => {
  let httpMock: HttpTestingController;

  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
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

  it('autenticada acessa Rachas no gate do App e alterna para o shell existente sem perder Login gate', async () => {
    const authMock = setupApp(true, true);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).querySelector('app-rachas')).toBeTruthy();
    httpMock.expectOne('/api/teams').flush({ teams: [] });
    await fixture.whenStable();
    fixture.detectChanges();

    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('.rachas-entry-btn')?.click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('app-shell')).toBeTruthy();
    expect((fixture.nativeElement as HTMLElement).querySelector('app-rachas')).toBeNull();

    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('.rachas-entry-btn')?.click();
    await fixture.whenStable();
    fixture.detectChanges();
    httpMock.match((r) => r.url === '/api/teams' && r.method === 'GET').forEach((req) => req.flush({ teams: [] }));
    await fixture.whenStable();

    authMock.isAuthenticated.set(false);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('app-login')).toBeTruthy();
    expect((fixture.nativeElement as HTMLElement).querySelector('app-rachas')).toBeNull();
  });

  it('preserva Onboarding como padrão quando jornada não concluída com entrada clara para Rachas', async () => {
    setupApp(true, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).querySelector('app-onboarding')).toBeTruthy();
    expect((fixture.nativeElement as HTMLElement).querySelector('app-rachas')).toBeNull();

    fixture.nativeElement.querySelector('.rachas-entry-btn')?.click();
    fixture.detectChanges();
    await fixture.whenStable();

    expect((fixture.nativeElement as HTMLElement).querySelector('app-rachas')).toBeTruthy();
    expect((fixture.nativeElement as HTMLElement).querySelector('app-onboarding')).toBeNull();
    httpMock.match('/api/teams').forEach((req) => req.flush({ teams: [] }));
    await fixture.whenStable();
  });

  it('usuária não autenticada continua vendo Login e não vê Rachas', () => {
    setupApp(false, false);
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();

    expect((fixture.nativeElement as HTMLElement).querySelector('app-login')).toBeTruthy();
    expect((fixture.nativeElement as HTMLElement).querySelector('app-rachas')).toBeNull();
  });
});
