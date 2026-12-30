import { afterNextRender, Component, computed, ElementRef, inject, Injector, input, signal } from '@angular/core';
import { LucideCopy, LucideHandCoins } from '@lucide/angular';

export interface ChargeMessageParams {
  memberName: string;
  referenceDate: string;
  amountCents: number;
}

export function formatBrlNumberNoSymbol(amountCents: number): string {
  return new Intl.NumberFormat('pt-BR', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(amountCents / 100);
}

export function buildChargeMessage(params: ChargeMessageParams): string {
  const memberName = params.memberName.trim();
  const amount = formatBrlNumberNoSymbol(params.amountCents);
  return `Olá, ${memberName}! Sua cota da quadra (${params.referenceDate}) é de R$ ${amount}. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!`;
}

export function buildWhatsappUrl(message: string): string {
  return 'https://wa.me/?text=' + encodeURIComponent(message);
}

@Component({
  selector: 'app-charge-button',
  imports: [LucideHandCoins, LucideCopy],
  templateUrl: './charge-button.html',
  styleUrl: './charge-button.css',
})
export class ChargeButton {
  readonly memberName = input.required<string>();
  readonly referenceDate = input.required<string>();
  readonly amountCents = input.required<number>();

  private readonly copyFeedbackState = signal('');
  private readonly copyFallbackState = signal(false);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  readonly copyFeedback = this.copyFeedbackState.asReadonly();
  readonly copyFallback = this.copyFallbackState.asReadonly();
  readonly message = computed(() =>
    buildChargeMessage({
      memberName: this.memberName(),
      referenceDate: this.referenceDate(),
      amountCents: this.amountCents(),
    }),
  );

  openWhatsapp(): void {
    globalThis.open(buildWhatsappUrl(this.message()), '_blank', 'noopener');
  }

  async copyMessage(): Promise<void> {
    this.copyFeedbackState.set('');
    this.copyFallbackState.set(false);
    try {
      if (!globalThis.navigator.clipboard?.writeText) {
        throw new Error('Clipboard indisponível');
      }
      await globalThis.navigator.clipboard.writeText(this.message());
      this.copyFeedbackState.set('Mensagem copiada');
      this.copyFallbackState.set(false);
    } catch {
      this.copyFeedbackState.set('');
      this.copyFallbackState.set(true);
      afterNextRender(() => this.selectFallbackText(), { injector: this.injector });
    }
  }

  private selectFallbackText(): void {
    try {
      if (typeof document === 'undefined' || typeof document.createRange !== 'function') return;
      const element = this.host.nativeElement.querySelector('[data-testid="charge-message-fallback"]');
      const selection = globalThis.getSelection?.();
      if (!element || !selection) return;
      const range = document.createRange();
      range.selectNodeContents(element);
      selection.removeAllRanges();
      selection.addRange(range);
    } catch {
      // A cópia manual continua disponível se o ambiente bloquear seleção programática.
    }
  }
}
