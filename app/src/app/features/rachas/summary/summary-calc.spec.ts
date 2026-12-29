import { describe, expect, it } from 'vitest';
import {
  computeDailyPerMember,
  computeRemainingDailyCents,
  formatBrlCents,
  formatDateBr,
  roleLabel
} from './summary-calc';
import { GameChargeItem } from './summary.model';

const brl = (cents: number) =>
  new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(cents / 100);

function charge(amountCents: number, status: GameChargeItem['status'], id = String(amountCents)): GameChargeItem {
  return { id, userId: `u-${id}`, amountCents, status };
}

describe('summary-calc', () => {
  it('formata centavos em BRL com precisão', () => {
    expect(formatBrlCents(10000)).toBe(brl(10000));
    expect(formatBrlCents(2222)).toBe(brl(2222));
    expect(formatBrlCents(0)).toBe(brl(0));
    expect(formatBrlCents(2222).replace(/\u00a0/g, ' ')).toBe('R$ 22,22');
  });

  it('formata data ISO com fuso e data civil YYYY-MM-DD sem virada de fuso', () => {
    expect(formatDateBr('2027-01-10')).toBe('10/01/2027');
    expect(formatDateBr('2027-12-31')).toBe('31/12/2027');
    const iso = '2027-01-10T23:30:00-03:00';
    expect(formatDateBr(iso)).toBe(
      new Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
    );
  });

  it('traduz somente os três papéis do domínio', () => {
    expect(roleLabel('presidente')).toBe('Presidente');
    expect(roleLabel('tesoureira')).toBe('Tesoureira');
    expect(roleLabel('membro')).toBe('Membro');
  });

  it('calcula quanto falta somando apenas PAID e limitando em zero', () => {
    const charges = [charge(6000, 'PAID'), charge(4000, 'PAID'), charge(5000, 'PENDING')];
    expect(computeRemainingDailyCents(20000, charges)).toBe(10000);
    expect(computeRemainingDailyCents(20000, [...charges, charge(9000, 'VOID')])).toBe(10000);
    expect(computeRemainingDailyCents(5000, [charge(8000, 'PAID')])).toBe(0);
  });

  it('usa menor cota válida quando há rateio e detecta ajuste de centavos', () => {
    const charges = [
      charge(2223, 'PENDING', 'c1'),
      charge(2223, 'PAID', 'c2'),
      ...Array.from({ length: 7 }, (_, i) => charge(2222, 'PENDING', `p${i}`))
    ];
    expect(computeDailyPerMember(20000, charges, 9, 12)).toEqual({
      perMemberCents: 2222,
      isEstimate: false,
      hasCentAdjustment: true
    });
  });

  it('ignora charges VOID ao calcular cota e estima por confirmados com resto', () => {
    const onlyVoid = computeDailyPerMember(20000, [charge(3000, 'VOID')], 8, 10);
    expect(onlyVoid).toEqual({ perMemberCents: 2500, isEstimate: true, hasCentAdjustment: false });
    expect(computeDailyPerMember(20000, [], 8, 10).perMemberCents).toBe(2500);
    const remainder = computeDailyPerMember(20000, [], 9, 12);
    expect(remainder.perMemberCents).toBe(2222);
    expect(remainder.isEstimate).toBe(true);
    expect(remainder.hasCentAdjustment).toBe(true);
  });

  it('trata ausência de confirmados, aluguel zero e ausência de base sem dividir por zero', () => {
    expect(computeDailyPerMember(20000, [], 0, 10).perMemberCents).toBe(2000);
    expect(computeDailyPerMember(0, [], 0, 10).perMemberCents).toBe(0);
    expect(computeDailyPerMember(20000, [], 0, 0)).toEqual({
      perMemberCents: null,
      isEstimate: true,
      hasCentAdjustment: false
    });
  });
});
