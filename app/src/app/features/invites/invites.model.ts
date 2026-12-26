export type Channel = 'whatsapp' | 'telegram' | 'sms' | 'email';

export interface InviteContact {
  id: string;
  name: string;
  phone: string;
  email: string;
  selected: boolean;
  invited: boolean;
}

export interface NewContactValues {
  name: string;
  phone: string;
  email: string;
}

export const CHANNEL_OPTIONS: readonly { value: Channel; label: string }[] = [
  { value: 'whatsapp', label: 'WhatsApp' },
  { value: 'telegram', label: 'Telegram' },
  { value: 'sms', label: 'SMS' },
  { value: 'email', label: 'E-mail' }
];

export const DEFAULT_CONTACTS: readonly InviteContact[] = [
  { id: 'seed-1', name: 'Marina · Tesouraria', phone: '', email: 'marina@exemplo.com', selected: true, invited: false },
  { id: 'seed-2', name: 'Bia · Organização de jogo', phone: '11999990002', email: '', selected: true, invited: false }
];
