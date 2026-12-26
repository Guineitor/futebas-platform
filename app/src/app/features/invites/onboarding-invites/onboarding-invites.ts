import { Component, inject } from '@angular/core';
import { LucideArrowRight, LucideShare2, LucideShieldCheck, LucideUpload, LucideUsers } from '@lucide/angular';
import { InvitesStore } from '../invites.store';
import { CHANNEL_OPTIONS } from '../invites.model';
import { OnboardingStore } from '../../onboarding/onboarding.store';
import { ManualContactForm } from '../manual-contact-form/manual-contact-form';

@Component({
  selector: 'app-onboarding-invites',
  imports: [
    ManualContactForm,
    LucideArrowRight,
    LucideShare2,
    LucideShieldCheck,
    LucideUpload,
    LucideUsers
  ],
  templateUrl: './onboarding-invites.html',
  styles: ':host { display: block; }',
})
export class OnboardingInvites {

  protected readonly store = inject(InvitesStore);
  protected readonly channelOptions = CHANNEL_OPTIONS;
  private readonly onboarding = inject(OnboardingStore);

  protected onConsentChange(event: Event): void {
    this.store.setConsent((event.target as HTMLInputElement).checked);
  }

  protected share(): void { void this.store.shareInvite(); }
  protected finish(): void { this.onboarding.finishOnboarding(); }
}
