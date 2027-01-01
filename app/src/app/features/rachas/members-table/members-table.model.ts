export type MemberTableTargetType = 'member' | 'external';
export type MemberTablePaymentStatus = 'PENDING' | 'PAID' | 'VOID' | string;

export interface MemberTableRow {
  rowKey: string;
  targetType: MemberTableTargetType;
  targetId: string;
  userId?: string | null;
  externalId?: string | null;
  name: string;
  isExternal: boolean;
  roleLabel: string;
  roleValue?: 'presidente' | 'tesoureira' | 'membro';
  amountCents?: number | null;
  paymentStatus?: MemberTablePaymentStatus | null;
  taskLabel?: string | null;
  note?: string | null;
  hasBall: boolean;
}

export interface MemberTableAction {
  id:
    | 'settle'
    | 'reverse'
    | 'toggle-ball'
    | 'invite-external'
    | 'remove-external';
  label: string;
  ariaLabel: string;
}

export interface MemberTablePermissions {
  canManage: boolean;
  canEditBall: boolean;
  canManageExternals: boolean;
  locked: boolean;
}

export function memberTableActionsFor(
  row: MemberTableRow,
  opts: MemberTablePermissions,
): MemberTableAction[] {
  if (opts.locked) return [];

  const actions: MemberTableAction[] = [];
  if (opts.canEditBall) {
    actions.push({
      id: 'toggle-ball',
      label: row.hasBall ? 'Tirar bola' : 'Dar bola',
      ariaLabel: `${row.hasBall ? 'Remover bola de' : 'Dar bola a'} ${row.name}`,
    });
  }
  if (opts.canManage && row.paymentStatus === 'PENDING') {
    actions.push({
      id: 'settle',
      label: 'Dar baixa',
      ariaLabel: `Dar baixa na mensalidade de ${row.name}`,
    });
  }
  if (opts.canManage && row.paymentStatus === 'PAID') {
    actions.push({
      id: 'reverse',
      label: 'Estornar',
      ariaLabel: `Estornar mensalidade de ${row.name}`,
    });
  }
  if (row.isExternal && opts.canManageExternals) {
    actions.push(
      {
        id: 'invite-external',
        label: 'Convidar para o Futebas',
        ariaLabel: `Convidar ${row.name} para o Futebas`,
      },
      {
        id: 'remove-external',
        label: 'Remover externo',
        ariaLabel: `Remover externo ${row.name}`,
      },
    );
  }
  return actions;
}
