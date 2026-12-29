import { HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, linkedSignal, resource, signal } from '@angular/core';
import { FormField, form, minLength, required, submit } from '@angular/forms/signals';
import { Observable, catchError, firstValueFrom, of } from 'rxjs';
import { TeamApiService } from '../../core/team/team-api.service';
import { TeamContext } from '../../core/team/team-context';
import { Team } from '../../core/team/team.model';
import { ChargeButton } from './charge-button/charge-button';
import { CreateRachaForm } from './create-racha-form/create-racha-form';
import { RachaSummaryApiService } from './summary/racha-summary-api.service';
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
  imports: [FormField, CreateRachaForm, ChargeButton],
  templateUrl: './rachas.html',
  styleUrl: './rachas.css'
})
export class Rachas implements OnInit {
  protected readonly teamContext = inject(TeamContext);
  private readonly api = inject(TeamApiService);
  private readonly summaryApi = inject(RachaSummaryApiService);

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

  protected readonly canCharge = computed(() => {
    const role = this.teamContext.activeRole();
    return role === 'presidente' || role === 'tesoureira';
  });
  protected readonly canSettleMonthly = computed(() => this.teamContext.activeRole() === 'tesoureira');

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

  async settleMonthly(memberId: string): Promise<void> {
    if (this.settlingUserId() !== null) return;
    const teamId = this.teamContext.activeTeamId();
    const current = this.summary();
    if (!teamId || current?.mode !== 'mensal') return;
    this.settlingUserIdState.set(memberId);
    this.settleErrorState.set('');
    try {
      await firstValueFrom(
        this.summaryApi.settleMonthlyFee(teamId, memberId, current.month ?? undefined)
      );
      this.summaryResource.reload();
    } catch (err) {
      this.settleErrorState.set(apiErrorMessage(err, 'Não foi possível dar baixa. Tente novamente.'));
    } finally {
      this.settlingUserIdState.set(null);
    }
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

  private async loadSummary(request: { teamId: string; mode: PaymentFrequency }): Promise<RachaSummaryViewModel> {
    if (request.mode === 'mensal') {
      const monthly = await firstValueFrom(this.summaryApi.getMonthlyFees(request.teamId));
      return this.mapMonthlySummary(monthly);
    }
    const [games, members] = await Promise.all([
      firstValueFrom(this.summaryApi.listUpcomingGames(request.teamId)),
      firstValueFrom(this.summaryApi.listMembers(request.teamId))
    ]);
    const game = [...games].sort((a, b) => Date.parse(a.startsAt) - Date.parse(b.startsAt))[0] ?? null;
    if (!game) return this.mapDailyWithoutGame(members);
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
      members: members.map((member) => ({
        ...member,
        paymentStatus: statusForUser(member.userId, charges),
        paymentAmountCents: pendingAmountForUser(member.userId, charges)
      }))
    };
  }

  private loadChargesSafely(teamId: string, game: GameSummaryItem): Observable<ChargesSummaryResponse> {
    return this.summaryApi.listCharges(teamId, game.id).pipe(
      catchError(() => of({ gameId: game.id, rentAmountCents: game.rentAmountCents, charges: [] }))
    );
  }

  private mapDailyWithoutGame(members: RachaMemberSummary[]): RachaSummaryViewModel {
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
      members
    };
  }

  private mapMonthlySummary(summary: MonthlyFeesSummaryResponse): RachaSummaryViewModel {
    const hasAdjustment = new Set(summary.fees.map((fee) => fee.amountCents)).size > 1;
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
      members: summary.fees.map((fee) => ({
        userId: fee.userId,
        name: fee.name,
        role: fee.role,
        amountCents: fee.amountCents,
        paymentAmountCents: fee.amountCents,
        paymentStatus: fee.status
      }))
    };
  }
}
