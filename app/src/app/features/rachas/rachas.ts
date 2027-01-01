import { HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, linkedSignal, resource, signal } from '@angular/core';
import { FormField, form, minLength, required, submit } from '@angular/forms/signals';
import { LucideUserPlus } from '@lucide/angular';
import { Observable, catchError, firstValueFrom, of } from 'rxjs';
import { TeamApiService } from '../../core/team/team-api.service';
import { TeamContext } from '../../core/team/team-context';
import { Role, Team } from '../../core/team/team.model';
import { ChargeButton } from './charge-button/charge-button';
import { CreateRachaForm } from './create-racha-form/create-racha-form';
import { ExternalMemberModal } from './external-modal/external-member-modal';
import { MembersTable } from './members-table/members-table';
import { MemberTableRow } from './members-table/members-table.model';
import { RachaDetail } from './racha-detail/racha-detail';
import { SettleConfirmModal } from './settle-modal/settle-modal';
import { buildExternalInviteMessage, buildInviteWhatsappUrl } from './racha-detail/invite-message';
import { RachaSummaryApiService } from './summary/racha-summary-api.service';
import { mapExternalDailyRow, mapMonthlyFeeRow } from './summary/racha-rows';
import { paymentTaskForRow, rowHasMoneyPaid } from './summary/task-overlay';
import { PaymentTasksApiService } from './task-payment/payment-tasks-api.service';
import { TaskPaymentModal } from './task-payment/task-payment-modal';
import { PaymentTaskItem } from './task-payment/task-payment.model';
import { VenueSummaryCard } from './venue-summary/venue-summary';
import {
  computeDailyPerMember,
  computeRemainingDailyCents,
  formatBrlCents,
  formatDateBr,
  monthlyChargeReferenceDate,
  pendingAmountForUser,
  roleLabel
} from './summary/summary-calc';
import {
  ChargesSummaryResponse,
  ExternalParticipantItem,
  GameChargeItem,
  GameSummaryItem,
  MonthlyFeesSummaryResponse,
  PaymentFrequency,
  PaymentStatus,
  PaymentFrequencyFields,
  RachaMemberSummary,
  RachaSummaryViewModel
} from './summary/summary.model';

export { parseRentAmountToCents } from './create-racha-form/create-racha-form';

const PAGE_SIZE = 5;
const CENT_ADJUSTMENT_NOTE = 'Ajuste de R$ 0,01 por centavos em algumas cotas';
const MONTH_NAMES = ['janeiro', 'fevereiro', 'março', 'abril', 'maio', 'junho', 'julho', 'agosto', 'setembro', 'outubro', 'novembro', 'dezembro'];

function apiErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof HttpErrorResponse && typeof err.error === 'object' && err.error !== null) {
    const inner = (err.error as { error?: { message?: unknown } }).error;
    if (inner && typeof inner.message === 'string' && inner.message.trim()) return inner.message;
  }
  return fallback;
}

function formatMonthLabel(month: string): string {
  const [year, monthNumber] = month.split('-');
  const name = MONTH_NAMES[Number(monthNumber) - 1];
  return name && year ? `${name[0].toUpperCase()}${name.slice(1)} de ${year}` : month;
}

function statusForUser(userId: string, charges: GameChargeItem[]): PaymentStatus | null {
  const own = charges.filter((charge) => charge.userId === userId);
  if (own.some((charge) => charge.status === 'PENDING')) return 'PENDING';
  if (own.some((charge) => charge.status === 'PAID')) return 'PAID';
  return own.some((charge) => charge.status === 'VOID') ? 'VOID' : null;
}

@Component({
  selector: 'app-rachas',
  imports: [
    FormField,
    CreateRachaForm,
    ChargeButton,
    RachaDetail,
    LucideUserPlus,
    TaskPaymentModal,
    VenueSummaryCard,
    MembersTable,
    ExternalMemberModal,
    SettleConfirmModal
  ],
  templateUrl: './rachas.html',
  styleUrl: './rachas.css'
})
export class Rachas implements OnInit {
  protected readonly teamContext = inject(TeamContext);
  private readonly api = inject(TeamApiService);
  private readonly summaryApi = inject(RachaSummaryApiService);
  private readonly paymentTasksApi = inject(PaymentTasksApiService);

