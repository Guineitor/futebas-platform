import { inject, signal, Service } from '@angular/core';
import { isInstallPromptEvent, type InstallPromptEvent } from '../platform/browser-api';

export type ViewName = 'home' | 'social' | 'plan' | 'invites';
export type ModalName = 'settings' | 'install' | null;

@Service()
export class ShellStore {

  private readonly viewState = signal<ViewName>('home');
  private readonly menuOpenState = signal(false);
  private readonly modalState = signal<ModalName>(null);
  private readonly notificationStatusState = signal('');
  private installPrompt?: InstallPromptEvent;

  readonly view = this.viewState.asReadonly();
  readonly menuOpen = this.menuOpenState.asReadonly();
  readonly modal = this.modalState.asReadonly();
  readonly notificationStatus = this.notificationStatusState.asReadonly();

  navigate(target: ViewName): void {
    this.viewState.set(target);
    this.menuOpenState.set(false);
    window.scrollTo({ top: 0, left: 0, behavior: 'instant' });
  }

  openMenu(): void { this.menuOpenState.set(true); }
  closeMenu(): void { this.menuOpenState.set(false); }
  closeOverlays(): void {
    this.modalState.set(null);
    this.menuOpenState.set(false);
  }
  closeModal(): void { this.modalState.set(null); }
  openModal(modal: Exclude<ModalName, null>): void { this.modalState.set(modal); }

  captureInstallPrompt(event: Event): void {
    if (!isInstallPromptEvent(event)) return;
    event.preventDefault();
    this.installPrompt = event;
  }

  async installApp(): Promise<void> {
    if (this.installPrompt) {
      const prompt = this.installPrompt;
      this.installPrompt = undefined;
      await prompt.prompt();
      this.closeModal();
      return;
    }
    this.openModal('install');
  }

  async enableNotifications(): Promise<void> {
    if (!('Notification' in window)) {
      this.notificationStatusState.set('Este navegador não oferece notificações web.');
      return;
    }
    const permission = await Notification.requestPermission();
    this.notificationStatusState.set(
      permission === 'granted'
        ? 'Permissão concedida. O envio real ainda exige push/backend.'
        : 'Permissão não concedida; nenhum alerta será enviado.'
    );
  }
}
