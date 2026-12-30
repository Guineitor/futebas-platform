import { HttpClient, HttpErrorResponse, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { STORAGE_KEYS } from '../constants/storage-keys';
import { AuthResponse } from './auth.model';
import { authInterceptor } from './auth.interceptor';
import { AuthService, SESSION_EXPIRED_MESSAGE } from './auth.service';

const MOCK_RESPONSE: AuthResponse = {
  accessToken: 'access-1',
  refreshToken: 'refresh-1',
  expiresIn: 900,
  user: { id: 'user-1', email: 'ana@example.com', name: 'Ana', provider: 'email' }
};

describe('AuthService', () => {
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.resetTestingModule();
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
    localStorage.clear();
  });

  it('restoreSession sem token não faz HTTP', () => {
    const service = TestBed.inject(AuthService);
    expect(service.initializing()).toBe(false);
    expect(service.isAuthenticated()).toBe(false);
    httpMock.expectNone('/auth/refresh');
  });

  it('login com e-mail salva tokens e define user', async () => {
    const service = TestBed.inject(AuthService);
    const promise = service.loginWithEmail('ana@example.com', 'senha12345');

    const req = httpMock.expectOne('/auth/email/login');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ email: 'ana@example.com', password: 'senha12345' });
    req.flush(MOCK_RESPONSE);

    const result = await promise;
    expect(result.accessToken).toBe('access-1');
    expect(service.user()?.email).toBe('ana@example.com');
    expect(service.isAuthenticated()).toBe(true);
    expect(localStorage.getItem(STORAGE_KEYS.authTokens)).toContain('refresh-1');
  });

  it('refresh compartilha a mesma Promise em chamadas concorrentes', async () => {
    const service = TestBed.inject(AuthService);
    localStorage.setItem(
      STORAGE_KEYS.authTokens,
      JSON.stringify({ accessToken: 'old-access', refreshToken: 'refresh-1' })
    );

    const p1 = service.refresh();
    const p2 = service.refresh();
    expect(p1).toBe(p2);

    const req = httpMock.expectOne('/auth/refresh');
    req.flush({ ...MOCK_RESPONSE, accessToken: 'access-2', refreshToken: 'refresh-2' });

    const [token1, token2] = await Promise.all([p1, p2]);
    expect(token1).toBe('access-2');
    expect(token2).toBe('access-2');
    expect(service.getAccessToken()).toBe('access-2');
  });

  it('expireSession limpa sessão sem POST /auth/logout e seta sessionNotice', () => {
    const service = TestBed.inject(AuthService);
    localStorage.setItem(
      STORAGE_KEYS.authTokens,
      JSON.stringify({ accessToken: 'old-access', refreshToken: 'refresh-1' })
    );

    service.expireSession();

    expect(localStorage.getItem(STORAGE_KEYS.authTokens)).toBeNull();
    expect(service.getAccessToken()).toBeNull();
    expect(service.user()).toBeNull();
    expect(service.isAuthenticated()).toBe(false);
    expect(service.sessionNotice()).toBe(SESSION_EXPIRED_MESSAGE);
    httpMock.expectNone('/auth/logout');
  });

  it('restauração inicial com refresh inválido falha em silêncio (sem sessionNotice)', async () => {
    localStorage.setItem(
      STORAGE_KEYS.authTokens,
      JSON.stringify({ accessToken: 'old-access', refreshToken: 'expired-refresh' })
    );
    const service = TestBed.inject(AuthService);
    expect(service.initializing()).toBe(true);

    httpMock.expectOne('/auth/refresh').flush({}, { status: 401, statusText: 'Unauthorized' });
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(service.initializing()).toBe(false);
    expect(service.isAuthenticated()).toBe(false);
    expect(service.sessionNotice()).toBe('');
  });

  function seedTokens(): void {
    localStorage.setItem(
      STORAGE_KEYS.authTokens,
      JSON.stringify({ accessToken: 'old-access', refreshToken: 'refresh-1' })
    );
  }

  it('refresh respondendo 401 limpa os tokens da sessão e rejeita', async () => {
    const service = TestBed.inject(AuthService);
    seedTokens();

    const promise = service.refresh().catch((err: unknown) => err);
    httpMock.expectOne('/auth/refresh').flush({}, { status: 401, statusText: 'Unauthorized' });

    const err = (await promise) as HttpErrorResponse;
    expect(err.status).toBe(401);
    expect(localStorage.getItem(STORAGE_KEYS.authTokens)).toBeNull();
    expect(service.getAccessToken()).toBeNull();
  });

  it('refresh com erro de rede (status 0) rejeita e preserva tokens intactos', async () => {
    const service = TestBed.inject(AuthService);
    seedTokens();

    const promise = service.refresh().catch((err: unknown) => err);
    httpMock.expectOne('/auth/refresh').error(new ProgressEvent('NetworkError'));

    const err = (await promise) as HttpErrorResponse;
    expect(err.status).toBe(0);
    expect(localStorage.getItem(STORAGE_KEYS.authTokens)).toContain('refresh-1');
    expect(service.getAccessToken()).toBe('old-access');
  });

  it.each([400, 500, 502, 503, 504])(
    'refresh respondendo %i rejeita e preserva tokens intactos',
    async (status) => {
      const service = TestBed.inject(AuthService);
      seedTokens();

      const promise = service.refresh().catch((err: unknown) => err);
      httpMock
        .expectOne('/auth/refresh')
        .flush({ error: 'failure' }, { status, statusText: 'Error' });

      const err = (await promise) as HttpErrorResponse;
      expect(err.status).toBe(status);
      expect(localStorage.getItem(STORAGE_KEYS.authTokens)).toContain('refresh-1');
      expect(service.getAccessToken()).toBe('old-access');
    }
  );
});