  private readonly paymentTasksState = signal<PaymentTaskItem[]>([]);
  protected readonly paymentTasks = this.paymentTasksState.asReadonly();
  protected readonly paymentTasksError = signal('');
  protected readonly taskActionError = signal('');
  protected readonly removingTaskId = signal<string | null>(null);
  protected readonly activeTaskTarget = signal<{
    rowName: string;
    targetType: 'member' | 'external';
    targetId: string;
  } | null>(null);
  private readonly taskPeriodState = signal<{ month: string } | { gameId: string } | null>(null);
  protected readonly taskMonth = computed(() => {
    const period = this.taskPeriodState();
    return period && 'month' in period ? period.month : null;
  });
  protected readonly taskGameId = computed(() => {
    const period = this.taskPeriodState();
    return period && 'gameId' in period ? period.gameId : null;
  });
  protected readonly rowHasMoneyPaid = rowHasMoneyPaid;

  protected readonly pageSize = PAGE_SIZE;
  protected readonly page = linkedSignal({
    source: () => this.teamContext.activeTeamId(),
    computation: () => 1
  });
  protected readonly joinError = signal('');
  protected readonly successMessage = signal('');
  protected readonly joining = signal(false);
  private readonly settlingUserIdState = signal<string | null>(null);
  private readonly settleErrorState = signal('');
  readonly settlingUserId = this.settlingUserIdState.asReadonly();
  readonly settleError = this.settleErrorState.asReadonly();
  private readonly updatingRoleUserIdState = signal<string | null>(null);
  protected readonly updatingRoleUserId = this.updatingRoleUserIdState.asReadonly();
  private readonly roleErrorState = signal('');
  protected readonly roleError = this.roleErrorState.asReadonly();
  protected readonly roleOptions: readonly Role[] = ['presidente', 'tesoureira', 'membro'];

  protected readonly canCharge = computed(() => {
    const role = this.teamContext.activeRole();
    return role === 'presidente' || role === 'tesoureira';
  });
  protected readonly canSettleMonthly = computed(() => {
    const role = this.teamContext.activeRole();
    return role === 'presidente' || role === 'tesoureira';
  });
  protected readonly isLockedTeam = computed(() => Boolean(this.teamContext.activeTeam()?.lockedAt));
  protected readonly canEditBall = computed(() => {
    const role = this.teamContext.activeRole();
    return role === 'presidente' || role === 'tesoureira';
  });

  protected readonly summaryResource = resource({
    params: () => {
      const teamId = this.teamContext.activeTeamId();
      const activeTeam = this.teamContext.activeTeam();
      if (!teamId || (!activeTeam && !this.teamContext.loaded())) return undefined;
      const fields = activeTeam as (Team & PaymentFrequencyFields) | null;
      const mode = fields?.paymentFrequency === 'mensal' ? 'mensal' : 'diaria';
      return `${teamId}|${mode}`;
    },
    loader: ({ params }) => {
      const [teamId, mode] = params.split('|');
      return this.loadSummary({ teamId, mode: mode === 'mensal' ? 'mensal' : 'diaria' });
    }
  });

  protected readonly summary = computed(() =>
    this.summaryResource.hasValue() ? this.summaryResource.value() : undefined
  );
  protected readonly members = computed(() => this.summary()?.members ?? []);
  protected readonly isMensalMode = computed(() => this.summary()?.mode === 'mensal');
  protected readonly externalModalOpen = signal(false);
  protected readonly settleModalTarget = signal<RachaMemberSummary | null>(null);
  private readonly rowActionBusyState = signal<string | null>(null);

  protected readonly monthlyTableRows = computed<MemberTableRow[]>(() => {
    if (this.summary()?.mode !== 'mensal') return [];
    return this.members().map((row) => {
      const isExternal = row.isExternal === true;
      const rowKey = row.rowKey ?? (isExternal ? `ext:${row.externalId ?? ''}` : `user:${row.userId}`);
      const task = paymentTaskForRow(row, this.paymentTasks());
      return {
        rowKey,
        targetType: isExternal ? 'external' : 'member',
        targetId: isExternal ? row.externalId || row.userId : row.userId,
        userId: row.userId,
        externalId: row.externalId ?? null,
        name: row.name,
        isExternal,
        roleLabel: isExternal ? 'Externo' : roleLabel(row.role),
        roleValue: isExternal ? undefined : row.role,
        amountCents: row.amountCents ?? row.paymentAmountCents ?? null,
        paymentStatus: row.paymentStatus ?? null,
        taskLabel: task?.taskLabel ?? null,
        note: task?.note?.trim() || null,
        hasBall: row.hasBall ?? false
      };
    });
  });

