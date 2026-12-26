import { Component, inject } from '@angular/core';
import { LucideBell, LucideCheck, LucideDownload, LucideRefreshCw, LucideX } from '@lucide/angular';
import { ShellStore } from '../../core/shell/shell.store';
import { OnboardingStore } from '../../features/onboarding/onboarding.store';
import { ToastService } from '../../core/ui/toast.service';

@Component({
  selector: 'app-overlays',
  imports: [
    LucideBell,
    LucideCheck,
    LucideDownload,
    LucideRefreshCw,
    LucideX
  ],
  templateUrl: './app-overlays.html',
  styles: ':host { display: block; }',
})
export class AppOverlays {

  protected readonly shell = inject(ShellStore);
  protected readonly onboarding = inject(OnboardingStore);
  protected readonly toast = inject(ToastService);

  protected replayOnboarding(): void {
    this.shell.closeModal();
    this.onboarding.replay();
  }
}
