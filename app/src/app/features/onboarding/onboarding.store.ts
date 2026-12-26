import { computed, inject, signal, Service } from '@angular/core';
import { BrowserStorage } from '../../core/storage/browser-storage';
import { STORAGE_KEYS } from '../../core/constants/storage-keys';
import {
  DEFAULT_PROFILE,
  isValidContact,
  type IdentityDraft,
  type OnboardingStep,
  type Profile
} from './onboarding.model';

@Service()
export class OnboardingStore {
  private readonly storage = inject(BrowserStorage);
  private readonly profileState = signal<Profile>(this.storage.read(STORAGE_KEYS.profile, DEFAULT_PROFILE));
  private readonly stepState = signal<OnboardingStep>('identity');
  private readonly completedState = signal(this.profileState().verified);
  private readonly demoCodeState = signal('');
  private readonly codeErrorState = signal('');

  readonly profile = this.profileState.asReadonly();
  readonly step = this.stepState.asReadonly();
  readonly demoCode = this.demoCodeState.asReadonly();
  readonly codeError = this.codeErrorState.asReadonly();

  readonly verified = computed(() => this.profile().verified);
  readonly completed = this.completedState.asReadonly();
  readonly firstName = computed(() => (this.profile().name || 'Organizadora').trim().split(' ')[0]);

  beginVerification(draft: IdentityDraft): boolean {
    if (draft.name.trim().length < 2 || draft.club.trim().length < 2) return false;
    const contactError = isValidContact(draft.method, draft.contact);
    if (contactError) {
      this.codeErrorState.set(contactError);
      return false;
    }

    this.profileState.set({
      name: draft.name.trim(),
      method: draft.method,
      contact: draft.contact.trim(),
      club: draft.club.trim(),
      role: draft.role,
      verified: false
    });
    this.demoCodeState.set(this.generateDemoCode());
    this.codeErrorState.set('');
    this.completedState.set(false);
    this.stepState.set('verify');
    return true;
  }

  fillDemoCode(): string {
    this.codeErrorState.set('');
    return this.demoCode();
  }

  confirmCode(code: string): boolean {
    if (!code.trim() || code.trim() !== this.demoCode()) {
      this.codeErrorState.set('Código diferente do código de demonstração exibido acima.');
      return false;
    }
    const verified: Profile = { ...this.profile(), verified: true };
    this.profileState.set(verified);
    this.storage.write(STORAGE_KEYS.profile, verified);
    this.codeErrorState.set('');
    this.stepState.set('invite');
    return true;
  }

  finishOnboarding(): void {
    const verified: Profile = { ...this.profile(), verified: true };
    this.profileState.set(verified);
    this.storage.write(STORAGE_KEYS.profile, verified);
    this.completedState.set(true);
  }

  replay(): void {
    this.completedState.set(false);
    this.codeErrorState.set('');
    this.stepState.set('identity');
  }

  backToIdentity(): void {
    this.codeErrorState.set('');
    this.stepState.set('identity');
  }

  private generateDemoCode(): string {
    if (globalThis.crypto?.getRandomValues) {
      const values = new Uint32Array(1);
      globalThis.crypto.getRandomValues(values);
      return String(100000 + (values[0] % 900000));
    }
    return String(Math.floor(100000 + Math.random() * 900000));
  }
}