describe('authInterceptor', () => {
  let http: HttpClient;
  let httpMock: HttpTestingController;
  let auth: AuthService;

  beforeEach(() => {
    TestBed.resetTestingModule();
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting()
      ]
    });
    http = TestBed.inject(HttpClient);
    httpMock = TestBed.inject(HttpTestingController);
    auth = TestBed.inject(AuthService);
    localStorage.setItem(
      STORAGE_KEYS.authTokens,
      JSON.stringify({ accessToken: 'access-1', refreshToken: 'refresh-1' })
    );
  });

  afterEach(() => {
    httpMock.verify();
    localStorage.clear();
  });

  it('anexa Bearer em rota /auth protegida e omite em rota pública', () => {
    http.get('/auth/me').subscribe({ error: () => undefined });
    http.post('/auth/email/login', { email: 'a', password: 'b' }).subscribe({ error: () => undefined });

    const me = httpMock.expectOne('/auth/me');
    expect(me.request.headers.get('Authorization')).toBe('Bearer access-1');
    me.flush({ user: MOCK_RESPONSE.user });

    const login = httpMock.expectOne('/auth/email/login');
    expect(login.request.headers.get('Authorization')).toBeNull();
    login.flush(MOCK_RESPONSE);
  });

  it('faz refresh single-flight em 401 e reenvia com o novo Bearer', async () => {
    const r1 = firstValueFrom(http.get('/auth/me'));
    const r2 = firstValueFrom(http.get('/auth/me'));

    const initial = httpMock.match('/auth/me');
    expect(initial).toHaveLength(2);
    for (const req of initial) {
      req.flush({}, { status: 401, statusText: 'Unauthorized' });
    }

    const refreshReq = httpMock.expectOne('/auth/refresh');
    refreshReq.flush({ ...MOCK_RESPONSE, accessToken: 'access-2', refreshToken: 'refresh-2' });
    await new Promise((resolve) => setTimeout(resolve, 0));

    const retried = httpMock.match('/auth/me');
    expect(retried).toHaveLength(2);
    for (const req of retried) {
      expect(req.request.headers.get('Authorization')).toBe('Bearer access-2');
      req.flush({ user: MOCK_RESPONSE.user });
    }

    await expect(r1).resolves.toEqual({ user: MOCK_RESPONSE.user });
    await expect(r2).resolves.toEqual({ user: MOCK_RESPONSE.user });
    expect(auth.isAuthenticated()).toBe(true);
  });

  it('limpa sessão quando o refresh falha após 401', async () => {
    const request = firstValueFrom(http.get('/auth/me')).catch((err: unknown) => err);

    httpMock.match('/auth/me')[0].flush({}, { status: 401, statusText: 'Unauthorized' });
    const refreshReq = httpMock.expectOne('/auth/refresh');
    refreshReq.flush({}, { status: 401, statusText: 'Unauthorized' });

    await request;
    expect(localStorage.getItem(STORAGE_KEYS.authTokens)).toBeNull();
    expect(auth.isAuthenticated()).toBe(false);
  });
});
