import { Component, DestroyRef, HostListener, effect, inject, signal } from '@angular/core';
import { LucideChartColumn, LucideCheck, LucideChevronsUpDown, LucideHouse, LucideSettings } from '@lucide/angular';
import { OnboardingStore } from './features/onboarding/onboarding.store';
import { ShellStore } from './core/shell/shell.store';
import { SplashScreen } from './layout/splash-screen/splash-screen';
import { Onboarding } from './features/onboarding/onboarding';
import { AuthService } from './core/auth/auth.service';
import { TeamContext } from './core/team/team-context';
import { Role } from './core/team/team.model';
import { Login } from './features/login/login';
import { Rachas } from './features/rachas/rachas';
import { Jogo } from './features/jogo/jogo';
import { Caixa } from './features/caixa/caixa';
import { Tarefas } from './features/tarefas/tarefas';
import { Stats } from './features/stats/stats';
import { Settings } from './features/settings/settings';

export type HomeSubTab = 'rachas' | 'jogo' | 'caixa' | 'tarefas';
export type MvpTab = HomeSubTab;
export type BottomTab = 'inicio' | 'estatisticas' | 'ajustes';

@Component({
  selector: 'app-root',
  imports: [
    SplashScreen,
    Onboarding,
    Login,
    Rachas,
    Jogo,
    Caixa,
    Tarefas,
    Stats,
    Settings,
    LucideHouse,
    LucideChartColumn,
    LucideSettings,
    LucideChevronsUpDown,
    LucideCheck
  ],
  templateUrl: './app.html',
  styleUrl: './app.css'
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
  protected readonly activeTab = signal<BottomTab>('inicio');
  protected readonly homeSubTab = signal<HomeSubTab>('rachas');
  protected readonly rachaMenuOpen = signal(false);

  protected readonly tabs = [
    { id: 'rachas', label: 'Racha' },
    { id: 'jogo', label: 'Jogos' },
    { id: 'caixa', label: 'Caixa' },
    { id: 'tarefas', label: 'Tarefas' }
  ] as const;

  protected readonly bottomTabs = [
    { id: 'inicio', label: 'Início' },
    { id: 'estatisticas', label: 'Estatísticas' },
    { id: 'ajustes', label: 'Ajustes' }
  ] as const;

  private readonly roleLabels: Record<Role, string> = {
    presidente: 'Presidente',
    tesoureira: 'Tesoureira',
    membro: 'Membro'
  };

  private startTimer?: ReturnType<typeof setTimeout>;
  private removeTimer?: ReturnType<typeof setTimeout>;
  private wasAuthenticated = false;

  constructor() {
    this.startTimer = setTimeout(() => {
      this.splashLeaving.set(true);
      this.removeTimer = setTimeout(() => this.splashVisible.set(false), 240);
    }, 1050);

    effect(() => {
      const isAuthenticated = this.auth.isAuthenticated();
      if (isAuthenticated && !this.wasAuthenticated) {
        this.wasAuthenticated = true;
        void this.teamContext.loadTeams();
      } else if (!isAuthenticated && this.wasAuthenticated) {
        this.wasAuthenticated = false;
        this.resetShellState();
      }
    });

    this.destroyRef.onDestroy(() => this.clearSplashTimers());
  }

  protected selectBottomTab(tab: BottomTab): void {
    this.activeTab.set(tab);
    this.rachaMenuOpen.set(false);
  }

  protected selectHomeSubTab(tab: HomeSubTab): void {
    this.homeSubTab.set(tab);
  }

  protected chooseTeam(teamId: string): void {
    this.teamContext.selectTeam(teamId);
    this.rachaMenuOpen.set(false);
    this.homeSubTab.set('rachas');
  }

  protected roleLabel(role: Role): string {
    return this.roleLabels[role];
  }

  protected retryLoadTeams(): void {
    void this.teamContext.loadTeams();
  }

  protected enterMvpFromOnboarding(): void {
    this.skipOnboardingGate.set(true);
  }

  protected onRachaCreatedFromSettings(): void {
    this.activeTab.set('inicio');
    this.homeSubTab.set('rachas');
    this.rachaMenuOpen.set(false);
  }

  protected onLogout(): void {
    this.resetShellState();
    void this.auth.logout();
  }

  protected resetShellState(): void {
    this.activeTab.set('inicio');
    this.homeSubTab.set('rachas');
    this.skipOnboardingGate.set(false);
    this.rachaMenuOpen.set(false);
    this.teamContext.reset();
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
  onEscape(): void {
    this.rachaMenuOpen.set(false);
    this.shell.closeOverlays();
  }

  @HostListener('window:beforeinstallprompt', ['$event'])
  onBeforeInstallPrompt(event: Event): void { this.shell.captureInstallPrompt(event); }
}
