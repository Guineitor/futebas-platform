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

function findButton(fixture: { nativeElement: HTMLElement }, selector: string): HTMLButtonElement {
  const button = fixture.nativeElement.querySelector<HTMLButtonElement>(selector);
  if (!button) throw new Error(`Botão não encontrado: ${selector}`);
  return button;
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
  it('renderiza os dois botões com textos esperados e sem telefone no DOM', async () => {
    const fixture = await renderButton();
    const host: HTMLElement = fixture.nativeElement;
    expect(host.querySelector('.charge-btn')?.textContent?.trim()).toBe('Cobrar pagamento da quadra');
    expect(host.querySelector('.copy-charge-btn')?.textContent?.trim()).toBe('Copiar mensagem');
    expect(host.querySelectorAll('input, textarea')).toHaveLength(0);
    expect(host.textContent).not.toMatch(/telefone|phone/i);
  });

  it('abre WhatsApp uma única vez em nova aba com noopener e sem telefone na URL', async () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
    const fixture = await renderButton();

    findButton(fixture, '.charge-btn').click();
    await fixture.whenStable();

    expect(openSpy).toHaveBeenCalledTimes(1);
    const firstCall = openSpy.mock.calls[0];
    if (!firstCall) throw new Error('window.open não foi chamado');
    const [rawUrl, target, features] = firstCall;
    const url = String(rawUrl);
    expect(target).toBe('_blank');
    expect(features).toBe('noopener');
    expect(url.split('?text=')[0]).toBe('https://wa.me/');
    expect(url).not.toContain('tel:');
    expect(url).not.toContain('71999990000');
    expect(decodeURIComponent(url.split('?text=')[1])).toBe(EXACT_MESSAGE);
  });

  it('copia a mensagem exata e exibe feedback em role=status', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    mockClipboard({ writeText });
    const fixture = await renderButton();

    findButton(fixture, '.copy-charge-btn').click();
    await fixture.whenStable();

    expect(writeText).toHaveBeenCalledTimes(1);
    expect(writeText).toHaveBeenCalledWith(EXACT_MESSAGE);
    const status = fixture.nativeElement.querySelector('[role="status"]');
    expect(status?.textContent?.trim()).toBe('Mensagem copiada');
    expect(fixture.nativeElement.querySelector('[data-testid="charge-message-fallback"]')).toBeNull();
  });

  it('exibe fallback com a mensagem completa quando writeText rejeita, sem lançar erro', async () => {
    const writeText = vi.fn().mockRejectedValue(new Error('denied'));
    mockClipboard({ writeText });
    const fixture = await renderButton();

    findButton(fixture, '.copy-charge-btn').click();
    await fixture.whenStable();

    const fallback = fixture.nativeElement.querySelector('[data-testid="charge-message-fallback"]');
    expect(fallback?.textContent).toBe(EXACT_MESSAGE);
    expect(fixture.nativeElement.textContent).toContain('Não foi possível copiar automaticamente.');
    expect(fixture.nativeElement.querySelector('[role="status"]')).toBeNull();
  });

  it('exibe fallback sem erro quando navigator.clipboard está ausente', async () => {
    mockClipboard(undefined);
    const fixture = await renderButton();

    findButton(fixture, '.copy-charge-btn').click();
    await fixture.whenStable();

    const fallback = fixture.nativeElement.querySelector('[data-testid="charge-message-fallback"]');
    expect(fallback?.textContent).toBe(EXACT_MESSAGE);
  });
});
