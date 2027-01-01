import { ComponentFixture, TestBed } from '@angular/core/testing';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { SettleConfirmModal } from './settle-modal';

describe('SettleConfirmModal', () => {
  let fixture: ComponentFixture<SettleConfirmModal>;

  function createModal(overrides: Record<string, unknown> = {}): void {
    fixture = TestBed.createComponent(SettleConfirmModal);
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('memberName', 'Ana Souza');
    fixture.componentRef.setInput('amountCents', 8500);
    fixture.componentRef.setInput('monthLabel', '01/2027');
    for (const [key, value] of Object.entries(overrides)) {
      fixture.componentRef.setInput(key, value);
    }
    fixture.detectChanges();
  }

  function buttons(): HTMLButtonElement[] {
    return Array.from(fixture.nativeElement.querySelectorAll('button'));
  }

  function buttonByText(text: string): HTMLButtonElement | undefined {
    return buttons().find((btn) => btn.textContent?.trim() === text);
  }

  beforeEach(() => {
    TestBed.configureTestingModule({ imports: [SettleConfirmModal] });
  });

  it('não renderiza quando open=false e expõe dialog acessível quando open=true', async () => {
    createModal({ open: false });
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();

    fixture.componentRef.setInput('open', true);
    await fixture.whenStable();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog).not.toBeNull();
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    expect(dialog.getAttribute('aria-labelledby')).toBe('settle-confirm-title');
    expect(document.getElementById('settle-confirm-title')?.textContent).toBe('Confirmar baixa');
  });

  it('mostra nome, valor em BRL e referência do mês', async () => {
    createModal();
    await fixture.whenStable();
    const text = (fixture.nativeElement.textContent as string).replace(/\s+/g, ' ');
    expect(text).toContain('Ana Souza');
    expect(text).toContain('R$ 85,00');
    expect(fixture.nativeElement.querySelector('.settle-month')?.textContent).toContain('01/2027');
  });

  it('oculta mês quando monthLabel vazio e opção de tarefa quando canUseTask=false', async () => {
    createModal({ monthLabel: '', canUseTask: false });
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('.settle-month')).toBeNull();
    expect(buttonByText('Dar baixa com tarefa')).toBeUndefined();
  });

  it('emite confirmMoney e chooseTask sem auto-fechar', async () => {
    createModal();
    await fixture.whenStable();
    const confirmSpy = vi.fn();
    const taskSpy = vi.fn();
    const closedSpy = vi.fn();
    fixture.componentInstance.confirmMoney.subscribe(confirmSpy);
    fixture.componentInstance.chooseTask.subscribe(taskSpy);
    fixture.componentInstance.closed.subscribe(closedSpy);

    buttonByText('Confirmar baixa')?.click();
    await fixture.whenStable();
    const taskBtn = buttonByText('Dar baixa com tarefa');
    expect(taskBtn?.textContent?.trim()).toBe('Dar baixa com tarefa');
    taskBtn?.click();
    await fixture.whenStable();

    expect(confirmSpy).toHaveBeenCalledTimes(1);
    expect(taskSpy).toHaveBeenCalledTimes(1);
    expect(closedSpy).not.toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
  });

  it('emite closed por Cancelar, botão Fechar, backdrop e Esc quando !busy', async () => {
    createModal();
    await fixture.whenStable();
    const closedSpy = vi.fn();
    fixture.componentInstance.closed.subscribe(closedSpy);

    buttonByText('Cancelar')?.click();
    expect(closedSpy).toHaveBeenCalledTimes(1);

    buttonByText('Fechar')?.click();
    expect(closedSpy).toHaveBeenCalledTimes(2);

    const backdrop = fixture.nativeElement.querySelector('.settle-backdrop') as HTMLElement;
    backdrop.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    expect(closedSpy).toHaveBeenCalledTimes(3);

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(closedSpy).toHaveBeenCalledTimes(4);
  });

  it('não fecha nem emite closed ao clicar dentro do card', async () => {
    createModal();
    await fixture.whenStable();
    const closedSpy = vi.fn();
    fixture.componentInstance.closed.subscribe(closedSpy);

    const card = fixture.nativeElement.querySelector('.settle-card') as HTMLElement;
    card.click();
    expect(closedSpy).not.toHaveBeenCalled();
  });

  it('com busy=true desabilita botões e impede fechar por Cancelar, backdrop e Esc', async () => {
    createModal({ busy: true });
    await fixture.whenStable();
    const closedSpy = vi.fn();
    fixture.componentInstance.closed.subscribe(closedSpy);

    for (const btn of buttons()) {
      expect(btn.disabled).toBe(true);
    }
    buttonByText('Cancelar')?.click();
    const backdrop = fixture.nativeElement.querySelector('.settle-backdrop') as HTMLElement;
    backdrop.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(closedSpy).not.toHaveBeenCalled();
  });

  it('Esc com open=false não emite closed', async () => {
    createModal({ open: false });
    await fixture.whenStable();
    const closedSpy = vi.fn();
    fixture.componentInstance.closed.subscribe(closedSpy);

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(closedSpy).not.toHaveBeenCalled();
  });
});