  protected readonly busyTableRowKey = computed<string | null>(() => {
    const actionKey = this.rowActionBusyState();
    if (actionKey) return actionKey;
    const lockKey = this.settlingUserId();
    if (lockKey) {
      return (
        this.monthlyTableRows().find(
          (row) => row.rowKey === lockKey || row.targetId === lockKey || row.externalId === lockKey
        )?.rowKey ?? lockKey
      );
    }
    const roleUserId = this.updatingRoleUserId();
    if (roleUserId) return `user:${roleUserId}`;
    return null;
  });

  protected readonly pagedMembers = computed(() => {
    const start = (this.page() - 1) * PAGE_SIZE;
    return this.members().slice(start, start + PAGE_SIZE);
  });
  protected readonly totalPages = computed(() =>
    Math.max(1, Math.ceil(this.members().length / PAGE_SIZE))
  );

  protected readonly joinModel = signal({ inviteCode: '' });
  protected readonly joinForm = form(this.joinModel, (path) => {
    required(path.inviteCode, { message: 'Informe o código de convite.' });
    minLength(path.inviteCode, 4, { message: 'O código de convite tem pelo menos 4 caracteres.' });
  });

  ngOnInit(): void {
    if (!this.teamContext.loaded() && !this.teamContext.loading()) void this.teamContext.loadTeams();
  }

  protected readonly roleLabel = roleLabel;
  protected readonly formatBrl = formatBrlCents;

  protected paymentStatusLabel(status: PaymentStatus | null | undefined): string {
    if (status === 'PAID') return 'Pago';
    if (status === 'VOID') return 'Estornado';
    return 'Pendente';
  }

  protected nextPage(): void {
    this.page.set(Math.min(this.totalPages(), this.page() + 1));
  }

  protected previousPage(): void {
    this.page.set(Math.max(1, this.page() - 1));
  }

  protected reloadTeams(): void {
    void this.teamContext.loadTeams();
  }

  protected reloadSummary(): void {
    this.summaryResource.reload();
  }

  protected onExternalsChanged(): void {
    this.summaryResource.reload();
  }

  protected onVenueAccountChanged(): void {
    this.summaryResource.reload();
  }

  protected overlayTaskForRow(row: RachaMemberSummary): PaymentTaskItem | null {
    if (rowHasMoneyPaid(row)) return null;
    return paymentTaskForRow(row, this.paymentTasks());
  }

  protected openTaskModal(row: RachaMemberSummary): void {
    if (!this.canCharge() || rowHasMoneyPaid(row)) return;
    if (paymentTaskForRow(row, this.paymentTasks())) return;
    const isExternal = row.isExternal === true || row.targetType === 'external';
    const targetId = isExternal ? row.externalId || row.userId : row.userId;
    if (!targetId) return;
    this.taskActionError.set('');
    this.activeTaskTarget.set({
      rowName: row.name,
      targetType: isExternal ? 'external' : 'member',
      targetId
    });
  }

  protected onTaskSaved(_item: PaymentTaskItem): void {
    this.activeTaskTarget.set(null);
    if (this.summary()?.mode === 'mensal') {
      this.taskPeriodState.set(null);
      this.summaryResource.reload();
      return;
    }
    this.retryPaymentTasks();
  }

  protected retryPaymentTasks(): void {
    const teamId = this.teamContext.activeTeamId();
    const period = this.taskPeriodState();
    if (!teamId || !period) return;
    void this.fetchPaymentTasks(teamId, period);
  }

  protected async removeTask(task: PaymentTaskItem): Promise<void> {
    if (this.removingTaskId() !== null || !this.canCharge()) return;
    const teamId = this.teamContext.activeTeamId();
    if (!teamId) return;
    this.removingTaskId.set(task.id);
    this.taskActionError.set('');
    try {
      await firstValueFrom(this.paymentTasksApi.remove(teamId, task.id));
      const period = this.taskPeriodState();
      if (period && this.teamContext.activeTeamId() === teamId) {
        await this.fetchPaymentTasks(teamId, period);
      }
    } catch {
      this.taskActionError.set('Não foi possível desfazer o pagamento por tarefa. Tente novamente.');
    } finally {
      this.removingTaskId.set(null);
    }
  }

