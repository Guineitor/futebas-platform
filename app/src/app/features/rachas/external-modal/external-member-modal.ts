import { HttpErrorResponse } from '@angular/common/http';
import {
  AfterViewChecked,
  Component,
  DestroyRef,
  ElementRef,
  HostListener,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { FormField, form, submit, validate } from '@angular/forms/signals';
import { firstValueFrom } from 'rxjs';
import {
  ExternalMemberApiService,
  ExternalMemberItem,
} from './external-member-api.service';

function apiErrorMessage(err: unknown): string {
  const fallback = 'Não foi possível cadastrar a pessoa sem conta. Tente novamente.';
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
 * Modal autocontido para cadastrar membro externo sem conta.
 * Emite `saved(item)` no sucesso sem auto-fechar: o pai fecha (`open = false`)
 * e recarrega a lista ao receber `(saved)`.
 */
@Component({
  selector: 'app-external-member-modal',
  imports: [FormField],
  templateUrl: './external-member-modal.html',
  styleUrl: './external-member-modal.css',
})
export class ExternalMemberModal implements AfterViewChecked {
  private readonly api = inject(ExternalMemberApiService);
  private readonly destroyRef = inject(DestroyRef);

  readonly open = input<boolean>(false);
  readonly teamId = input<string>('');

  readonly closed = output<void>();
  readonly saved = output<ExternalMemberItem>();

  private readonly panel = viewChild<ElementRef<HTMLElement>>('panel');
  private triggerElement: HTMLElement | null = null;
  private dialogActive = false;

  private readonly model = signal<{ nickname: string }>({ nickname: '' });

  readonly submitting = signal(false);
  protected readonly errorMessage = signal('');

  readonly form = form(this.model, (path) => {
    validate(path.nickname, ({ value }) => {
      const length = value().trim().length;
      if (length < 2 || length > 80) {
        return {
          kind: 'nicknameLength',
          message: 'Informe um nome ou apelido de 2 a 80 caracteres.',
        };
      }
      return null;
    });
  });

  constructor() {
    this.destroyRef.onDestroy(() => {
      if (this.dialogActive) {
        this.dialogActive = false;
        this.restoreFocus();
      }
    });
  }

  ngAfterViewChecked(): void {
    if (this.open() && !this.dialogActive) {
      this.model.set({ nickname: '' });
      this.errorMessage.set('');
      this.triggerElement = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      this.dialogActive = true;
      const panelEl = this.panel()?.nativeElement;
      const inputEl = panelEl?.querySelector<HTMLElement>('#external-member-nickname');
      (inputEl ?? this.focusables()[0] ?? panelEl)?.focus();
    } else if (!this.open() && this.dialogActive) {
      this.dialogActive = false;
      this.restoreFocus();
    }
  }

  @HostListener('document:keydown.escape')
  protected onEscape(): void {
    if (this.open() && !this.submitting()) this.close();
  }

  @HostListener('document:keydown', ['$event'])
  protected onTab(event: Event): void {
    const keyEvent = event as KeyboardEvent;
    if (keyEvent.key !== 'Tab' || !this.open() || !this.dialogActive) return;
    const panelEl = this.panel()?.nativeElement;
    const items = this.focusables();
    if (!panelEl || items.length === 0) return;
    const active = document.activeElement;
    const first = items[0];
    const last = items[items.length - 1];
    if (keyEvent.shiftKey && (active === first || !panelEl.contains(active))) {
      keyEvent.preventDefault();
      last.focus();
    } else if (!keyEvent.shiftKey && (active === last || !panelEl.contains(active))) {
      keyEvent.preventDefault();
      first.focus();
    }
  }

  protected close(): void {
    if (this.submitting() || !this.open()) return;
    this.model.set({ nickname: '' });
    this.errorMessage.set('');
    this.closed.emit();
  }

  protected onBackdropClick(event: MouseEvent): void {
    if (event.target === event.currentTarget) this.close();
  }

  protected onSubmit(event: Event): void {
    event.preventDefault();
    if (this.submitting()) return;
    if (!this.teamId()) {
      this.errorMessage.set('Selecione um racha para cadastrar a pessoa sem conta.');
      return;
    }
    this.errorMessage.set('');

    void submit(this.form, {
      action: async (field) => {
        if (this.submitting()) return undefined;
        const nickname = field().value().nickname.trim();
        this.submitting.set(true);
        this.errorMessage.set('');
        try {
          const item = await firstValueFrom(this.api.addExternal(this.teamId(), nickname));
          this.saved.emit(item);
        } catch (err) {
          this.errorMessage.set(apiErrorMessage(err));
        } finally {
          this.submitting.set(false);
        }
        return undefined;
      },
    });
  }

  private focusables(): HTMLElement[] {
    const panelEl = this.panel()?.nativeElement;
    if (!panelEl) return [];
    const selector =
      'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';
    return Array.from(panelEl.querySelectorAll<HTMLElement>(selector)).filter(
      (el) => el.getAttribute('aria-hidden') !== 'true',
    );
  }

  private restoreFocus(): void {
    const trigger = this.triggerElement;
    this.triggerElement = null;
    if (trigger && document.contains(trigger)) trigger.focus();
  }
}
