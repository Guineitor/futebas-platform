import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, input, output, signal } from '@angular/core';
import { FormField, form, required, submit, validate } from '@angular/forms/signals';
import { firstValueFrom } from 'rxjs';
import { PaymentTasksApiService } from './payment-tasks-api.service';
import {
  CreatePaymentTaskInput,
  PAYMENT_TASK_OPTIONS,
  PaymentTaskItem,
  PaymentTaskKey,
  PaymentTaskTargetType
} from './task-payment.model';

interface TaskPaymentModel {
  taskKey: PaymentTaskKey | '';
  note: string;
}

function apiErrorMessage(err: unknown): string {
  const fallback = 'Não foi possível registrar a tarefa. Tente novamente.';
  if (err instanceof HttpErrorResponse && typeof err.error === 'object' && err.error !== null) {
    const outer = err.error as { error?: unknown };
    if (typeof outer.error === 'object' && outer.error !== null) {
      const inner = outer.error as { message?: unknown };
      if (typeof inner.message === 'string' && inner.message.trim()) return inner.message;
    }
  }
  return fallback;
}

/**
 * Modal self-contained de confirmação de pagamento por tarefa.
 * Emite `saved(item)` no sucesso sem auto-fechar: o pai (FUT-35) deve fechar
 * (`open = false`) e recarregar a lista ao receber `(saved)`.
 */
@Component({
  selector: 'app-task-payment-modal',
  imports: [FormField],
  templateUrl: './task-payment-modal.html',
  styleUrl: './task-payment-modal.css'
})
export class TaskPaymentModal {
  private readonly api = inject(PaymentTasksApiService);

  readonly open = input<boolean>(false);
  readonly teamId = input.required<string>();
  readonly memberName = input.required<string>();
  readonly targetType = input.required<PaymentTaskTargetType>();
  readonly targetId = input.required<string>();
  readonly month = input<string | null>(null);
  readonly gameId = input<string | null>(null);

  readonly saved = output<PaymentTaskItem>();
  readonly closed = output<void>();

  protected readonly taskOptions = PAYMENT_TASK_OPTIONS;
  private readonly model = signal<TaskPaymentModel>({ taskKey: '', note: '' });
  protected readonly taskKey = computed(() => this.model().taskKey);

  readonly submitting = signal(false);
  protected readonly errorMessage = signal('');

  readonly form = form(this.model, (path) => {
    required(path.taskKey, { message: 'Selecione a tarefa.' });
    validate(path.note, ({ value, valueOf }) => {
      const note = value().trim();
      if (valueOf(path.taskKey) === 'outros' && note.length < 3) {
        return {
          kind: 'noteTooShort',
          message: 'Descreva a tarefa em “Outros” com pelo menos 3 caracteres.'
        };
      }
      if (note.length > 200) {
        return {
          kind: 'noteTooLong',
          message: 'Use no máximo 200 caracteres na observação.'
        };
      }
      return null;
    });
  });

  protected close(): void {
    if (this.submitting()) return;
    this.model.set({ taskKey: '', note: '' });
    this.errorMessage.set('');
    this.closed.emit();
  }

  protected onSubmit(event: Event): void {
    event.preventDefault();
    if (this.submitting()) return;
    this.errorMessage.set('');

    void submit(this.form, {
      action: async (field) => {
        const month = this.month();
        const gameId = this.gameId();
        if (!month && !gameId) {
          this.errorMessage.set('Informe o mês ou o jogo para registrar a tarefa.');
          return undefined;
        }

        const value = field().value();
        const input: CreatePaymentTaskInput = {
          targetType: this.targetType(),
          targetId: this.targetId(),
          taskKey: value.taskKey as PaymentTaskKey,
          note: value.note.trim()
        };
        if (month) input.month = month;
        else if (gameId) input.gameId = gameId;

        this.submitting.set(true);
        try {
          const item = await firstValueFrom(this.api.create(this.teamId(), input));
          this.saved.emit(item);
        } catch (err) {
          this.errorMessage.set(apiErrorMessage(err));
        } finally {
          this.submitting.set(false);
        }
        return undefined;
      }
    });
  }
}
