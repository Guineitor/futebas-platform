import { DestroyRef, inject, signal, Service } from '@angular/core';

@Service()
export class ToastService {
  private readonly storageDestroyRef = inject(DestroyRef);
  private readonly messageState = signal('');
  private timer?: ReturnType<typeof setTimeout>;

  readonly message = this.messageState.asReadonly();

  constructor() {
    this.storageDestroyRef.onDestroy(() => {
      if (this.timer) clearTimeout(this.timer);
    });
  }

  show(text: string): void {
    if (this.timer) clearTimeout(this.timer);
    this.messageState.set(text);
    this.timer = setTimeout(() => this.messageState.set(''), 4200);
  }

  clear(): void {
    if (this.timer) clearTimeout(this.timer);
    this.messageState.set('');
  }
}
