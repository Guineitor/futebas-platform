import { describe, expect, it } from 'vitest';
import { PaymentTaskItem } from '../task-payment/task-payment.model';
import { RachaMemberSummary } from './summary.model';
import { paymentTaskForRow, rowHasMoneyPaid } from './task-overlay';

function task(overrides: Partial<PaymentTaskItem> = {}): PaymentTaskItem {
  return {
    id: 'pt-1',
    targetType: 'member',
    targetId: 'shared-id',
    targetName: 'Pessoa',
    taskKey: 'lavar_coletes',
    taskLabel: 'Lavar coletes',
    note: '',
    confirmedBy: 'u1',
    createdAt: '2027-01-05T12:00:00Z',
    ...overrides
  };
}

function row(overrides: Partial<RachaMemberSummary> = {}): RachaMemberSummary {
  return {
    userId: 'shared-id',
    name: 'Pessoa',
    role: 'membro',
    paymentStatus: 'PENDING',
    ...overrides
  };
}

describe('task-overlay', () => {
  it('casa membro apenas com tarefa targetType member', () => {
    const memberTask = task({ targetType: 'member' });
    const externalTask = task({ targetType: 'external', id: 'pt-ext' });
    expect(paymentTaskForRow(row({ targetType: 'member' }), [externalTask, memberTask])).toBe(memberTask);
    expect(paymentTaskForRow(row({ isExternal: false }), [externalTask])).toBeNull();
  });

  it('casa externo usando externalId e targetType external sem colidir com userId', () => {
    const memberTask = task({ targetType: 'member', targetId: 'ext-9', id: 'pt-member' });
    const externalTask = task({ targetType: 'external', targetId: 'ext-9', id: 'pt-external' });
    const externalRow = row({
      isExternal: true,
      targetType: 'external',
      externalId: 'ext-9',
      userId: 'ext-9'
    });
    expect(paymentTaskForRow(externalRow, [memberTask, externalTask])).toBe(externalTask);
    expect(paymentTaskForRow(externalRow, [memberTask])).toBeNull();
  });

  it('usa targetType external mesmo sem isExternal e cai em userId se externalId vazio', () => {
    const externalTask = task({ targetType: 'external', targetId: 'fallback-id' });
    expect(
      paymentTaskForRow(row({ targetType: 'external', userId: 'fallback-id' }), [externalTask])
    ).toBe(externalTask);
    expect(paymentTaskForRow(row({ userId: '' }), [externalTask])).toBeNull();
  });

  it('rowHasMoneyPaid é true somente para PAID', () => {
    expect(rowHasMoneyPaid({ paymentStatus: 'PAID' })).toBe(true);
    expect(rowHasMoneyPaid({ paymentStatus: 'PENDING' })).toBe(false);
    expect(rowHasMoneyPaid({ paymentStatus: 'VOID' })).toBe(false);
    expect(rowHasMoneyPaid({ paymentStatus: null })).toBe(false);
    expect(rowHasMoneyPaid({})).toBe(false);
  });
});
