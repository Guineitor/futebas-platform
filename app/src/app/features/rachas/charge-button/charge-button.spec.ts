import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  buildChargeMessage,
  buildWhatsappUrl,
  ChargeButton,
  ChargeMessageParams,
  formatBrlNumberNoSymbol,
} from './charge-button';

const EXACT_MESSAGE =
  'Olá, Ana! Sua cota da quadra (09/01/2027) é de R$ 22,22. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!';
const EXACT_URL = 'https://wa.me/?text=' + encodeURIComponent(EXACT_MESSAGE);

const originalClipboardDescriptor = Object.getOwnPropertyDescriptor(navigator, 'clipboard');

function mockClipboard(value: unknown): void {
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value });
}

async function renderButton() {
  const fixture = TestBed.createComponent(ChargeButton);
  fixture.componentRef.setInput('memberName', 'Ana');
  fixture.componentRef.setInput('referenceDate', '09/01/2027');
  fixture.componentRef.setInput('amountCents', 2222);
  fixture.detectChanges();
  await fixture.whenStable();
  return fixture;
}

afterEach(() => {
  vi.restoreAllMocks();
  if (originalClipboardDescriptor) {
    Object.defineProperty(navigator, 'clipboard', originalClipboardDescriptor);
  } else {
    mockClipboard(undefined);
  }
});

describe('funções puras de cobrança', () => {
  it('formata centavos em PT-BR com vírgula e duas casas fixas', () => {
    expect(formatBrlNumberNoSymbol(0)).toBe('0,00');
    expect(formatBrlNumberNoSymbol(5)).toBe('0,05');
    expect(formatBrlNumberNoSymbol(2222)).toBe('22,22');
    expect(formatBrlNumberNoSymbol(20050)).toBe('200,50');
    expect(formatBrlNumberNoSymbol(200000)).toBe('2.000,00');
  });

  it('monta exatamente o template fixo, com nome trimado e apenas um R$', () => {
    const message = buildChargeMessage({ memberName: '  Ana  ', referenceDate: '09/01/2027', amountCents: 2222 });
    expect(message).toBe(EXACT_MESSAGE);
    expect(message.split('R$')).toHaveLength(2);
  });

  it('monta URL wa.me sem número no caminho e com round-trip exato', () => {
    const url = buildWhatsappUrl(EXACT_MESSAGE);
    expect(url).toBe(EXACT_URL);
    expect(url.startsWith('https://wa.me/?text=')).toBe(true);
    expect(url.split('?text=')[0]).toBe('https://wa.me/');
    expect(url).not.toContain(' ');
    expect(url).not.toContain('tel:');
    expect(decodeURIComponent(url.split('?text=')[1])).toBe(EXACT_MESSAGE);
  });

  it('ChargeMessageParams possui somente as 3 chaves de dados da cobrança', () => {
    const params: ChargeMessageParams = { memberName: 'Ana', referenceDate: '09/01/2027', amountCents: 2222 };
    // @ts-expect-error telefone não pertence ao modelo de cobrança
    const forbidden: ChargeMessageParams = { ...params, telefone: '71999990000' };
    expect(Object.keys(params).sort()).toEqual(['amountCents', 'memberName', 'referenceDate']);
    expect('telefone' in forbidden).toBe(true);
  });
});

