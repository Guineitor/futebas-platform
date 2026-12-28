import { Component, DestroyRef, HostListener, inject, signal } from '@angular/core';
import { OnboardingStore } from './features/onboarding/onboarding.store';
import { ShellStore } from './core/shell/shell.store';
import { SplashScreen } from './layout/splash-screen/splash-screen';
import { Onboarding } from './features/onboarding/onboarding';
import { AppShell } from './layout/app-shell/app-shell';
import { AppOverlays } from './layout/app-overlays/app-overlays';
import { AuthService } from './core/auth/auth.service';
import { Login } from './features/login/login';
import { Rachas } from './features/rachas/rachas';

@Component({
  selector: 'app-root',
  imports: [
    SplashScreen,
    Onboarding,
    AppShell,
    AppOverlays,
    Login,
    Rachas
  ],
  templateUrl: './app.html',
  styles: [
    '.rachas-entry-bar { max-width: 1040px; margin: 0 auto; padding: 12px 16px 0; display: flex; justify-content: flex-end; }',
    '.rachas-entry-btn { min-height: 44px; padding: 8px 16px; border-radius: 999px; border: 1px solid var(--surface-ink); background: var(--surface-page); color: var(--surface-ink); font-weight: 700; }'
  ]
})
export class App {
  private readonly destroyRef = inject(DestroyRef);
  protected readonly auth = inject(AuthService);
  protected readonly onboarding = inject(OnboardingStore);
  private readonly shell = inject(ShellStore);

  protected readonly splashVisible = signal(true);
  protected readonly splashLeaving = signal(false);
  protected readonly showRachas = signal(this.onboarding.completed());

  protected toggleRachas(): void {
    this.showRachas.update((visible) => !visible);
  }

  private startTimer?: ReturnType<typeof setTimeout>;
  private removeTimer?: ReturnType<typeof setTimeout>;

  constructor() {
    this.startTimer = setTimeout(() => {
      this.splashLeaving.set(true);
      this.removeTimer = setTimeout(() => this.splashVisible.set(false), 240);
    }, 1050);

    this.destroyRef.onDestroy(() => this.clearSplashTimers());
  }

  protected dismissSplash(): void {
    this.clearSplashTimers();
    this.splashLeaving.set(true);
    this.splashVisible.set(false);
  }

  private clearSplashTimers(): void {
    if (this.startTimer) clearTimeout(this.startTimer);
    if (this.removeTimer) clearTimeout(this.removeTimer);
  }

  @HostListener('window:keydown.escape')
  onEscape(): void { this.shell.closeOverlays(); }

  @HostListener('window:beforeinstallprompt', ['$event'])
  onBeforeInstallPrompt(event: Event): void { this.shell.captureInstallPrompt(event); }
}
