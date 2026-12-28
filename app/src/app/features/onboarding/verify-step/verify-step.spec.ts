import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { VerifyStep } from './verify-step';
import { OnboardingStore } from '../onboarding.store';

describe('VerifyStep', () => {
  let originalClipboard: PropertyDescriptor | undefined;

  beforeEach(() => {
    localStorage.clear();
    originalClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard');
    TestBed.configureTestingModule({
      imports: [VerifyStep],
      providers: [provideZonelessChangeDetection()]
    });
  });

  afterEach(() => {
    if (originalClipboard) {
      Object.defineProperty(navigator, 'clipboard', originalClipboard);
    } else {
      delete (navigator as { clipboard?: unknown }).clipboard;
    }
    TestBed.resetTestingModule();
    localStorage.clear();
  });

  async function setupVerify(): Promise<{ fixture: ComponentFixture<VerifyStep>; store: OnboardingStore; el: HTMLElement }> {
    const store = TestBed.inject(OnboardingStore);
    store.beginVerification({ name: 'Ana', method: 'email', contact: 'ana@exemplo.com', club: 'Estrela FC', role: 'Tesouraria' });
    const fixture = TestBed.createComponent(VerifyStep);
    await fixture.whenStable();
    return { fixture, store, el: fixture.nativeElement as HTMLElement };
  }

  function findButton(el: HTMLElement, label: string): HTMLButtonElement {
    const btn = Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes(label));
    if (!btn) throw new Error(`Botão não encontrado: ${label}`);
    return btn;
  }

  function mockClipboard(impl: (text: string) => Promise<void>): ReturnType<typeof vi.fn> {
    const writeText = vi.fn(impl);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    return writeText;
  }

  it('preenche o código automaticamente, confirma e avança para convites', async () => {
    const { fixture, store, el } = await setupVerify();

    findButton(el, 'Preencher código automaticamente').click();
    await fixture.whenStable();

    const input = el.querySelector('#otp-code') as HTMLInputElement;
    expect(input.value).toBe(store.demoCode());
    expect(input.value).toHaveLength(6);

    findButton(el, 'Confirmar contato').click();
    await fixture.whenStable();

    expect(store.verified()).toBe(true);
    expect(store.step()).toBe('invite');
  });

  it('mostra feedback inline acessível quando a cópia tem sucesso', async () => {
    const writeText = mockClipboard(async () => undefined);
    const { fixture, store, el } = await setupVerify();

    expect(el.querySelector('[role="status"]')).toBeNull();
    findButton(el, 'Copiar').click();
    await fixture.whenStable();
    await vi.waitFor(() => expect(el.querySelector('[role="status"]')?.textContent?.trim()).toBe('Código copiado.'));

    expect(writeText).toHaveBeenCalledWith(store.demoCode());
    expect(el.textContent?.toLowerCase()).not.toContain('demonstração');
  });

  it('mostra feedback inline acessível quando a cópia falha', async () => {
    mockClipboard(async () => { throw new Error('clipboard indisponível'); });
    const { fixture, el } = await setupVerify();

    findButton(el, 'Copiar').click();
    await fixture.whenStable();
    await vi.waitFor(() => {
      expect(el.querySelector('[role="status"]')?.textContent?.trim()).toBe('Selecione o código exibido e copie manualmente.');
    });

    const status = el.querySelector('.copy-feedback') as HTMLElement;
    expect(status).not.toBeNull();
    expect(status.getAttribute('role')).toBe('status');
    expect(status.textContent?.toLowerCase()).not.toContain('demonstração');
  });
});
