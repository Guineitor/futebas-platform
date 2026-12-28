import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Onboarding } from './onboarding';
import { OnboardingStore } from './onboarding.store';

describe('Onboarding (casca)', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      imports: [Onboarding],
      providers: [provideZonelessChangeDetection()]
    });
  });

  afterEach(() => {
    TestBed.resetTestingModule();
    localStorage.clear();
  });

  it('não renderiza selo BASE PWA nem textos de protótipo/demonstração ao longo dos 3 passos', async () => {
    const fixture = TestBed.createComponent(Onboarding);
    await fixture.whenStable();
    const el = fixture.nativeElement as HTMLElement;
    const store = TestBed.inject(OnboardingStore);

    const expectClean = (): void => {
      expect(el.querySelector('.edition-pill')).toBeNull();
      expect(el.textContent).not.toContain('BASE PWA');
      expect(el.textContent ?? '').not.toMatch(/protótipo|demonstração|para testar/i);
    };

    expectClean();

    store.beginVerification({ name: 'Ana', method: 'email', contact: 'ana@exemplo.com', club: 'Estrela FC', role: 'Tesouraria' });
    await fixture.whenStable();
    expect(el.querySelector('app-verify-step')).not.toBeNull();
    expectClean();

    store.confirmCode(store.demoCode());
    await fixture.whenStable();
    expectClean();

    expect(el.textContent).toContain('Carregar contatos de exemplo');
    const seedBtn = Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes('Carregar contatos de exemplo'))!;
    seedBtn.click();
    await fixture.whenStable();
    expectClean();

    expect(el.querySelectorAll('.compact-contact').length).toBeGreaterThan(0);
    const consent = el.querySelector('.consent-check input[type="checkbox"]') as HTMLInputElement;
    if (!consent.checked) {
      consent.click();
      await fixture.whenStable();
    }
    const finishBtn = Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes('Ir para a Home'))!;
    expect(finishBtn.disabled).toBe(false);
    finishBtn.click();
    await fixture.whenStable();

    expect(store.completed()).toBe(true);
  });
});
