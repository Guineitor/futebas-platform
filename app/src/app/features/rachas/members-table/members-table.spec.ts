import { TestBed } from '@angular/core/testing';
import { MembersTable } from './members-table';
import { MemberTableRow, memberTableActionsFor } from './members-table.model';

function makeRow(index: number, overrides: Partial<MemberTableRow> = {}): MemberTableRow {
  return {
    rowKey: `user:${index}`,
    targetType: 'member',
    targetId: String(index),
    userId: String(index),
    name: `Pessoa ${index}`,
    isExternal: false,
    roleLabel: 'Membro',
    roleValue: 'membro',
    amountCents: 2500,
    paymentStatus: 'PENDING',
    hasBall: false,
    ...overrides,
  };
}

describe('MembersTable', () => {
  async function setup(rows: readonly MemberTableRow[], inputs: Record<string, unknown> = {}) {
    const fixture = TestBed.createComponent(MembersTable);
    fixture.componentRef.setInput('rows', rows);
    for (const [key, value] of Object.entries(inputs)) {
      fixture.componentRef.setInput(key, value);
    }
    fixture.detectChanges();
    await fixture.whenStable();
    return fixture;
  }

  function bodyRows(el: HTMLElement): NodeListOf<HTMLTableRowElement> {
    return el.querySelectorAll('tbody tr.member-row');
  }

  it('renderiza 10 linhas iniciais com batchSize default 10 e carrega de 10 em 10 até o fim', async () => {
    const rows = Array.from({ length: 25 }, (_, i) => makeRow(i + 1));
    const fixture = await setup(rows);
    const el: HTMLElement = fixture.nativeElement;

    expect(fixture.componentInstance.batchSize()).toBe(10);
    expect(bodyRows(el)).toHaveLength(10);
    expect(el.textContent).toContain('10 de 25 pessoas');

    const loadBtn = () => el.querySelector<HTMLButtonElement>('[data-testid="load-more-members"]');
    expect(loadBtn()?.textContent?.trim()).toBe('Carregar mais');

    loadBtn()?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(bodyRows(el)).toHaveLength(20);

    loadBtn()?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(bodyRows(el)).toHaveLength(25);
    expect(loadBtn()).toBeNull();
    expect(el.textContent).toContain('25 de 25 pessoas');
  });

  it('reseta o lote quando a referência de rows muda', async () => {
    const fixture = await setup(Array.from({ length: 25 }, (_, i) => makeRow(i + 1)));
    const el: HTMLElement = fixture.nativeElement;
    el.querySelector<HTMLButtonElement>('[data-testid="load-more-members"]')?.click();
    fixture.detectChanges();
    expect(bodyRows(el)).toHaveLength(20);

    fixture.componentRef.setInput('rows', Array.from({ length: 15 }, (_, i) => makeRow(i + 100)));
    fixture.detectChanges();
    await fixture.whenStable();
    expect(bodyRows(el)).toHaveLength(10);
  });

  it('usa tabela semântica com th/td e estrutura clean', async () => {
    const fixture = await setup([makeRow(1)]);
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('table.members-table')).not.toBeNull();
    expect(el.querySelectorAll('thead th')).toHaveLength(4);
    expect(el.querySelectorAll('tbody td')).toHaveLength(4);
    expect(el.textContent).not.toContain('Pagar com tarefa');
  });

  it('mostra bola inline e botão de toggle quando canEditBall, múltiplas bolas', async () => {
    const rows = [
      makeRow(1, { hasBall: true }),
      makeRow(2, { hasBall: true }),
      makeRow(3, { hasBall: false }),
    ];
    const readOnly = await setup(rows, { canEditBall: false });
    const readEl: HTMLElement = readOnly.nativeElement;
    expect(readEl.querySelectorAll('.ball-indicator')).toHaveLength(2);
    expect(readEl.querySelectorAll('.ball-btn')).toHaveLength(0);

    const fixture = await setup(rows, { canEditBall: true });
    const el: HTMLElement = fixture.nativeElement;
    const ballBtns = el.querySelectorAll<HTMLButtonElement>('.ball-btn');
    expect(ballBtns).toHaveLength(3);
    expect(ballBtns[0].getAttribute('aria-pressed')).toBe('true');
    expect(ballBtns[2].getAttribute('aria-pressed')).toBe('false');

    let toggled: MemberTableRow | undefined;
    fixture.componentInstance.toggleBallRequested.subscribe((row) => (toggled = row));
    ballBtns[1].click();
    expect(toggled).toBe(rows[1]);
  });

  it('ações Dar baixa e Estornar com title, aria-label e ícone Lucide, sem Pagar com tarefa', async () => {
    const pendingRow = makeRow(1, { name: 'Ana', paymentStatus: 'PENDING' });
    const paidRow = makeRow(2, { name: 'Bia', paymentStatus: 'PAID', taskLabel: 'Lavar coletes' });
    const fixture = await setup([pendingRow, paidRow], { canManage: true });
    const el: HTMLElement = fixture.nativeElement;

    expect(el.textContent).not.toContain('Pagar com tarefa');
    expect(el.querySelector('[title="Pagar com tarefa"]')).toBeNull();

    const settleBtn = el.querySelector<HTMLButtonElement>('button[title="Dar baixa"]');
    expect(settleBtn?.getAttribute('aria-label')).toBe('Dar baixa na mensalidade de Ana');
    expect(settleBtn?.querySelector('svg')).not.toBeNull();

    let settled: MemberTableRow | undefined;
    fixture.componentInstance.settleRequested.subscribe((row) => (settled = row));
    settleBtn?.click();
    expect(settled).toBe(pendingRow);

    const reverseBtn = el.querySelector<HTMLButtonElement>('button[title="Estornar"]');
    expect(reverseBtn?.getAttribute('aria-label')).toBe('Estornar mensalidade de Bia');
    expect(reverseBtn?.querySelector('svg')).not.toBeNull();
    expect(el.textContent).not.toContain('Desfazer');

    let reversed: MemberTableRow | undefined;
    fixture.componentInstance.reverseRequested.subscribe((row) => (reversed = row));
    reverseBtn?.click();
    expect(reversed).toBe(paidRow);
  });

  it('exibe Externo e emite convidar/remover externo', async () => {
    const ext = makeRow(9, {
      targetType: 'external',
      isExternal: true,
      roleLabel: 'Externo',
      paymentStatus: undefined,
    });
    const fixture = await setup([ext], { canManageExternals: true });
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('.external-tag')?.textContent).toBe('Externo');
    expect(el.textContent).toContain('Externo');

    let invited: MemberTableRow | undefined;
    let removed: MemberTableRow | undefined;
    fixture.componentInstance.inviteExternalRequested.subscribe((row) => (invited = row));
    fixture.componentInstance.removeExternalRequested.subscribe((row) => (removed = row));

    el.querySelector<HTMLButtonElement>('button[data-action="invite-external"]')?.click();
    el.querySelector<HTMLButtonElement>('button[data-action="remove-external"]')?.click();
    expect(invited).toBe(ext);
    expect(removed).toBe(ext);
  });

  it('kebab abre bottom sheet com ações em texto, item fecha e emite, Esc fecha', async () => {
    const row = makeRow(1, { name: 'Carla', paymentStatus: 'PENDING' });
    const fixture = await setup([row], { canManage: true, canEditBall: true });
    const el: HTMLElement = fixture.nativeElement;

    const kebab = el.querySelector<HTMLButtonElement>('.kebab-btn');
    expect(kebab).not.toBeNull();
    kebab?.click();
    fixture.detectChanges();
    await fixture.whenStable();

    let dialog = el.querySelector<HTMLElement>('[role="dialog"].bottom-sheet');
    expect(dialog).not.toBeNull();
    expect(dialog?.textContent).toContain('Dar baixa');
    expect(dialog?.textContent).toContain('Dar bola');
    expect(dialog?.textContent).not.toContain('Pagar com tarefa');
    expect(el.querySelectorAll('app-charge-button')).toHaveLength(1);

    let settled: MemberTableRow | undefined;
    fixture.componentInstance.settleRequested.subscribe((r) => (settled = r));
    dialog?.querySelector<HTMLButtonElement>('button[data-action="settle"]')?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(settled).toBe(row);
    expect(el.querySelector('[role="dialog"]')).toBeNull();

    kebab?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(el.querySelector('[role="dialog"]')).not.toBeNull();

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    await fixture.whenStable();
    expect(el.querySelector('[role="dialog"]')).toBeNull();

    kebab?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    el.querySelector<HTMLButtonElement>('.sheet-backdrop')?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(el.querySelector('[role="dialog"]')).toBeNull();
    dialog = null;
  });

  it('select de papel emite apenas para mudança válida e restaura valor', async () => {
    const row = makeRow(1, { roleValue: 'membro' });
    const fixture = await setup([row], { canManageRoles: true });
    const el: HTMLElement = fixture.nativeElement;
    const select = el.querySelector<HTMLSelectElement>('.role-select');
    expect(select?.getAttribute('aria-label')).toBe('Papel de Pessoa 1');

    let emitted: { row: MemberTableRow; role: string } | undefined;
    fixture.componentInstance.roleChangeRequested.subscribe((e) => (emitted = e));
    if (select) {
      select.value = 'tesoureira';
      select.dispatchEvent(new Event('change', { bubbles: true }));
      expect(emitted).toEqual({ row, role: 'tesoureira' });
      expect(select.value).toBe('membro');

      select.value = 'membro';
      select.dispatchEvent(new Event('change', { bubbles: true }));
      expect(select.value).toBe('membro');
    }
  });

  it('estado vazio mostra mensagem e não renderiza tabela', async () => {
    const fixture = await setup([]);
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('.empty-state')?.textContent?.trim()).toBe(
      'Nenhum membro encontrado neste racha.',
    );
    expect(el.querySelector('table')).toBeNull();
  });

  it('função pura memberTableActionsFor respeita locked e permissões', () => {
    const paid = makeRow(1, { paymentStatus: 'PAID', hasBall: false });
    expect(
      memberTableActionsFor(paid, {
        canManage: true,
        canEditBall: true,
        canManageExternals: false,
        locked: true,
      }),
    ).toEqual([]);

    const ids = memberTableActionsFor(paid, {
      canManage: false,
      canEditBall: true,
      canManageExternals: false,
      locked: false,
    }).map((a) => a.id);
    expect(ids).toEqual(['toggle-ball']);
  });
});