  protected inviteExternal(nickname: string): void {
    const team = this.teamContext.activeTeam();
    if (!team) return;
    const message = buildExternalInviteMessage({
      teamName: team.name,
      inviteCode: team.inviteCode,
      baseUrl: globalThis.location?.origin || ''
    });
    globalThis.open(buildInviteWhatsappUrl(message), '_blank', 'noopener');
  }

  async settleMonthly(memberOrId: string | RachaMemberSummary): Promise<void> {
    if (this.settlingUserId() !== null || this.isLockedTeam()) return;
    const teamId = this.teamContext.activeTeamId();
    const current = this.summary();
    if (!teamId || current?.mode !== 'mensal') return;
    const isRow = typeof memberOrId !== 'string';
    const external = isRow && memberOrId.isExternal ? memberOrId : null;
    const lockKey = external ? `ext:${external.externalId}` : isRow ? memberOrId.userId : memberOrId;
    this.settlingUserIdState.set(lockKey);
    this.settleErrorState.set('');
    try {
      const request = external?.externalId
        ? this.summaryApi.settleExternalMonthlyFee(teamId, external.externalId, current.month ?? undefined)
        : this.summaryApi.settleMonthlyFee(teamId, lockKey, current.month ?? undefined);
      await firstValueFrom(request);
      const monthly = await firstValueFrom(
        this.summaryApi.getMonthlyFees(teamId, current.month ?? undefined)
      );
      this.summaryResource.set(this.mapMonthlySummary(monthly));
      this.startPaymentTasksLoad(teamId, { month: monthly.month });
      this.settleErrorState.set('');
    } catch (err) {
      this.settleErrorState.set(apiErrorMessage(err, 'Não foi possível dar baixa. Tente novamente.'));
    } finally {
      this.settlingUserIdState.set(null);
    }
  }

  async reverseMonthlyRow(member: RachaMemberSummary): Promise<void> {
    if (this.settlingUserId() !== null || this.isLockedTeam()) return;
    const teamId = this.teamContext.activeTeamId();
    const current = this.summary();
    if (!teamId || current?.mode !== 'mensal' || member.paymentStatus !== 'PAID') return;
    const isExternal = member.isExternal === true || member.targetType === 'external';
    const externalId = member.externalId || member.userId;
    if (isExternal && !externalId) return;
    const lockKey = isExternal ? `ext:${externalId}` : member.userId;
    this.settlingUserIdState.set(lockKey);
    this.settleErrorState.set('');
    try {
      const month = current.month ?? undefined;
      const request = isExternal
        ? this.summaryApi.reverseExternalMonthlyFee(teamId, externalId, month)
        : this.summaryApi.reverseMonthlyFee(teamId, member.userId, month);
      await firstValueFrom(request);
      const monthly = await firstValueFrom(this.summaryApi.getMonthlyFees(teamId, month));
      this.summaryResource.set(this.mapMonthlySummary(monthly));
      this.startPaymentTasksLoad(teamId, { month: monthly.month });
      this.settleErrorState.set('');
    } catch (err) {
      this.settleErrorState.set(this.reverseErrorMessage(err));
    } finally {
      this.settlingUserIdState.set(null);
    }
  }

  private reverseErrorMessage(err: unknown): string {
    if (err instanceof HttpErrorResponse) {
      if (err.status === 403) return 'Sem permissão para estornar mensalidade.';
      if (err.status === 409) {
        return 'Não foi possível estornar: verifique se a mensalidade está paga ou já foi estornada.';
      }
    }
    return apiErrorMessage(err, 'Não foi possível estornar a mensalidade. Tente novamente.');
  }

  protected async onRoleChange(member: RachaMemberSummary, event: Event): Promise<void> {
    const select = event.target as HTMLSelectElement;
    await this.updateMemberRoleByValue(member, select.value as Role, select);
  }

  protected openSettleModalFor(row: MemberTableRow): void {
    if (!this.canSettleMonthly() || this.isLockedTeam()) return;
    const member = this.findSummaryForTableRow(row);
    if (!member || member.paymentStatus !== 'PENDING') return;
    this.settleModalTarget.set(member);
  }

