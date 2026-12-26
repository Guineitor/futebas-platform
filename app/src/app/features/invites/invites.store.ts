import { computed, inject, signal, Service } from '@angular/core';
import { BrowserStorage } from '../../core/storage/browser-storage';
import { STORAGE_KEYS } from '../../core/constants/storage-keys';
import { ToastService } from '../../core/ui/toast.service';
import { OnboardingStore } from '../onboarding/onboarding.store';
import type { ContactPickerNavigator } from '../../core/platform/browser-api';
import { buildInviteUrl, invitationText } from './invitation-url';
import { DEFAULT_CONTACTS, type Channel, type InviteContact } from './invites.model';

@Service()
export class InvitesStore {
  private readonly storage = inject(BrowserStorage);
  private readonly toast = inject(ToastService);
  private readonly onboarding = inject(OnboardingStore);

  private readonly contactsState = signal<InviteContact[]>(this.storage.read(STORAGE_KEYS.contacts, []));
  private readonly preferredChannelState = signal<Channel>('whatsapp');
  private readonly pickerBusyState = signal(false);
  private readonly contactErrorState = signal('');
  private readonly showInviteExamplesState = signal(false);
  private readonly consentContactsState = signal(true);

  readonly contacts = this.contactsState.asReadonly();
  readonly preferredChannel = this.preferredChannelState.asReadonly();
  readonly pickerBusy = this.pickerBusyState.asReadonly();
  readonly contactError = this.contactErrorState.asReadonly();
  readonly showInviteExamples = this.showInviteExamplesState.asReadonly();
  readonly consentContacts = this.consentContactsState.asReadonly();

  readonly selectedContactsCount = computed(() => this.contacts().filter(c => c.selected).length);
  readonly invitedCount = computed(() => this.contacts().filter(c => c.invited).length);
  readonly nextPendingContact = computed<InviteContact | undefined>(() =>
    this.contacts().find(c => c.selected && !c.invited)
  );
  readonly invitationText = computed(() => invitationText(this.onboarding.profile().club));
  readonly contactsSupported = typeof navigator !== 'undefined' && 'contacts' in navigator;

  inviteUrl(contact: InviteContact): string {
    return buildInviteUrl(contact, this.preferredChannel(), this.onboarding.profile().club);
  }

  setChannel(channel: Channel): void { this.preferredChannelState.set(channel); }
  setConsent(value: boolean): void { this.consentContactsState.set(value); }

  addContact(name: string, phone = '', email = ''): boolean {
    const cleanName = name.trim();
    const cleanPhone = phone.trim();
    const cleanEmail = email.trim();
    if (!cleanName || (!cleanPhone && !cleanEmail)) {
      this.contactErrorState.set('Preencha o nome e ao menos um telefone ou e-mail.');
      return false;
    }
    const contact: InviteContact = {
      id: `c-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      name: cleanName,
      phone: cleanPhone,
      email: cleanEmail,
      selected: true,
      invited: false
    };
    this.contactErrorState.set('');
    this.commitContacts([...this.contacts(), contact]);
    return true;
  }

  toggleContact(id: string): void {
    this.commitContacts(this.contacts().map(c => c.id === id ? { ...c, selected: !c.selected } : c));
  }

  removeContact(id: string): void {
    this.commitContacts(this.contacts().filter(c => c.id !== id));
  }

  toggleAllContacts(checked: boolean): void {
    this.commitContacts(this.contacts().map(c => ({ ...c, selected: checked })));
  }

  markInvited(id: string): void {
    this.commitContacts(this.contacts().map(c => c.id === id ? { ...c, invited: true } : c));
  }

  seedExamples(): void {
    const seeds = DEFAULT_CONTACTS.map(c => ({ ...c }));
    const merged = [...this.contacts()];
    for (const seed of seeds) {
      if (!merged.some(c => c.id === seed.id)) merged.push(seed);
    }
    this.showInviteExamplesState.set(true);
    this.commitContacts(merged);
    this.toast.show('Contatos fictícios de teste carregados. Nada será enviado automaticamente.');
  }

  async pickDeviceContacts(): Promise<void> {
    if (!this.contactsSupported) {
      this.toast.show('A seleção direta de agenda não está disponível neste navegador. Use adição manual ou CSV.');
      return;
    }
    this.pickerBusyState.set(true);
    try {
      const nav = navigator as ContactPickerNavigator;
      const items = await nav.contacts.select(['name', 'tel', 'email'], { multiple: true });
      let next = [...this.contacts()];
      for (const item of items) {
        const name = item.name?.[0] || 'Contato';
        const phone = item.tel?.[0] || '';
        const email = item.email?.[0] || '';
        if (name.trim() && (phone || email)) {
          next.push({
            id: `c-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
            name: name.trim(), phone: phone.trim(), email: email.trim(), selected: true, invited: false
          });
        }
      }
      this.commitContacts(next);
      this.toast.show(`${items.length} contato(s) adicionado(s) apenas neste dispositivo.`);
    } catch (error) {
      if ((error as DOMException)?.name !== 'AbortError') {
        this.toast.show('Não foi possível abrir a agenda. Você ainda pode adicionar manualmente ou importar CSV.');
      }
    } finally {
      this.pickerBusyState.set(false);
    }
  }

  async importCsvFromEvent(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    const text = await file.text();
    let count = 0;
    for (const line of text.split(/\r?\n/).slice(0, 100)) {
      const [name = '', phone = '', email = ''] = line.split(/[;,\t]/).map(part => part.trim());
      if (!name || /^nome$/i.test(name)) continue;
      if (this.addContact(name, phone, email)) count++;
    }
    input.value = '';
    this.toast.show(`${count} contato(s) lidos do CSV. Revise antes de convidar.`);
  }

  async shareInvite(): Promise<void> {
    if (navigator.share) {
      try {
        await navigator.share({ title: 'Futebas', text: this.invitationText(), url: 'https://futebas.app' });
        return;
      } catch (error) {
        if ((error as DOMException)?.name === 'AbortError') return;
      }
    }
    await this.copyText(this.invitationText());
  }

  async copyText(text: string): Promise<void> {
    try {
      await navigator.clipboard.writeText(text);
      this.toast.show('Texto copiado para a área de transferência.');
    } catch {
      this.toast.show('Não foi possível copiar automaticamente. Selecione e copie manualmente.');
    }
  }

  private commitContacts(next: InviteContact[]): void {
    this.contactsState.set(next);
    this.storage.write(STORAGE_KEYS.contacts, next);
  }
}
