import { Component, DestroyRef, HostListener, inject, signal } from '@angular/core';
import { OnboardingStore } from './features/onboarding/onboarding.store';
import { ShellStore } from './core/shell/shell.store';
import { SplashScreen } from './layout/splash-screen/splash-screen';
import { Onboarding } from './features/onboarding/onboarding';
import { AppOverlays } from './layout/app-overlays/app-overlays';
import { AuthService } from './core/auth/auth.service';
import { TeamContext } from './core/team/team-context';
import { Login } from './features/login/login';
import { Rachas } from './features/rachas/rachas';
import { Jogo } from './features/jogo/jogo';
import { Caixa } from './features/caixa/caixa';
import { Tarefas } from './features/tarefas/tarefas';

export type MvpTab = 'rachas' | 'jogo' | 'caixa' | 'tarefas';

@Component({
  selector: 'app-root',
  imports: [
    SplashScreen,
    Onboarding,
    AppOverlays,
    Login,
    Rachas,
    Jogo,
    Caixa,
    Tarefas
  ],
  templateUrl: './app.html',
  styles: [
    `
      .app-root { min-height: 100dvh; width: 100%; max-width: 100%; overflow-x: clip; }
      .mvp-header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; padding: 14px 16px; background: var(--surface-brand); color: var(--text-main); border-bottom: 1px solid oklch(41.6% 0.075 179.4 / 0.16); }
      .mvp-brand { display: flex; flex-wrap: wrap; align-items: baseline; gap: 8px 14px; min-width: 0; max-width: 100%; }
      .mvp-logo { font-family: var(--font-display); font-size: 1.5rem; font-weight: 800; letter-spacing: -0.02em; text-transform: uppercase; }
      .mvp-team-name { font-size: 0.95rem; font-weight: 600; color: var(--text-muted); overflow-wrap: anywhere; }
      .mvp-logout-btn, .mvp-tabs button, .mvp-onboarding-skip { min-height: 44px; min-width: 44px; border-radius: 999px; border: 1.5px solid var(--surface-ink); font: inherit; font-weight: 700; cursor: pointer; padding: 8px 18px; }
      .mvp-logout-btn { background: var(--surface-page); color: var(--text-main); flex-shrink: 0; }
      .mvp-tabs { display: flex; flex-wrap: wrap; gap: 8px; padding: 12px 16px; max-width: 1080px; margin: 0 auto; box-sizing: border-box; }
      .mvp-tabs button { background: var(--surface-page); color: var(--text-main); flex: 1 1 auto; }
      .mvp-tabs button.active { background: var(--surface-ink); color: var(--surface-page); box-shadow: 0 2px 0 oklch(41.6% 0.075 179.4 / 0.2); }
      .mvp-content { width: 100%; max-width: 1080px; margin: 0 auto; padding: 0 16px 32px; box-sizing: border-box; }
      .mvp-onboarding-bar { display: flex; justify-content: center; padding: 12px 16px; background: var(--surface-page); }
      .mvp-onboarding-skip { background: var(--accent-primary); color: var(--text-main); }
      .app-root button:focus-visible { outline: 3px solid var(--accent-highlight); outline-offset: 3px; }
    `
  ]
})
export class App {
  private readonly destroyRef = inject(DestroyRef);
  private readonly shell = inject(ShellStore);
  protected readonly auth = inject(AuthService);
  protected readonly onboarding = inject(OnboardingStore);
  protected readonly teamContext = inject(TeamContext);

  protected readonly splashVisible = signal(true);
  protected readonly splashLeaving = signal(false);
  protected readonly skipOnboardingGate = signal(false);
  protected readonly activeTab = signal<MvpTab>('rachas');
  protected readonly tabs = [
    { id: 'rachas', label: 'Racha' },
    { id: 'jogo', label: 'Jogo' },
    { id: 'caixa', label: 'Caixa' },
    { id: 'tarefas', label: 'Tarefas' }
  ] as const;

  private startTimer?: ReturnType<typeof setTimeout>;
  private removeTimer?: ReturnType<typeof setTimeout>;

  constructor() {
    this.startTimer = setTimeout(() => {
      this.splashLeaving.set(true);
      this.removeTimer = setTimeout(() => this.splashVisible.set(false), 240);
    }, 1050);

    this.destroyRef.onDestroy(() => this.clearSplashTimers());
  }

  protected selectTab(tab: MvpTab): void {
    this.activeTab.set(tab);
  }

  protected enterMvpFromOnboarding(): void {
    this.skipOnboardingGate.set(true);
  }

  protected onLogout(): void {
    this.activeTab.set('rachas');
    this.skipOnboardingGate.set(false);
    void this.auth.logout();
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
