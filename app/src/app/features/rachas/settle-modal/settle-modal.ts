import { Component, HostListener, input, output } from '@angular/core';

const BRL_FORMATTER = new Intl.NumberFormat('pt-BR', {
  style: 'currency',
  currency: 'BRL'
});

@Component({
  selector: 'app-settle-confirm-modal',
  templateUrl: './settle-modal.html',
  styleUrl: './settle-modal.css'
})
export class SettleConfirmModal {
  readonly open = input<boolean>(false);
  readonly memberName = input<string>('');
  readonly amountCents = input<number>(0);
  readonly monthLabel = input<string>('');
  readonly canUseTask = input<boolean>(true);
  readonly busy = input<boolean>(false);

  readonly confirmMoney = output<void>();
  readonly chooseTask = output<void>();
  readonly closed = output<void>();

  protected formatBrl(amountCents: number): string {
    return BRL_FORMATTER.format(amountCents / 100);
  }

  protected onClose(): void {
    if (this.open() && !this.busy()) {
      this.closed.emit();
    }
  }

  protected onBackdropClick(event: MouseEvent): void {
    if (event.target === event.currentTarget) {
      this.onClose();
    }
  }

  @HostListener('document:keydown.escape')
  protected onEscape(): void {
    this.onClose();
  }
}
