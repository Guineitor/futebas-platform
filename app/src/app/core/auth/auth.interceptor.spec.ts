import { HttpClient } from '@angular/common/http';
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';
import { STORAGE_KEYS } from '../constants/storage-keys';
import { authInterceptor } from './auth.interceptor';
import { AuthService } from './auth.service';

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
