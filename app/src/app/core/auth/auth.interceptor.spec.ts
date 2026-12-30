import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';
import { STORAGE_KEYS } from '../constants/storage-keys';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { authInterceptor } from './auth.interceptor';
import { AuthService, SESSION_EXPIRED_MESSAGE } from './auth.service';

const USER = { id: 'u-1', email: 'ana@exemplo.com', name: 'Ana', avatarUrl: '', provider: 'email' as const };
const tick = () => new Promise((resolve) => setTimeout(resolve, 0));

describe('authInterceptor — restauração de sessão sem ciclo de DI', () => {
  afterEach(() => {
    localStorage.clear();
    TestBed.resetTestingModule();
  });

  function setup() {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting()
      ]
    });
    return TestBed.inject(HttpTestingController);
  }

  it('restaura sessão no construtor de AuthService com /auth/refresh real sem NG0200', async () => {
    localStorage.setItem(
      STORAGE_KEYS.authTokens,
      JSON.stringify({ accessToken: 'old-access', refreshToken: 'refresh-1' })
    );
    const httpMock = setup();
    const auth = TestBed.inject(AuthService);
    expect(auth.initializing()).toBe(true);

    const req = httpMock.expectOne('/auth/refresh');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ refreshToken: 'refresh-1' });
    req.flush({ accessToken: 'new-access', refreshToken: 'refresh-2', expiresIn: 3600, user: USER });

    await tick();
    expect(auth.isAuthenticated()).toBe(true);
    expect(auth.user()?.email).toBe('ana@exemplo.com');
    expect(auth.getAccessToken()).toBe('new-access');
    expect(auth.initializing()).toBe(false);
    httpMock.verify();
  });

  it('anexa Bearer e renova token em 401 de rota /auth/me protegida', async () => {
    localStorage.setItem(
      STORAGE_KEYS.authTokens,
      JSON.stringify({ accessToken: 'old-access', refreshToken: 'refresh-1' })
    );
    const httpMock = setup();
    TestBed.inject(AuthService);
    const refreshBoot = httpMock.expectOne('/auth/refresh');
    refreshBoot.flush({ accessToken: 'new-access', refreshToken: 'refresh-2', expiresIn: 3600, user: USER });
    await tick();

    const http = TestBed.inject(HttpClient);
    const mePromise = firstValueFrom(http.get('/auth/me'));
    const firstMe = httpMock.expectOne('/auth/me');
    expect(firstMe.request.headers.get('Authorization')).toBe('Bearer new-access');
    firstMe.flush({ error: 'expired' }, { status: 401, statusText: 'Unauthorized' });

    const refresh401 = httpMock.expectOne('/auth/refresh');
    refresh401.flush({ accessToken: 'retried-access', refreshToken: 'refresh-3', expiresIn: 3600, user: USER });
    await tick();

    const retried = httpMock.expectOne('/auth/me');
    expect(retried.request.headers.get('Authorization')).toBe('Bearer retried-access');
    retried.flush(USER);

    expect(await mePromise).toEqual(USER);
    httpMock.verify();
  });
});

