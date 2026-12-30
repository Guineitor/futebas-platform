import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { STORAGE_KEYS } from '../../core/constants/storage-keys';
import { AuthService, SESSION_EXPIRED_MESSAGE } from '../../core/auth/auth.service';
import { Login } from './login';

const MOCK_RESPONSE = {
  accessToken: 'access-1',
  refreshToken: 'refresh-1',
  expiresIn: 900,
  user: { id: 'user-1', email: 'ana@example.com', name: 'Ana', provider: 'email' }
};

describe('Login', () => {
  let fixture: ComponentFixture<Login>;
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.resetTestingModule();
    localStorage.clear();
    TestBed.configureTestingModule({
      imports: [Login],
      providers: [provideHttpClient(), provideHttpClientTesting()]
    });
    httpMock = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(Login);
    fixture.detectChanges();
  });

  afterEach(() => {
    httpMock.verify();
    localStorage.clear();
  });

  function fillInput(id: string, value: string): void {
    const input = fixture.nativeElement.querySelector(`#${id}`) as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.dispatchEvent(new Event('blur'));
  }

  async function submitForm(): Promise<void> {
    const form = fixture.nativeElement.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    await fixture.whenStable();
  }

  it('login com e-mail feliz salva tokens e seta user', async () => {
    fillInput('login-email', 'ana@example.com');
    fillInput('login-password', 'senha12345');
    await fixture.whenStable();

    await submitForm();
    const req = httpMock.expectOne('/auth/email/login');
    req.flush(MOCK_RESPONSE);
    await fixture.whenStable();

    expect(localStorage.getItem(STORAGE_KEYS.authTokens)).toContain('access-1');
    const alert = fixture.nativeElement.querySelector('[role="alert"]');
    expect(alert).toBeNull();
  });

  it('401 exibe mensagem do servidor sem salvar tokens', async () => {
    fillInput('login-email', 'ana@example.com');
    fillInput('login-password', 'senha12345');
    await fixture.whenStable();

    await submitForm();
    const req = httpMock.expectOne('/auth/email/login');
    req.flush(
      { error: { code: 'INVALID_CREDENTIALS', message: 'E-mail ou senha inválidos.' } },
      { status: 401, statusText: 'Unauthorized' }
    );
    await new Promise((resolve) => setTimeout(resolve, 0));
    await fixture.whenStable();
    fixture.detectChanges();

    const alert = fixture.nativeElement.querySelector('[role="alert"]') as HTMLElement | null;
    expect(alert?.textContent).toContain('E-mail ou senha inválidos.');
    expect(localStorage.getItem(STORAGE_KEYS.authTokens)).toBeNull();
  });

  it('senha menor que 8 caracteres é inválida e não chama HTTP', async () => {
    fillInput('login-email', 'ana@example.com');
    fillInput('login-password', '1234567');
    await fixture.whenStable();

    await submitForm();
    httpMock.expectNone('/auth/email/login');
    const fieldError = fixture.nativeElement.querySelector('.field-error') as HTMLElement | null;
    expect(fieldError?.textContent).toContain('8 caracteres');
  });

  it('exibe banner de sessão expirada com texto exato quando sessionNotice está setado', async () => {
    const bannerSelector = '[data-testid="session-expired-banner"]';
    expect(fixture.nativeElement.querySelector(bannerSelector)).toBeNull();

    const auth = TestBed.inject(AuthService);
    auth.expireSession();
    await fixture.whenStable();
    fixture.detectChanges();

    const banner = fixture.nativeElement.querySelector(bannerSelector) as HTMLElement | null;
    expect(banner).not.toBeNull();
    expect(banner?.getAttribute('role')).toBe('status');
    expect(banner?.textContent?.trim()).toBe(SESSION_EXPIRED_MESSAGE);
  });

  it('login bem-sucedido limpa sessionNotice e remove o banner', async () => {
    const bannerSelector = '[data-testid="session-expired-banner"]';
    const auth = TestBed.inject(AuthService);
    auth.expireSession();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector(bannerSelector)).not.toBeNull();

    fillInput('login-email', 'ana@example.com');
    fillInput('login-password', 'senha12345');
    await fixture.whenStable();
    await submitForm();

    const req = httpMock.expectOne('/auth/email/login');
    req.flush(MOCK_RESPONSE);
    await fixture.whenStable();
    fixture.detectChanges();

    expect(auth.sessionNotice()).toBe('');
    expect(fixture.nativeElement.querySelector(bannerSelector)).toBeNull();
  });
});
