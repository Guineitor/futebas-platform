import { Component, ElementRef, computed, effect, inject, signal, viewChild } from '@angular/core';
import { FormField, email, form, minLength, required, submit, validate } from '@angular/forms/signals';
import { AUTH_CONFIG } from '../../core/auth/auth.config';
import { AuthService } from '../../core/auth/auth.service';
import { AppleAuthApi, loadAppleAuth, loadGoogleIdentity } from '../../core/auth/oauth-loader';

@Component({
  selector: 'app-login',
  imports: [FormField],
  templateUrl: './login.html',
  styleUrl: './login.css'
})
export class Login {
  protected readonly auth = inject(AuthService);
  protected readonly config = inject(AUTH_CONFIG);

  readonly mode = signal<'login' | 'register'>('login');
  private readonly model = signal({ email: '', password: '', name: '' });
  readonly form = form(this.model, (path) => {
    required(path.email);
    email(path.email);
    required(path.password);
    minLength(path.password, 8);
    validate(path.name, ({ value }) =>
      this.mode() === 'register' && value().trim().length === 0
        ? { kind: 'nameRequired', message: 'Informe seu nome.' }
        : null
    );
  });

  private readonly errorMessageState = signal<string | null>(null);
  readonly errorMessage = this.errorMessageState.asReadonly();
  // Tolerante a mocks parciais de AuthService em specs fora desta feature.
  readonly sessionNotice = computed(() => this.auth.sessionNotice?.() ?? '');

  protected readonly submitting = signal(false);
  private readonly googleButton = viewChild<ElementRef<HTMLDivElement>>('googleButton');
  private googleInitialized = false;
  private appleApi: AppleAuthApi | null = null;

  constructor() {
    effect(() => {
      const container = this.googleButton()?.nativeElement;
      const clientId = this.config.googleClientId;
      if (!clientId || !container || this.googleInitialized) return;

      this.googleInitialized = true;
      loadGoogleIdentity()
        .then((google) => {
          google.initialize({
            client_id: clientId,
            callback: (resp) => {
              void this.onGoogleCredential(resp.credential);
            }
          });
          google.renderButton(container, { theme: 'outline', size: 'large', width: 280 });
        })
        .catch(() => {
          this.errorMessageState.set('Não foi possível carregar o login com Google.');
        });
    });
  }

  protected toggleMode(): void {
    this.mode.update((current) => (current === 'login' ? 'register' : 'login'));
    this.errorMessageState.set(null);
  }

  protected async onSubmit(event: Event): Promise<void> {
    event.preventDefault();
    this.errorMessageState.set(null);

    await submit(this.form, {
      action: async () => {
        this.submitting.set(true);
        const { email, password, name } = this.model();
        try {
          if (this.mode() === 'login') {
            await this.auth.loginWithEmail(email, password);
          } else {
            await this.auth.registerWithEmail(email, password, name);
          }
        } catch (err) {
          this.errorMessageState.set(this.extractErrorMessage(err));
        } finally {
          this.submitting.set(false);
        }
        return undefined;
      }
    });
  }

  async onGoogleCredential(idToken: string): Promise<void> {
    this.errorMessageState.set(null);
    try {
      await this.auth.loginWithGoogle(idToken);
    } catch (err) {
      this.errorMessageState.set(this.extractErrorMessage(err));
    }
  }

  protected async onAppleLogin(): Promise<void> {
    if (!this.config.appleClientId || this.submitting()) return;
    this.errorMessageState.set(null);

    try {
      if (!this.appleApi) {
        const apple = await loadAppleAuth();
        apple.init({
          clientId: this.config.appleClientId,
          scope: 'name email',
          redirectURI: this.config.appleRedirectUri,
          usePopup: true
        });
        this.appleApi = apple;
      }

      const result = await this.appleApi.signIn();
      const namePart = result.user?.name;
      const first = namePart?.givenName ?? namePart?.firstName ?? '';
      const last = namePart?.familyName ?? namePart?.lastName ?? '';
      const fullName = `${first} ${last}`.trim();

      await this.auth.loginWithApple(result.auth.id_token, fullName || undefined);
    } catch (err) {
      this.errorMessageState.set(this.extractErrorMessage(err));
    }
  }

  private extractErrorMessage(err: unknown): string {
    if (typeof err === 'object' && err !== null && 'error' in err) {
      const body = (err as { error?: unknown }).error;
      if (typeof body === 'object' && body !== null && 'error' in body) {
        const inner = (body as { error?: unknown }).error;
        if (typeof inner === 'object' && inner !== null && 'message' in inner) {
          const message = (inner as { message?: unknown }).message;
          if (typeof message === 'string' && message.trim().length > 0) return message;
        }
      }
    }
    return 'Falha ao entrar. Tente novamente.';
  }
}
