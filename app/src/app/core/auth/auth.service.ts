import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Service, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { STORAGE_KEYS } from '../constants/storage-keys';
import { AuthResponse, AuthTokens, AuthUser } from './auth.model';

export const SESSION_EXPIRED_MESSAGE = 'Sessão expirada. Faça login novamente.';

@Service()
export class AuthService {
  private readonly http = inject(HttpClient);

  private readonly userState = signal<AuthUser | null>(null);
  readonly user = this.userState.asReadonly();
  readonly isAuthenticated = computed(() => this.userState() !== null);

  private readonly sessionNoticeState = signal('');
  readonly sessionNotice = this.sessionNoticeState.asReadonly();

  private readonly initializingState = signal(false);
  readonly initializing = this.initializingState.asReadonly();

  private refreshPromise: Promise<string> | null = null;

  constructor() {
    this.restoreSession();
  }

  getAccessToken(): string | null {
    return this.getStoredTokens()?.accessToken ?? null;
  }

  loginWithEmail(email: string, password: string): Promise<AuthResponse> {
    return this.postAuth('/auth/email/login', { email, password });
  }

  registerWithEmail(email: string, password: string, name: string): Promise<AuthResponse> {
    return this.postAuth('/auth/email/register', { email, password, name });
  }

  loginWithGoogle(idToken: string): Promise<AuthResponse> {
    return this.postAuth('/auth/google', { idToken });
  }

  loginWithApple(idToken: string, name?: string): Promise<AuthResponse> {
    return this.postAuth('/auth/apple', name ? { idToken, name } : { idToken });
  }

  async logout(): Promise<void> {
    const refreshToken = this.getStoredTokens()?.refreshToken;
    try {
      if (refreshToken) {
        await firstValueFrom(this.http.post<void>('/auth/logout', { refreshToken }));
      }
    } catch {
      // Logout local continua mesmo se o servidor estiver indisponível.
    } finally {
      this.clearSession();
      this.sessionNoticeState.set('');
    }
  }

  /** Expiração involuntária: limpa sessão local sem POST /auth/logout e avisa no login. */
  expireSession(): void {
    this.clearSession();
    this.sessionNoticeState.set(SESSION_EXPIRED_MESSAGE);
  }

  refresh(): Promise<string> {
    if (this.refreshPromise) return this.refreshPromise;

    const refreshToken = this.getStoredTokens()?.refreshToken;
    if (!refreshToken) {
      this.clearSession();
      return Promise.reject(new Error('Sessão não encontrada.'));
    }

    this.refreshPromise = firstValueFrom(
      this.http.post<AuthResponse>('/auth/refresh', { refreshToken })
    )
      .then((res) => {
        this.saveTokens(res);
        this.userState.set(res.user);
        return res.accessToken;
      })
      .catch((err: unknown) => {
        if (err instanceof HttpErrorResponse && err.status === 401) {
          this.clearSession();
        }
        throw err;
      })
      .finally(() => {
        this.refreshPromise = null;
      });

    return this.refreshPromise;
  }

  // Restauração inicial falha em silêncio (sem sessionNotice): o aviso só aparece em expiração durante sessão ativa.
  private restoreSession(): void {
    const tokens = this.getStoredTokens();
    if (!tokens?.refreshToken) return;

    this.initializingState.set(true);
    void this.refresh()
      .catch(() => undefined)
      .finally(() => this.initializingState.set(false));
  }

  private postAuth(url: string, body: Record<string, string>): Promise<AuthResponse> {
    this.sessionNoticeState.set('');
    return firstValueFrom(this.http.post<AuthResponse>(url, body))
      .then((res) => {
        this.saveTokens(res);
        this.userState.set(res.user);
        return res;
      })
      .catch((err: unknown) => {
        this.clearSession();
        throw err;
      });
  }

  private saveTokens(res: AuthResponse): void {
    try {
      const tokens: AuthTokens = {
        accessToken: res.accessToken,
        refreshToken: res.refreshToken
      };
      localStorage.setItem(STORAGE_KEYS.authTokens, JSON.stringify(tokens));
    } catch {
      // localStorage indisponível: mantém apenas o estado em memória.
    }
  }

  private clearTokens(): void {
    try {
      localStorage.removeItem(STORAGE_KEYS.authTokens);
    } catch {
      // Ignora erro de acesso ao storage.
    }
  }

  private clearSession(): void {
    this.clearTokens();
    this.userState.set(null);
  }

  private getStoredTokens(): AuthTokens | null {
    try {
      const raw = localStorage.getItem(STORAGE_KEYS.authTokens);
      if (!raw) return null;
      const parsed: unknown = JSON.parse(raw);
      if (typeof parsed !== 'object' || parsed === null) return null;
      const candidate = parsed as Partial<AuthTokens>;
      if (typeof candidate.accessToken !== 'string' || typeof candidate.refreshToken !== 'string') {
        return null;
      }
      return { accessToken: candidate.accessToken, refreshToken: candidate.refreshToken };
    } catch {
      return null;
    }
  }
}