  protected async confirmMoneyFromModal(): Promise<void> {
    const target = this.settleModalTarget();
    if (!target) return;
    await this.settleMonthly(target);
    if (!this.settleError()) this.settleModalTarget.set(null);
  }

  protected startTaskFromModal(): void {
    const target = this.settleModalTarget();
    if (!target || !this.canSettleMonthly()) return;
    this.taskActionError.set('');
    this.taskPeriodState.set({ month: this.summary()?.month ?? '' });
    this.activeTaskTarget.set({
      rowName: target.name,
      targetType: target.isExternal ? 'external' : 'member',
      targetId: target.isExternal ? target.externalId || target.userId : target.userId
    });
    this.settleModalTarget.set(null);
  }

  protected onTableReverse(row: MemberTableRow): void {
    const member = this.findSummaryForTableRow(row);
    if (member) void this.reverseMonthlyRow(member);
  }

  protected async onTableToggleBall(row: MemberTableRow): Promise<void> {
    const teamId = this.teamContext.activeTeamId();
    if (!teamId || !this.canEditBall() || this.isLockedTeam() || this.rowActionBusyState() || !row.targetId) return;
    this.rowActionBusyState.set(row.rowKey);
    this.settleErrorState.set('');
    try {
      await firstValueFrom(
        this.summaryApi.setBallFlag(teamId, {
          targetType: row.targetType,
          targetId: row.targetId,
          hasBall: !row.hasBall
        })
      );
      this.summaryResource.reload();
    } catch (err) {
      this.settleErrorState.set(apiErrorMessage(err, 'Não foi possível atualizar a bola. Tente novamente.'));
    } finally {
      this.rowActionBusyState.set(null);
    }
  }

  protected onExternalSaved(): void {
    this.externalModalOpen.set(false);
    this.summaryResource.reload();
  }

  protected async onTableRemoveExternal(row: MemberTableRow): Promise<void> {
    const teamId = this.teamContext.activeTeamId();
    const externalId = row.externalId || row.targetId;
    if (!teamId || !row.isExternal || this.isLockedTeam() || this.rowActionBusyState() || !externalId) return;
    this.rowActionBusyState.set(row.rowKey);
    this.roleErrorState.set('');
    try {
      await firstValueFrom(this.summaryApi.removeExternal(teamId, externalId));
      this.summaryResource.reload();
    } catch (err) {
      this.roleErrorState.set(apiErrorMessage(err, 'Não foi possível remover a pessoa externa.'));
    } finally {
      this.rowActionBusyState.set(null);
    }
  }

  protected onTableRoleChange(event: { row: MemberTableRow; role: Role }): void {
    const member = this.findSummaryForTableRow(event.row);
    if (member) void this.updateMemberRoleByValue(member, event.role);
  }

  private findSummaryForTableRow(row: MemberTableRow): RachaMemberSummary | undefined {
    return this.members().find(
      (member) =>
        (member.rowKey !== undefined && member.rowKey === row.rowKey) ||
        (row.isExternal
          ? Boolean(member.isExternal) && (member.externalId || member.userId) === row.targetId
          : !member.isExternal && member.userId === row.targetId)
    );
  }

  private async updateMemberRoleByValue(
    member: RachaMemberSummary,
    nextRole: Role,
    select?: HTMLSelectElement
  ): Promise<void> {
    const teamId = this.teamContext.activeTeamId();
    if (!teamId || member.isExternal || nextRole === member.role) {
      if (select) select.value = member.role;
      return;
    }
    if (!this.roleOptions.includes(nextRole) || this.updatingRoleUserId() !== null) {
      if (select) select.value = member.role;
      return;
    }
    this.updatingRoleUserIdState.set(member.userId);
    this.roleErrorState.set('');
    try {
      const updated = await firstValueFrom(this.api.updateMemberRole(teamId, member.userId, nextRole));
      const current = this.summary();
      if (current) {
        this.summaryResource.set({
          ...current,
          members: current.members.map((item) =>
            !item.isExternal && item.userId === member.userId
              ? { ...item, role: updated.role ?? nextRole }
              : item
          )
        });
      }
      this.successMessage.set(`Papel de ${member.name} atualizado para ${roleLabel(nextRole)}.`);
      void this.teamContext.loadTeams();
    } catch (err) {
      if (select) select.value = member.role;
      this.roleErrorState.set(this.roleChangeErrorMessage(err));
    } finally {
      this.updatingRoleUserIdState.set(null);
    }
  }

