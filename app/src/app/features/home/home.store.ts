import { inject, signal, Service } from '@angular/core';
import { BrowserStorage } from '../../core/storage/browser-storage';
import { STORAGE_KEYS } from '../../core/constants/storage-keys';
import { ToastService } from '../../core/ui/toast.service';

@Service()
export class HomeStore {
  private readonly storage = inject(BrowserStorage);
  private readonly toast = inject(ToastService);

  private readonly directionState = signal<string>(this.storage.read<string>(STORAGE_KEYS.direction, '') || '');
  private readonly candidateState = signal(this.directionState());

  readonly direction = this.directionState.asReadonly();
  readonly candidate = this.candidateState.asReadonly();

  selectDirection(direction: string): void { this.candidateState.set(direction); }

  saveDirection(): void {
    const value = this.candidateState();
    if (!value) {
      this.toast.show('Escolha uma direção ou mantenha a Home livre.');
      return;
    }
    this.directionState.set(value);
    this.storage.write(STORAGE_KEYS.direction, value);
    this.toast.show('Direção registrada. O módulo em si continua no backlog — a Home não finge dados.');
  }

  clearDirection(): void {
    this.directionState.set('');
    this.candidateState.set('');
    this.storage.remove(STORAGE_KEYS.direction);
    this.toast.show('Home voltou ao estado livre.');
  }
}
