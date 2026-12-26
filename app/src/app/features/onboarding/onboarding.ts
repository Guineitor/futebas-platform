import { Component, inject } from '@angular/core';
import { LucideShieldCheck } from '@lucide/angular';
import { OnboardingStore } from './onboarding.store';
import { IdentityStep } from './identity-step/identity-step';
import { VerifyStep } from './verify-step/verify-step';
import { OnboardingInvites } from '../invites/onboarding-invites/onboarding-invites';

@Component({
  selector: 'app-onboarding',
  imports: [
    IdentityStep,
    VerifyStep,
    OnboardingInvites,
    LucideShieldCheck
  ],
  templateUrl: './onboarding.html',
  styles: ':host { display: block; }',
})
export class Onboarding {

  protected readonly store = inject(OnboardingStore);
}
