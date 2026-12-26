import { Component, inject, signal } from '@angular/core';
import { LucideCheck, LucideSmartphone } from '@lucide/angular';
import { form, FormField, maxLength, pattern, required } from '@angular/forms/signals';
import { ToastService } from '../../../core/ui/toast.service';
import { OnboardingStore } from '../onboarding.store';

@Component({
  selector: 'app-verify-step',
  imports: [
    FormField,
    LucideCheck,
    LucideSmartphone
  ],
  templateUrl: './verify-step.html',
  styles: ':host { display: block; }',
})
export class VerifyStep {

  protected readonly store = inject(OnboardingStore);
  private readonly toast = inject(ToastService);
  protected readonly model = signal({ code: '' });
  protected readonly form = form(this.model, (path) => {
    required(path.code, { message: 'Digite o código de 6 dígitos.' });
    maxLength(path.code, 6, { message: 'O código aceita no máximo 6 dígitos.' });
    pattern(path.code, /^\d{6}$/, { message: 'O código precisa ter exatamente 6 dígitos.' });
  });

  protected useDemoCode(): void {
    this.model.set({ code: this.store.fillDemoCode() });
  }

  protected confirm(): void {
    const code = this.form.code().value();
    this.store.confirmCode(code);
  }

  protected async copyCode(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.store.demoCode());
      this.toast.show('Código de demonstração copiado.');
    } catch {
      this.toast.show('Selecione o código exibido e copie manualmente.');
    }
  }
}
