import { Component, inject } from '@angular/core';
import { LucideCircleCheck, LucideExternalLink, LucideMail, LucideMessageCircle, LucidePhone, LucideSend, LucideShare2, LucideTrash, LucideUpload, LucideUsers } from '@lucide/angular';
import { InvitesStore } from './invites.store';
import { ManualContactForm } from './manual-contact-form/manual-contact-form';

@Component({
  selector: 'app-invites',
  imports: [
    ManualContactForm,
    LucideCircleCheck,
    LucideExternalLink,
    LucideMail,
    LucideMessageCircle,
    LucidePhone,
    LucideSend,
    LucideShare2,
    LucideTrash,
    LucideUpload,
    LucideUsers
  ],
  templateUrl: './invites.html',
  styles: ':host { display: block; }',
})
export class Invites {

  protected readonly invites = inject(InvitesStore);
  protected contactDetail(c: { phone: string; email: string }): string { return [c.phone, c.email].filter(Boolean).join(' · ') || 'Sem contato'; }
  protected onSelectAllChange(event: Event): void {
    this.invites.toggleAllContacts((event.target as HTMLInputElement).checked);
  }
  protected shareInvite(): void { void this.invites.shareInvite(); }
}
