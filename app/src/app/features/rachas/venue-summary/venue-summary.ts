import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, linkedSignal, output, resource, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { TeamContext } from '../../../core/team/team-context';
import { VenueSummaryApiService } from './venue-accounts-api.service';
import { VenueAccountsResponse, VenueMonthlyAccount } from './venue-summary.model';

const BRL_FORMATTER = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' });

export function formatBrl(amountCents: number): string {
  return BRL_FORMATTER.format(amountCents / 100).replace(/\u00A0/g, ' ');
}

export function formatDueDate(isoDate: string): string {
  const [year, month, day] = isoDate.split('-');
  if (!year || !month || !day) return isoDate;
  return `${day}/${month}/${year}`;
}

@Component({
  selector: 'app-venue-summary',
  templateUrl: './venue-summary.html',
  styleUrl: './venue-summary.css'
})
export class VenueSummaryCard {
  private readonly teamContext = inject(TeamContext);
  private readonly api = inject(VenueSummaryApiService);

  readonly changed = output<void>();

  private readonly busyState = signal(false);
  readonly busy = this.busyState.asReadonly();
  private readonly payErrorState = signal('');
  readonly payError = this.payErrorState.asReadonly();

  readonly accountsResource = resource({
    params: () => this.teamContext.activeTeamId(),
    loader: ({ params }): Promise<VenueAccountsResponse> =>
      params
        ? firstValueFrom(this.api.getVenueAccounts(params))
        : Promise.resolve({ accounts: [], highlight: null, overdueCount: 0 })
  });

  private readonly paidOverride = linkedSignal<string | null, VenueMonthlyAccount | null>({
    source: () => this.teamContext.activeTeamId(),
    computation: () => null
  });
  private readonly overdueOverride = linkedSignal<string | null, number | null>({
    source: () => this.teamContext.activeTeamId(),
    computation: () => null
  });

  private readonly loadedResponse = computed<VenueAccountsResponse | undefined>(() =>
    this.accountsResource.error() ? undefined : this.accountsResource.value()
  );

  readonly account = computed<VenueMonthlyAccount | null>(
    () => this.paidOverride() ?? this.loadedResponse()?.highlight ?? null
  );
  readonly overdueCount = computed(
    () => this.overdueOverride() ?? this.loadedResponse()?.overdueCount ?? 0
  );
  readonly tone = computed<'red' | 'blue' | 'green'>(() => {
    const acc = this.account();
    if (!acc) return 'blue';
    if (acc.status === 'PAID') return 'green';
    return acc.isOverdue ? 'red' : 'blue';
  });
  readonly statusLabel = computed(() => {
    const tone = this.tone();
    return tone === 'green' ? 'Paga' : tone === 'red' ? 'Vencida' : 'A vencer';
  });
  readonly dueDateLabel = computed(() => {
    const acc = this.account();
    return acc ? formatDueDate(acc.dueDate) : '';
  });
  readonly canAct = computed(() => {
    const role = this.teamContext.activeRole();
    return (role === 'presidente' || role === 'tesoureira') && !this.teamContext.activeTeam()?.lockedAt;
  });

  async payVenue(): Promise<void> {
    if (this.busy()) return;
    const teamId = this.teamContext.activeTeamId();
    const acc = this.account();
    if (!teamId || !acc) return;

    this.busyState.set(true);
    this.payErrorState.set('');
    try {
      const res = await firstValueFrom(this.api.settleVenueAccount(teamId, acc.id));
      this.paidOverride.set(res.account);
      this.overdueOverride.set(res.overdueCount);
      this.changed.emit();
    } catch (err) {
      this.payErrorState.set(this.actionErrorMessage(err));
    } finally {
      this.busyState.set(false);
    }
  }

  async reverseVenue(): Promise<void> {
    if (this.busy()) return;
    const teamId = this.teamContext.activeTeamId();
    const acc = this.account();
    if (!teamId || !acc) return;

    this.busyState.set(true);
    this.payErrorState.set('');
    try {
      const res = await firstValueFrom(this.api.reverseVenueAccount(teamId, acc.id));
      this.paidOverride.set(res.account);
      this.overdueOverride.set(res.overdueCount);
      this.changed.emit();
    } catch (err) {
      this.payErrorState.set(this.actionErrorMessage(err));
    } finally {
      this.busyState.set(false);
    }
  }

  protected readonly formatBrl = formatBrl;

  private actionErrorMessage(err: unknown): string {
    if (err instanceof HttpErrorResponse) {
      const code = (err.error as { error?: { code?: string } } | null)?.error?.code;
      if (err.status === 403 || code === 'FORBIDDEN_ROLE') {
        return 'Sem permissão: apenas presidente ou tesoureira podem dar baixa ou estornar.';
      }
      if (err.status === 409 && code === 'TEAM_LOCKED') {
        return 'Racha encerrado: somente leitura.';
      }
    }
    return 'Não foi possível concluir a operação. Tente novamente.';
  }
}
