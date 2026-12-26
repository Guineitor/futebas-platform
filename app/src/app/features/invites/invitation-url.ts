import type { Channel, InviteContact } from './invites.model';

export function invitationText(club: string): string {
  return `Oi! Estou organizando o ${club || 'nosso time'} no Futebas — app independente para cuidar do campo, do caixa, das tarefas e da rotina de jogo. Topa conhecer comigo?`;
}

export function buildInviteUrl(contact: InviteContact, channel: Channel, club: string): string {
  const message = encodeURIComponent(invitationText(club));
  const phone = contact.phone.replace(/\D/g, '');
  const brPhone = phone && !phone.startsWith('55') && phone.length <= 11 ? `55${phone}` : phone;

  if (channel === 'email') {
    const email = contact.email || contact.name;
    return `mailto:${encodeURIComponent(email)}?subject=${encodeURIComponent('Convite para o time no Futebas')}&body=${message}`;
  }
  if (channel === 'sms') return `sms:${brPhone || ''}?body=${message}`;
  if (channel === 'telegram') {
    return `https://t.me/share/url?url=${encodeURIComponent('https://futebas.app')}&text=${message}`;
  }
  return brPhone ? `https://wa.me/${brPhone}?text=${message}` : `https://wa.me/?text=${message}`;
}
