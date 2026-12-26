import { Component, inject } from '@angular/core';
import { LucideBell, LucideCalendarDays, LucideDownload, LucideExternalLink, LucideHouse, LucideMenu, LucideSettings2, LucideShare2, LucideShieldCheck, LucideUsers, LucideX } from '@lucide/angular';
import { ShellStore } from '../../core/shell/shell.store';
import { OnboardingStore } from '../../features/onboarding/onboarding.store';
import { InvitesStore } from '../../features/invites/invites.store';
import { Home } from '../../features/home/home';
import { Invites } from '../../features/invites/invites';
import { Social } from '../../features/social/social';
import { Plan } from '../../features/plan/plan';

@Component({
  selector: 'app-shell',
  imports: [
    Home,
    Invites,
    Social,
    Plan,
    LucideBell,
    LucideCalendarDays,
    LucideDownload,
    LucideExternalLink,
    LucideHouse,
    LucideMenu,
    LucideSettings2,
    LucideShare2,
    LucideShieldCheck,
    LucideUsers,
    LucideX
  ],
  templateUrl: './app-shell.html',
  styles: ':host { display: block; }',
})
export class AppShell {

  protected readonly shell = inject(ShellStore);
  protected readonly onboarding = inject(OnboardingStore);
  protected readonly invites = inject(InvitesStore);
}
