import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { OnboardingStore } from './onboarding.store';
import { isValidContact } from './onboarding.model';

describe('OnboardingStore (Signals, zoneless)', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({ providers: [provideZonelessChangeDetection()] });
  });

  afterEach(() => {
    TestBed.resetTestingModule();
    localStorage.clear();
  });

  it('usa profile.verified como fonte única de verdade e persiste confirmação', () => {
    const store = TestBed.inject(OnboardingStore);
    expect(store.verified()).toBe(false);

    const ok = store.beginVerification({ name: 'Ana', method: 'email', contact: 'ana@exemplo.com', club: 'Estrela FC', role: 'Tesouraria' });
    expect(ok).toBe(true);
    expect(store.step()).toBe('verify');
    expect(store.demoCode()).toMatch(/^\d{6}$/);

    expect(store.confirmCode('000000')).toBe(false);
    expect(store.codeError()).toContain('diferente');
    expect(store.confirmCode(store.demoCode())).toBe(true);
    expect(store.verified()).toBe(true);
    expect(store.completed()).toBe(false);
    store.finishOnboarding();
    expect(store.completed()).toBe(true);
    expect(JSON.parse(localStorage.getItem('futebas.profile.v1') ?? '{}').verified).toBe(true);
  });

  it('rejeita contatos malformados sem mudar de etapa', () => {
    expect(isValidContact('phone', '123')).toContain('DDD');
    const store = TestBed.inject(OnboardingStore);
    expect(store.beginVerification({ name: 'Ana', method: 'phone', contact: '123', club: 'Clube', role: 'Atleta' })).toBe(false);
    expect(store.step()).toBe('identity');
  });
});