  private roleChangeErrorMessage(err: unknown): string {
    if (err instanceof HttpErrorResponse) {
      const body = err.error as { code?: unknown; error?: { code?: unknown } } | null;
      const code = body?.error?.code ?? body?.code;
      if (err.status === 409 || code === 'LAST_PRESIDENT_REQUIRED') {
        return 'Não é possível rebaixar o último presidente do racha. Promova outro membro primeiro.';
      }
    }
    return apiErrorMessage(err, 'Não foi possível alterar o papel do membro. Tente novamente.');
  }

  protected onRachaCreated(team: Team): void {
    this.successMessage.set(`Racha "${team.name}" criado com sucesso.`);
  }

  protected onJoinSubmit(event: Event): void {
    event.preventDefault();
    this.joinError.set('');
    this.successMessage.set('');
    void submit(this.joinForm, {
      action: async (field) => {
        const inviteCode = field().value().inviteCode.trim();
        this.joining.set(true);
        try {
          const team = await firstValueFrom(this.api.joinTeam(inviteCode));
          this.teamContext.addTeam(team);
          this.joinModel.set({ inviteCode: '' });
          this.successMessage.set(`Você entrou no racha "${team.name}".`);
        } catch (err) {
          this.joinError.set(apiErrorMessage(err, 'Código de convite inválido ou não encontrado.'));
        } finally {
          this.joining.set(false);
        }
        return undefined;
      }
    });
  }

  private paymentTasksReqSeq = 0;

  private async loadSummary(request: { teamId: string; mode: PaymentFrequency }): Promise<RachaSummaryViewModel> {
    this.paymentTasksReqSeq++;
    this.activeTaskTarget.set(null);
    this.paymentTasksState.set([]);
    this.paymentTasksError.set('');
    this.taskActionError.set('');
    this.taskPeriodState.set(null);
    if (request.mode === 'mensal') {
      const [monthly, members, externals] = await Promise.all([
        firstValueFrom(this.summaryApi.getMonthlyFees(request.teamId)),
        firstValueFrom(this.summaryApi.listMembers(request.teamId)),
        firstValueFrom(this.summaryApi.listExternals(request.teamId))
      ]);
      const activeExternals = externals.filter((external) => external.active !== false);
      const ballByUserId = new Map(members.map((member) => [member.userId, member.hasBall ?? false]));
      const ballByExternalId = new Map(activeExternals.map((external) => [external.id, external.hasBall ?? false]));
      const mapped = this.mapMonthlySummary(monthly, ballByUserId, ballByExternalId);
      this.startPaymentTasksLoad(request.teamId, { month: monthly.month });
      return mapped;
    }
    const [games, members, externals] = await Promise.all([
      firstValueFrom(this.summaryApi.listUpcomingGames(request.teamId)),
      firstValueFrom(this.summaryApi.listMembers(request.teamId)),
      firstValueFrom(this.summaryApi.listExternals(request.teamId))
    ]);
    const activeExternals = externals
      .filter((external) => external.active !== false)
      .sort((a, b) => a.nickname.localeCompare(b.nickname));
    const game = [...games].sort((a, b) => Date.parse(a.startsAt) - Date.parse(b.startsAt))[0] ?? null;
    if (!game) return this.mapDailyWithoutGame(members, activeExternals);
    this.startPaymentTasksLoad(request.teamId, { gameId: game.id });
    const chargesResponse = await firstValueFrom(this.loadChargesSafely(request.teamId, game));
    const charges = chargesResponse.charges ?? [];
    const quota = computeDailyPerMember(game.rentAmountCents, charges, game.confirmedCount, members.length);
    return {
      mode: 'diaria',
      nextGameDateLabel: formatDateBr(game.startsAt),
      referenceDateIso: game.startsAt,
      venueName: game.venueName,
      dueLabel: null,
      perMemberLabel: quota.perMemberCents === null ? null : formatBrlCents(quota.perMemberCents),
      perMemberIsEstimate: quota.isEstimate,
      perMemberNote: quota.perMemberCents === null
        ? 'Sem base para calcular a cota.'
        : quota.hasCentAdjustment ? CENT_ADJUSTMENT_NOTE : '',
      remainingCents: computeRemainingDailyCents(game.rentAmountCents, charges),
      chargeReferenceDate: formatDateBr(game.startsAt),
      members: [
        ...members.map((member) => ({
          ...member,
          rowKey: `user:${member.userId}`,
          paymentStatus: statusForUser(member.userId, charges),
          paymentAmountCents: pendingAmountForUser(member.userId, charges)
        })),
        ...activeExternals.map((external) => mapExternalDailyRow(external, charges))
      ]
    };
  }

