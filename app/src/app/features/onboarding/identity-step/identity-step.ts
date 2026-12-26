import { Component, computed, inject, signal } from '@angular/core';
import { LucideArrowRight, LucideMail, LucidePhone } from '@lucide/angular';
import { form, FormField, minLength, required, submit, validate } from '@angular/forms/signals';
import { OnboardingStore } from '../onboarding.store';
import { INITIAL_IDENTITY_DRAFT, isValidContact, type ContactMethod, type IdentityDraft } from '../onboarding.model';

@Component({
  selector: 'app-identity-step',
  imports: [
    FormField,
    LucideArrowRight,
    LucideMail,
    LucidePhone
  ],
  templateUrl: './identity-step.html',
  styles: ':host { display: block; }',
})
export class IdentityStep {

  protected readonly store = inject(OnboardingStore);
  protected readonly model = signal<IdentityDraft>({ ...INITIAL_IDENTITY_DRAFT });
  protected readonly method = computed(() => this.model().method);

  protected readonly form = form(this.model, (path) => {
    required(path.name, { message: 'Informe seu nome.' });
    minLength(path.name, 2, { message: 'Informe um nome com pelo menos 2 caracteres.' });
    required(path.club, { message: 'Informe o nome do time ou clube.' });
    minLength(path.club, 2, { message: 'O nome do time precisa ter pelo menos 2 caracteres.' });
    validate(path.contact, ({ value, valueOf }) => {
      const error = isValidContact(valueOf(path.method), value());
      return error ? { kind: 'contact', message: error } : null;
    });
  });

  protected readonly summaryError = computed(() => {
    const fields = [this.form.name(), this.form.club(), this.form.contact()];
    const invalidTouched = fields.find(field => field.touched() && field.invalid());
    return invalidTouched ? (invalidTouched.errors()[0]?.message ?? 'Revise os dados informados.') : '';
  });

  protected setMethod(method: ContactMethod): void {
    this.model.update(current => ({ ...current, method, contact: '' }));
  }

  protected onSubmit(event: Event): void {
    event.preventDefault();
    void submit(this.form, {
      action: async (field) => {
        this.store.beginVerification(field().value());
        return undefined;
      }
    });
  }
}
