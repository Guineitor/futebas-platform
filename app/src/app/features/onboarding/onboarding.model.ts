export type ContactMethod = 'email' | 'phone';
export type OnboardingStep = 'identity' | 'verify' | 'invite';

export interface Profile {
  name: string;
  method: ContactMethod;
  contact: string;
  club: string;
  role: string;
  verified: boolean;
}

export interface IdentityDraft {
  name: string;
  method: ContactMethod;
  contact: string;
  club: string;
  role: string;
}

export const DEFAULT_PROFILE: Profile = {
  name: '',
  method: 'email',
  contact: '',
  club: '',
  role: 'Organização / Presidência',
  verified: false
};

export const INITIAL_IDENTITY_DRAFT: IdentityDraft = {
  name: '',
  method: 'email',
  contact: '',
  club: '',
  role: 'Organização / Presidência'
};

export function isValidContact(method: ContactMethod, value: string): string {
  const trimmed = value.trim();
  if (method === 'email' && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(trimmed)) {
    return 'Digite um e-mail válido, como nome@exemplo.com.';
  }
  if (method === 'phone' && trimmed.replace(/\D/g, '').length < 10) {
    return 'Digite um telefone com DDD (ao menos 10 dígitos).';
  }
  return '';
}