describe('ChargeButton', () => {
  it('renderiza cobrar (HandCoins) antes de copiar (Copy), só com ícones, titles, aria-labels e alvo >=44px', async () => {
    const fixture = await renderButton();
    const host: HTMLElement = fixture.nativeElement;
    const buttons = Array.from(host.querySelectorAll<HTMLButtonElement>('.charge-buttons button'));

    expect(buttons).toHaveLength(2);
    const [chargeBtn, copyBtn] = buttons;
    expect(chargeBtn?.getAttribute('aria-label')).toBe('Cobrar pagamento de Ana');
    expect(chargeBtn?.getAttribute('title')).toBe('Cobrar pagamento da quadra');
    expect(chargeBtn?.getAttribute('type')).toBe('button');
    expect(chargeBtn?.querySelector('svg[lucideHandCoins]')).not.toBeNull();
    expect(chargeBtn?.querySelector('svg[lucideCopy]')).toBeNull();
    expect(chargeBtn?.textContent?.trim()).toBe('');

    expect(copyBtn?.getAttribute('aria-label')).toBe('Copiar mensagem de cobrança de Ana');
    expect(copyBtn?.getAttribute('title')).toBe('Copiar mensagem');
    expect(copyBtn?.getAttribute('type')).toBe('button');
    expect(copyBtn?.querySelector('svg[lucideCopy]')).not.toBeNull();
    expect(copyBtn?.querySelector('svg[lucideHandCoins]')).toBeNull();
    expect(copyBtn?.textContent?.trim()).toBe('');

    for (const btn of buttons) {
      expect(btn.classList.contains('icon-btn')).toBe(true);
      const style = getComputedStyle(btn);
      expect(style.minWidth).toBe('44px');
      expect(style.minHeight).toBe('44px');
    }

    const group = host.querySelector<HTMLElement>('.charge-buttons');
    expect(group).not.toBeNull();
    if (group) {
      const groupStyle = getComputedStyle(group);
      expect(['inline-flex', 'flex']).toContain(groupStyle.display);
      expect(groupStyle.flexDirection).toBe('row');
      expect(groupStyle.justifyContent).toBe('flex-end');
      expect(groupStyle.alignItems).toBe('center');
    }

    expect(host.querySelectorAll('input, textarea')).toHaveLength(0);
    expect(host.textContent).not.toMatch(/telefone|phone/i);
  });

  it('abre WhatsApp uma única vez em nova aba com noopener e URL exata sem telefone', async () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
    const fixture = await renderButton();

    const chargeBtn = (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('button[title="Cobrar pagamento da quadra"]');
    expect(chargeBtn).not.toBeNull();
    chargeBtn?.click();
    await fixture.whenStable();

    expect(openSpy).toHaveBeenCalledTimes(1);
    expect(openSpy).toHaveBeenCalledWith(EXACT_URL, '_blank', 'noopener');
    const url = String(openSpy.mock.calls[0]?.[0]);
    expect(url.split('?text=')[0]).toBe('https://wa.me/');
    expect(url).not.toContain('tel:');
  });

  it('copia a mensagem exata e exibe feedback em role=status', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    mockClipboard({ writeText });
    const fixture = await renderButton();

    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('button[title="Copiar mensagem"]')?.click();
    await fixture.whenStable();

    expect(writeText).toHaveBeenCalledTimes(1);
    expect(writeText).toHaveBeenCalledWith(EXACT_MESSAGE);
    const status = fixture.nativeElement.querySelector('[role="status"]');
    expect(status?.textContent?.trim()).toBe('Mensagem copiada');
    expect(fixture.nativeElement.querySelector('[data-testid="charge-message-fallback"]')).toBeNull();
  });

  it('exibe fallback com a mensagem completa quando writeText rejeita, sem rejeição não tratada', async () => {
    const unhandled = vi.fn();
    window.addEventListener('unhandledrejection', unhandled);
    try {
      const writeText = vi.fn().mockRejectedValue(new Error('denied'));
      mockClipboard({ writeText });
      const fixture = await renderButton();

      (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('button[title="Copiar mensagem"]')?.click();
      await fixture.whenStable();

      const fallback = fixture.nativeElement.querySelector('[data-testid="charge-message-fallback"]');
      expect(fallback?.textContent).toBe(EXACT_MESSAGE);
      expect(fixture.nativeElement.textContent).toContain('Não foi possível copiar automaticamente.');
      expect(fixture.nativeElement.querySelector('[role="status"]')).toBeNull();
      expect(unhandled).not.toHaveBeenCalled();
    } finally {
      window.removeEventListener('unhandledrejection', unhandled);
    }
  });

  it('exibe fallback sem erro quando navigator.clipboard está ausente', async () => {
    mockClipboard(undefined);
    const fixture = await renderButton();

    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('button[title="Copiar mensagem"]')?.click();
    await fixture.whenStable();

    const fallback = fixture.nativeElement.querySelector('[data-testid="charge-message-fallback"]');
    expect(fallback?.textContent).toBe(EXACT_MESSAGE);
  });
});