  private startPaymentTasksLoad(
    teamId: string,
    period: { month: string } | { gameId: string }
  ): void {
    if (this.teamContext.activeTeamId() !== teamId) return;
    this.taskPeriodState.set(period);
    void this.fetchPaymentTasks(teamId, period);
  }

  private async fetchPaymentTasks(
    teamId: string,
    period: { month: string } | { gameId: string }
  ): Promise<void> {
    this.paymentTasksError.set('');
    const seq = ++this.paymentTasksReqSeq;
    try {
      const items = await firstValueFrom(this.paymentTasksApi.list(teamId, period));
      if (seq !== this.paymentTasksReqSeq || this.teamContext.activeTeamId() !== teamId) return;
      this.paymentTasksState.set(items);
    } catch {
      if (seq !== this.paymentTasksReqSeq || this.teamContext.activeTeamId() !== teamId) return;
      this.paymentTasksError.set('Não foi possível carregar as quitações por tarefa.');
    }
  }

  private loadChargesSafely(teamId: string, game: GameSummaryItem): Observable<ChargesSummaryResponse> {
    return this.summaryApi.listCharges(teamId, game.id).pipe(
      catchError(() => of({ gameId: game.id, rentAmountCents: game.rentAmountCents, charges: [] }))
    );
  }

  private mapDailyWithoutGame(
    members: RachaMemberSummary[],
    externals: ExternalParticipantItem[]
  ): RachaSummaryViewModel {
    return {
      mode: 'diaria',
      nextGameDateLabel: null,
      referenceDateIso: null,
      dueLabel: null,
      perMemberLabel: null,
      perMemberIsEstimate: false,
      perMemberNote: '',
      remainingCents: null,
      chargeReferenceDate: null,
      members: [
        ...members.map((member) => ({ ...member, rowKey: `user:${member.userId}` })),
        ...externals.map((external) => mapExternalDailyRow(external, []))
      ]
    };
  }

  private mapMonthlySummary(
    summary: MonthlyFeesSummaryResponse,
    ballByUserId?: Map<string, boolean>,
    ballByExternalId?: Map<string, boolean>
  ): RachaSummaryViewModel {
    const hasAdjustment = new Set(summary.fees.map((fee) => fee.amountCents)).size > 1;
    const prevBall = new Map((this.summary()?.members ?? []).map((member) => [member.rowKey, member.hasBall ?? false]));
    return {
      mode: 'mensal',
      nextGameDateLabel: null,
      referenceDateIso: null,
      month: summary.month,
      monthLabel: formatMonthLabel(summary.month),
      monthlyTargetLabel: formatBrlCents(summary.monthlyTargetCents),
      dueLabel: summary.dueDate
        ? formatDateBr(summary.dueDate)
        : summary.dueDay ? `Dia ${summary.dueDay}` : null,
      chargeReferenceDate: monthlyChargeReferenceDate(summary),
      perMemberLabel: formatBrlCents(summary.baseAmountCents),
      perMemberIsEstimate: false,
      perMemberNote: hasAdjustment ? CENT_ADJUSTMENT_NOTE : '',
      remainingCents: summary.remainingCents,
      members: summary.fees.map((fee) => {
        const row = mapMonthlyFeeRow(fee);
        const externalId = row.externalId || '';
        const hasBall = row.isExternal
          ? (ballByExternalId?.get(externalId) ?? prevBall.get(row.rowKey) ?? false)
          : (ballByUserId?.get(row.userId) ?? prevBall.get(row.rowKey) ?? false);
        return { ...row, hasBall };
      })
    };
  }
}
