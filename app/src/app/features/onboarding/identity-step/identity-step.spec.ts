import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { IdentityStep } from './identity-step';
import { OnboardingStore } from '../onboarding.store';

describe('IdentityStep com Signal Forms em modo zoneless', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      imports: [IdentityStep],
      providers: [provideZonelessChangeDetection()]
    });
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    localStorage.clear();
  });

  async function typeInto(fixture: ComponentFixture<IdentityStep>, selector: string, value: string): Promise<void> {
    const el = (fixture.nativeElement as HTMLElement).querySelector(selector) as HTMLInputElement;
    el.value = value;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
  }

  it('preenche modelo por [formField], valida e avança para verificação ao enviar', async () => {
    const fixture = TestBed.createComponent(IdentityStep);
    await fixture.whenStable();
    await typeInto(fixture, '#person-name', 'Ana Beatriz');
    await typeInto(fixture, '#club-name', 'União FC');
    await typeInto(fixture, '#contact-value', 'ana@exemplo.com');

    ((fixture.nativeElement as HTMLElement).querySelector('button[type="submit"]') as HTMLButtonElement).click();
    await fixture.whenStable();

    expect(TestBed.inject(OnboardingStore).step()).toBe('verify');
  });

  it('bloqueia envio inválido pelo schema e apresenta mensagem acessível', async () => {
    const fixture = TestBed.createComponent(IdentityStep);
    await fixture.whenStable();
    await typeInto(fixture, '#person-name', 'Ana');
    await typeInto(fixture, '#club-name', 'Clube');
    await typeInto(fixture, '#contact-value', 'email-invalido');

    ((fixture.nativeElement as HTMLElement).querySelector('button[type="submit"]') as HTMLButtonElement).click();
    await fixture.whenStable();

    expect(TestBed.inject(OnboardingStore).step()).toBe('identity');
    expect((fixture.nativeElement as HTMLElement).querySelector('.form-error')?.textContent).toContain('e-mail válido');
  });
});
