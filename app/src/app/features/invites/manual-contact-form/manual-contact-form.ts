import { Component, computed, inject, input, signal } from '@angular/core';
import { LucidePlus } from '@lucide/angular';
import { form, FormField, required, submit, validate } from '@angular/forms/signals';
import { ToastService } from '../../../core/ui/toast.service';
import { InvitesStore } from '../invites.store';

@Component({
  selector: 'app-manual-contact-form',
  imports: [
    FormField,
    LucidePlus
  ],
  templateUrl: './manual-contact-form.html',
  styles: ':host { display: block; }',
})
export class ManualContactForm {

  readonly containerClass = input('manual-grid');
  readonly prefix = input('contact');
  private readonly store = inject(InvitesStore);
  private readonly toast = inject(ToastService);

  protected readonly model = signal({ name: '', phone: '', email: '' });
  protected readonly form = form(this.model, (path) => {
    required(path.name, { message: 'Preencha o nome do contato.' });
    validate(path.email, ({ value, valueOf }) => {
      if (!value().trim() && !valueOf(path.phone).trim()) {
        return { kind: 'missingContact', message: 'Preencha o nome e ao menos um telefone ou e-mail.' };
      }
      return null;
    });
  });

  protected readonly summaryError = computed(() => {
    const fields = [this.form.name(), this.form.email()];
    const invalid = fields.find(field => field.touched() && field.invalid());
    return invalid ? (invalid.errors()[0]?.message ?? 'Revise o contato informado.') : '';
  });

  protected onSubmit(event: Event): void {
    event.preventDefault();
    void submit(this.form, {
      action: async (field) => {
        const value = field().value();
        this.store.addContact(value.name, value.phone, value.email);
        this.model.set({ name: '', phone: '', email: '' });
        this.toast.show('Contato adicionado à lista local.');
        return undefined;
      }
    });
  }
}
