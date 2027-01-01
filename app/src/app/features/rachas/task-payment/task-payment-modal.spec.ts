import { HttpTestingController } from '@angular/common/http/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthService } from '../../../core/auth/auth.service';
import {
  PAYMENT_TASK_OPTIONS,
  PaymentTaskItem,
  paymentTaskLabel
} from './task-payment.model';
import { TaskPaymentModal } from './task-payment-modal';

const CREATED_ITEM: PaymentTaskItem = {
  id: 'pt-100',
  targetType: 'member',
  targetId: 'member-1',
  targetName: 'Ana Souza',
  taskKey: 'lavar_coletes',
  taskLabel: 'Lavar coletes',
  note: '',
  confirmedBy: 'user-1',
  createdAt: '2026-12-29T12:00:00Z'
};

describe('TaskPaymentModal e contrato de opções', () => {
  let fixture: ComponentFixture<TaskPaymentModal>;
  let httpMock: HttpTestingController;
  let savedItems: PaymentTaskItem[];
  let closedCount: number;

  function createModal(overrides: Record<string, unknown> = {}): void {
    fixture = TestBed.createComponent(TaskPaymentModal);
    fixture.componentRef.setInput('open', true);
    fixture.componentRef.setInput('teamId', 'team-1');
    fixture.componentRef.setInput('memberName', 'Ana Souza');
    fixture.componentRef.setInput('targetType', 'member');
    fixture.componentRef.setInput('targetId', 'member-1');
    fixture.componentRef.setInput('month', '2026-12');
    for (const [key, value] of Object.entries(overrides)) {
      fixture.componentRef.setInput(key, value);
    }
    fixture.detectChanges();
    savedItems = [];
    closedCount = 0;
    fixture.componentInstance.saved.subscribe((item) => savedItems.push(item));
    fixture.componentInstance.closed.subscribe(() => (closedCount += 1));
  }

  function selectValue(): HTMLSelectElement {
    return fixture.nativeElement.querySelector('#task-payment-key') as HTMLSelectElement;
  }

  function noteValue(): HTMLTextAreaElement {
    return fixture.nativeElement.querySelector('#task-payment-note') as HTMLTextAreaElement;
  }

  function submitForm(): void {
    const formEl = fixture.nativeElement.querySelector('form') as HTMLFormElement;
    formEl.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  }

  async function pickTask(key: string): Promise<void> {
    const select = selectValue();
    select.value = key;
    select.dispatchEvent(new Event('change', { bubbles: true }));
    select.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
  }

  async function typeNote(note: string): Promise<void> {
    const textarea = noteValue();
    textarea.value = note;
    textarea.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
  }

  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [TaskPaymentModal],
      providers: [provideHttpClient(), provideHttpClientTesting()]
    });
    httpMock = TestBed.inject(HttpTestingController);
    vi.spyOn(TestBed.inject(AuthService), 'getAccessToken').mockReturnValue('token-abc');
  });

  afterEach(() => {
    httpMock.verify();
    vi.restoreAllMocks();
  });

  it('expõe as 5 opções na ordem exata, Outros por último e labels exatos', () => {
    expect(PAYMENT_TASK_OPTIONS).toHaveLength(5);
    expect(PAYMENT_TASK_OPTIONS.map((o) => o.key)).toEqual([
      'lavar_coletes',
      'costurar_coletes',
      'levar_bola',
      'sumula_caixa',
      'outros'
    ]);
    expect(PAYMENT_TASK_OPTIONS.map((o) => o.label)).toEqual([
      'Lavar coletes',
      'Costurar / remendar coletes',
      'Levar a bola',
      'Fazer a lista / súmula ou levar o caixa',
      'Outros'
    ]);
    expect(PAYMENT_TASK_OPTIONS[PAYMENT_TASK_OPTIONS.length - 1]?.label).toBe('Outros');
    expect(paymentTaskLabel('costurar_coletes')).toBe('Costurar / remendar coletes');
    expect(paymentTaskLabel('sumula_caixa')).toBe('Fazer a lista / súmula ou levar o caixa');
    expect(paymentTaskLabel('outros')).toBe('Outros');
  });

  it('renderiza nada quando open é false e expõe role=dialog/labels quando true', async () => {
    createModal({ open: false });
    await fixture.whenStable();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();

    fixture.componentRef.setInput('open', true);
    await fixture.whenStable();
    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog).not.toBeNull();
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    const labelledBy = dialog.getAttribute('aria-labelledby')!;
    expect(document.getElementById(labelledBy)?.textContent).toBe('Pagamento por tarefa');
    expect(fixture.nativeElement.textContent).toContain('Membro: Ana Souza');
    expect(selectValue().labels?.[0]?.textContent?.trim()).toBe('Tarefa');
    expect(noteValue().labels?.[0]?.textContent?.replace(/\s+/g, ' ').trim()).toContain('Observação');
    expect(noteValue().labels?.[0]?.htmlFor).toBe('task-payment-note');
  });

  it('inicia sem tarefa selecionada e bloqueia submit sem POST', async () => {
    createModal();
    await fixture.whenStable();
    expect(selectValue().value).toBe('');

    submitForm();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(httpMock.match(() => true)).toHaveLength(0);
    expect(fixture.nativeElement.querySelector('.field-error')?.textContent).toContain(
      'Selecione a tarefa.'
    );
  });

  it('Outros com note vazia ou 2 chars bloqueia sem POST e exibe erro', async () => {
    createModal();
    await pickTask('outros');
    expect(fixture.nativeElement.textContent).toContain('Observação (obrigatória)');

    submitForm();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.field-error')).not.toBeNull();
    expect(httpMock.match(() => true)).toHaveLength(0);

    await typeNote('ab');
    submitForm();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.field-error')).not.toBeNull();
    expect(httpMock.match(() => true)).toHaveLength(0);
  });

  it('Outros com "lavar chuteiras" libera e envia POST com note trimada e month correto', async () => {
    createModal();
    await pickTask('outros');
    await typeNote('  lavar chuteiras  ');

    submitForm();
    await fixture.whenStable();

    const req = httpMock.expectOne('/api/teams/team-1/payment-tasks');
    expect(req.request.method).toBe('POST');
    expect(req.request.headers.get('Authorization')).toBe('Bearer token-abc');
    expect(req.request.body).toEqual({
      targetType: 'member',
      targetId: 'member-1',
      taskKey: 'outros',
      note: 'lavar chuteiras',
      month: '2026-12'
    });
    req.flush({ ...CREATED_ITEM, taskKey: 'outros', note: 'lavar chuteiras' }, { status: 200, statusText: 'OK' });
    await fixture.whenStable();
    expect(savedItems).toHaveLength(1);
  });

  it('tarefa fixa lavar_coletes sem nota envia note vazia', async () => {
    createModal();
    await pickTask('lavar_coletes');
    expect(fixture.nativeElement.textContent).toContain('Observação (opcional)');

    submitForm();
    await fixture.whenStable();

    const req = httpMock.expectOne('/api/teams/team-1/payment-tasks');
    expect(req.request.body.note).toBe('');
    expect(req.request.body.taskKey).toBe('lavar_coletes');
    req.flush(CREATED_ITEM, { status: 200, statusText: 'OK' });
    await fixture.whenStable();
    expect(savedItems).toEqual([CREATED_ITEM]);
  });

  it('modo gameId envia gameId e não month', async () => {
    createModal({ month: null, gameId: 'game-55' });
    await pickTask('levar_bola');

    submitForm();
    await fixture.whenStable();

    const req = httpMock.expectOne('/api/teams/team-1/payment-tasks');
    expect(req.request.body.gameId).toBe('game-55');
    expect('month' in req.request.body).toBe(false);
    req.flush({ ...CREATED_ITEM, taskKey: 'levar_bola' }, { status: 200, statusText: 'OK' });
    await fixture.whenStable();
  });

  it('sem month e sem gameId mostra erro e não envia POST', async () => {
    createModal({ month: null, gameId: null });
    await pickTask('levar_bola');

    submitForm();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(httpMock.match(() => true)).toHaveLength(0);
    expect(fixture.nativeElement.querySelector('[role="alert"]')).not.toBeNull();
    expect(savedItems).toHaveLength(0);
  });

  it('bloqueia duplo submit e emite saved com item 200', async () => {
    createModal();
    await pickTask('lavar_coletes');

    const submitButton = fixture.nativeElement.querySelector(
      'button[type="submit"]'
    ) as HTMLButtonElement;
    submitButton.click();
    submitForm();
    submitButton.click();
    await fixture.whenStable();

    const requests = httpMock.match('/api/teams/team-1/payment-tasks');
    expect(requests).toHaveLength(1);
    expect(submitButton.disabled).toBe(true);
    requests[0].flush(CREATED_ITEM, { status: 200, statusText: 'OK' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(savedItems).toHaveLength(1);
    expect(savedItems).toEqual([CREATED_ITEM]);
    expect(submitButton.disabled).toBe(false);
  });

  it('erro 403/500 exibe role=alert com mensagem ou fallback e não emite saved', async () => {
    createModal();
    await pickTask('lavar_coletes');

    submitForm();
    await fixture.whenStable();
    const req403 = httpMock.expectOne('/api/teams/team-1/payment-tasks');
    req403.flush(
      { error: { code: 'FORBIDDEN_ROLE', message: 'Sem permissão para confirmar tarefa.' } },
      { status: 403, statusText: 'Forbidden' }
    );
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')?.textContent).toContain(
      'Sem permissão para confirmar tarefa.'
    );
    expect(savedItems).toHaveLength(0);

    await fixture.whenStable();
    submitForm();
    await fixture.whenStable();
    const req500 = httpMock.expectOne('/api/teams/team-1/payment-tasks');
    req500.flush('boom', { status: 500, statusText: 'Server Error' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')?.textContent).toContain(
      'Não foi possível registrar a tarefa. Tente novamente.'
    );
    expect(savedItems).toHaveLength(0);
  });

  it('botão Fechar emite closed sem HTTP e não salva', async () => {
    createModal();
    await fixture.whenStable();

    const closeBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Fechar modal"]'
    ) as HTMLButtonElement;
    expect(closeBtn.type).toBe('button');
    closeBtn.click();
    await fixture.whenStable();

    expect(closedCount).toBe(1);
    expect(savedItems).toHaveLength(0);
    expect(httpMock.match(() => true)).toHaveLength(0);
  });

  describe('monthlySettleMode', () => {
    it('default false mantém POST legado e não exibe nota de baixa mensal', async () => {
      createModal();
      await fixture.whenStable();
      expect(fixture.componentInstance.monthlySettleMode()).toBe(false);
      expect(fixture.nativeElement.querySelector('.task-settle-note')).toBeNull();

      await pickTask('lavar_coletes');
      submitForm();
      await fixture.whenStable();

      const req = httpMock.expectOne('/api/teams/team-1/payment-tasks');
      expect(req.request.body).toEqual({
        targetType: 'member',
        targetId: 'member-1',
        taskKey: 'lavar_coletes',
        note: '',
        month: '2026-12'
      });
      req.flush(CREATED_ITEM);
      await fixture.whenStable();
      expect(savedItems).toEqual([CREATED_ITEM]);
    });

    it('true exibe nota e faz um único POST em task-settle sem gameId, emitindo saved sem fechar', async () => {
      createModal({ monthlySettleMode: true, gameId: 'game-55', month: '2027-01' });
      await fixture.whenStable();
      expect(fixture.nativeElement.querySelector('.task-settle-note')?.textContent).toContain(
        'Esta tarefa dará baixa na mensalidade do mês, sem entrada de valor no Caixa.'
      );
      await pickTask('outros');
      await typeNote('  varrer quadra  ');

      submitForm();
      await fixture.whenStable();

      const allRequests = httpMock.match(() => true);
      expect(allRequests).toHaveLength(1);
      const req = allRequests[0];
      expect(req.request.url).toBe('/api/teams/team-1/monthly-fees/task-settle');
      expect(req.request.method).toBe('POST');
      expect(req.request.headers.get('Authorization')).toBe('Bearer token-abc');
      expect(req.request.body).toEqual({
        month: '2027-01',
        targetType: 'member',
        targetId: 'member-1',
        taskKey: 'outros',
        note: 'varrer quadra'
      });
      req.flush(CREATED_ITEM, { status: 200, statusText: 'OK' });
      await fixture.whenStable();
      fixture.detectChanges();

      expect(savedItems).toEqual([CREATED_ITEM]);
      expect(closedCount).toBe(0);
      expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    });

    it('true sem month não dispara HTTP e mostra erro específico mesmo com gameId', async () => {
      createModal({ monthlySettleMode: true, month: null, gameId: 'game-55' });
      await pickTask('levar_bola');

      submitForm();
      await fixture.whenStable();
      fixture.detectChanges();

      expect(httpMock.match(() => true)).toHaveLength(0);
      expect(fixture.nativeElement.querySelector('[role="alert"]')?.textContent).toContain(
        'Informe o mês para registrar a tarefa.'
      );
      expect(savedItems).toHaveLength(0);
    });
  });

  describe('foco, Esc, focus trap e restauração', () => {
    let trigger: HTMLButtonElement;

    beforeEach(() => {
      trigger = document.createElement('button');
      trigger.type = 'button';
      trigger.textContent = 'Abrir pagamento';
      document.body.appendChild(trigger);
    });

    afterEach(() => {
      trigger.remove();
    });

    it('move foco para dentro do diálogo ao abrir e Esc imediato emite closed uma única vez', async () => {
      trigger.focus();
      createModal();
      await fixture.whenStable();

      const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
      expect(dialog.contains(document.activeElement)).toBe(true);

      const closedSpy = vi.fn();
      fixture.componentInstance.closed.subscribe(closedSpy);
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await fixture.whenStable();

      expect(closedSpy).toHaveBeenCalledTimes(1);
      expect(closedCount).toBe(1);
    });

    it('Esc com open=false não emite closed e open alternando captura foco do acionador e restaura', async () => {
      createModal({ open: false });
      await fixture.whenStable();

      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      expect(closedCount).toBe(0);

      trigger.focus();
      fixture.componentRef.setInput('open', true);
      fixture.detectChanges();
      await fixture.whenStable();
      const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
      expect(dialog.contains(document.activeElement)).toBe(true);

      fixture.componentRef.setInput('open', false);
      fixture.detectChanges();
      await fixture.whenStable();
      expect(document.activeElement).toBe(trigger);
    });

    it('Tab no último focável vai para o primeiro e Shift+Tab no primeiro vai para o último', async () => {
      createModal();
      await fixture.whenStable();
      const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
      const focusables = Array.from(
        dialog.querySelectorAll<HTMLElement>('button:not([disabled]), select:not([disabled]), textarea:not([disabled])')
      );
      const first = focusables[0];
      const last = focusables[focusables.length - 1];

      last.focus();
      dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }));
      expect(document.activeElement).toBe(first);

      first.focus();
      dialog.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true, cancelable: true })
      );
      expect(document.activeElement).toBe(last);
    });

    it('devolve foco ao botão acionador ao fechar pelo botão Fechar', async () => {
      trigger.focus();
      createModal();
      await fixture.whenStable();
      expect(document.activeElement).not.toBe(trigger);

      const closeBtn = fixture.nativeElement.querySelector(
        'button[aria-label="Fechar modal"]'
      ) as HTMLButtonElement;
      closeBtn.click();
      expect(document.activeElement).toBe(trigger);
    });
  });
});