describe('authInterceptor — /api e expiração de sessão', () => {
  let httpMockRef: HttpTestingController | null = null;

  afterEach(() => {
    httpMockRef?.verify();
    httpMockRef = null;
    vi.restoreAllMocks();
    localStorage.clear();
    TestBed.resetTestingModule();
  });

  function setup() {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting()
      ]
    });
    const auth = TestBed.inject(AuthService);
    const httpMock = TestBed.inject(HttpTestingController);
    httpMockRef = httpMock;
    const http = TestBed.inject(HttpClient);
    return { auth, httpMock, http };
  }

  function seedTokens(): void {
    localStorage.setItem(
      STORAGE_KEYS.authTokens,
      JSON.stringify({ accessToken: 'old-access', refreshToken: 'refresh-1' })
    );
  }

  it('anexa Bearer atual em /api sobrescrevendo header manual e ignora rotas públicas e externas', async () => {
    const { auth, httpMock, http } = setup();
    seedTokens();

    const apiCall = firstValueFrom(http.get('/api/teams?status=active'));
    const apiReq = httpMock.expectOne('/api/teams?status=active');
    expect(apiReq.request.headers.get('Authorization')).toBe('Bearer old-access');
    apiReq.flush([{ id: 't1' }]);
    await apiCall;

    const externalCall = firstValueFrom(http.get('https://example.com/x'));
    const externalReq = httpMock.expectOne('https://example.com/x');
    expect(externalReq.request.headers.get('Authorization')).toBeNull();
    externalReq.flush({ ok: true });
    await externalCall;

    const refreshCall = firstValueFrom(http.post('/auth/refresh', { refreshToken: 'x' })).catch(() => undefined);
    const refreshReq = httpMock.expectOne('/auth/refresh');
    expect(refreshReq.request.headers.get('Authorization')).toBeNull();
    refreshReq.flush({ accessToken: 'a', refreshToken: 'r', expiresIn: 900, user: USER });
    await refreshCall;

    const loginCall = firstValueFrom(http.post('/auth/email/login', {})).catch(() => undefined);
    const loginReq = httpMock.expectOne('/auth/email/login');
    expect(loginReq.request.headers.get('Authorization')).toBeNull();
    loginReq.flush({ error: 'invalid' }, { status: 401, statusText: 'Unauthorized' });
    await loginCall;

    httpMock.expectNone('/auth/refresh');
    expect(auth.sessionNotice()).toBe('');
    expect(auth.isAuthenticated()).toBe(false);
  });

  it('401 em /api/teams faz 1 refresh compartilhado e 1 retry por request com novo Bearer', async () => {
    const { auth, httpMock, http } = setup();
    seedTokens();

    const call1 = firstValueFrom(
      http.get('/api/teams', { headers: { Authorization: 'Bearer stale-service-token' } })
    );
    const call2 = firstValueFrom(http.get('/api/teams'));

    const initial = httpMock.match('/api/teams');
    expect(initial).toHaveLength(2);
    expect(initial[0].request.headers.get('Authorization')).toBe('Bearer old-access');
    for (const req of initial) {
      req.flush({ error: 'expired' }, { status: 401, statusText: 'Unauthorized' });
    }

    const refreshReq = httpMock.expectOne('/auth/refresh');
    refreshReq.flush({ accessToken: 'new-access', refreshToken: 'refresh-2', expiresIn: 3600, user: USER });
    await tick();

    const retried = httpMock.match('/api/teams');
    expect(retried).toHaveLength(2);
    for (const req of retried) {
      expect(req.request.headers.get('Authorization')).toBe('Bearer new-access');
      req.flush({ teams: [] });
    }

    await expect(call1).resolves.toEqual({ teams: [] });
    await expect(call2).resolves.toEqual({ teams: [] });
    expect(auth.getAccessToken()).toBe('new-access');
    expect(auth.sessionNotice()).toBe('');
    httpMock.expectNone('/api/teams');
  });

  it('falha do refresh com 401 limpa tokens, desautentica e seta sessionNotice sem repetir original', async () => {
    const { auth, httpMock, http } = setup();
    seedTokens();

    const call = firstValueFrom(http.get('/api/teams')).catch((err: unknown) => err);
    httpMock.expectOne('/api/teams').flush({}, { status: 401, statusText: 'Unauthorized' });
    httpMock.expectOne('/auth/refresh').flush({ code: 'INVALID_REFRESH_TOKEN' }, { status: 401, statusText: 'Unauthorized' });

    const err = (await call) as HttpErrorResponse;
    expect(err.status).toBe(401);
    await tick();

    expect(localStorage.getItem(STORAGE_KEYS.authTokens)).toBeNull();
    expect(auth.getAccessToken()).toBeNull();
    expect(auth.isAuthenticated()).toBe(false);
    expect(auth.sessionNotice()).toBe('Sessão expirada. Faça login novamente.');
    httpMock.verify();
  });

  it('retry retornando 401 também expira sessão sem loop infinito (máx. 1 retry)', async () => {
    const { auth, httpMock, http } = setup();
    seedTokens();

    const call = firstValueFrom(http.get('/api/teams')).catch((err: unknown) => err);
    httpMock.expectOne('/api/teams').flush({}, { status: 401, statusText: 'Unauthorized' });
    httpMock
      .expectOne('/auth/refresh')
      .flush({ accessToken: 'new-access', refreshToken: 'refresh-2', expiresIn: 3600, user: USER });
    await tick();

    const retried = httpMock.expectOne('/api/teams');
    expect(retried.request.headers.get('Authorization')).toBe('Bearer new-access');
    retried.flush({}, { status: 401, statusText: 'Unauthorized' });

    await call;
    await tick();

    expect(auth.isAuthenticated()).toBe(false);
    expect(auth.sessionNotice()).toBe(SESSION_EXPIRED_MESSAGE);
    httpMock.expectNone('/auth/refresh');
    httpMock.verify();
  });

  it('logout manual não deixa sessionNotice e login bem-sucedido limpa sessionNotice', async () => {
    const { auth, httpMock } = setup();
    seedTokens();

    auth.expireSession();
    expect(auth.sessionNotice()).toBe(SESSION_EXPIRED_MESSAGE);

    seedTokens();
    const logoutPromise = auth.logout();
    httpMock.expectOne('/auth/logout').flush({});
    await logoutPromise;
    expect(auth.sessionNotice()).toBe('');

    auth.expireSession();
    expect(auth.sessionNotice()).toBe(SESSION_EXPIRED_MESSAGE);

    const loginPromise = auth.loginWithEmail('ana@exemplo.com', 'senha12345');
    expect(auth.sessionNotice()).toBe('');
    httpMock
      .expectOne('/auth/email/login')
      .flush({ accessToken: 'a2', refreshToken: 'r2', expiresIn: 3600, user: USER });
    await loginPromise;

    expect(auth.isAuthenticated()).toBe(true);
    expect(auth.sessionNotice()).toBe('');
    httpMock.verify();
  });
});
