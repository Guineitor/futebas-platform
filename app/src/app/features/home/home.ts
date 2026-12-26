import { Component, inject } from '@angular/core';
import { LucideArrowRight, LucideChevronRight, LucideMessageCircle, LucideTrophy, LucideWallet } from '@lucide/angular';
import { HomeStore } from './home.store';
import { OnboardingStore } from '../onboarding/onboarding.store';
import { ShellStore } from '../../core/shell/shell.store';

@Component({
  selector: 'app-home',
  imports: [
    LucideArrowRight,
    LucideChevronRight,
    LucideMessageCircle,
    LucideTrophy,
    LucideWallet
  ],
  templateUrl: './home.html',
  styles: ':host { display: block; }',
})
export class Home {

  protected readonly store = inject(HomeStore);
  protected readonly onboarding = inject(OnboardingStore);
  protected readonly shell = inject(ShellStore);
}
