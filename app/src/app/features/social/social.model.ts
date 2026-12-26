export interface SocialPost {
  id: string;
  title: string;
  caption: string;
  topic: string;
  channel: string;
  status: 'draft' | 'published';
  scheduledAt: string;
  createdAt: string;
}

export interface SocialDraft {
  title: string;
  topic: string;
  channel: string;
  caption: string;
  scheduledAt: string;
}

export type PostFilter = 'all' | 'published' | 'draft';

export const INITIAL_SOCIAL_DRAFT: SocialDraft = {
  title: '',
  topic: 'Futebol feminino',
  channel: 'Instagram',
  caption: '',
  scheduledAt: ''
};

export const TOPICS = ['Futebol feminino', 'Copa 2027', 'Gestão do time', 'Bastidores'] as const;
export const CHANNELS = [
  'Instagram',
  'Instagram + WhatsApp',
  'TikTok / Reels (roteiro)',
  'LinkedIn + WhatsApp',
  'Comunidade WhatsApp'
] as const;
