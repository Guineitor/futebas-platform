import { HttpErrorResponse } from '@angular/common/http';
import { Component, DestroyRef, ElementRef, OnInit, computed, effect, inject, signal, viewChild } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { TeamContext } from '../../core/team/team-context';
import { CaixaApiService } from './caixa-api.service';
import { CaixaGame, Charge, LedgerEntry } from './caixa.model';
import { FinanceLogsSection } from './finance-logs/finance-logs';

const KIND_LABELS: Record<string, string> = {
  charge_payment: 'Pagamento Pix',
  reversal: 'Estorno',
  monthly_fee_payment: 'Mensalidade recebida',
  avulso_payment: 'Avulso recebido',
  venue_payment: 'Mensalidade da quadra',
  transfer_in: 'Saldo recebido do racha anterior',
  transfer_out: 'Saldo transferido para novo racha'
};

const BRL = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' });
const DATE_TIME = new Intl.DateTimeFormat('pt-BR', {
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  timeZone: 'America/Bahia'
});

export function formatBRL(cents: number): string {
  return BRL.format(cents / 100).replace(/\u00A0/g, ' ');
}

interface PendingConfirmation {
  kind: 'settle' | 'reverse';
  charge: Charge;
}

function extractErrorCode(err: HttpErrorResponse): string {
  const body: unknown = err.error;
  if (!body || typeof body !== 'object') return '';
  const inner = 'error' in body ? (body as { error?: unknown }).error : body;
  if (!inner || typeof inner !== 'object' || !('code' in inner)) return '';
  const code = (inner as { code?: unknown }).code;
  return typeof code === 'string' ? code : '';
}

function describeError(err: unknown): string {
  if (!(err instanceof HttpErrorResponse)) {
    return 'Não foi possível concluir a operação. Tente novamente.';
  }
  const code = extractErrorCode(err);
  if (code === 'NO_CONFIRMED_RSVP') {
    return 'Não há jogadoras confirmadas para ratear. Confirme a presença no jogo antes de gerar o rateio.';
  }
  if (code === 'ALREADY_REVERSED') {
    return 'Esta cobrança já foi estornada. Confira o extrato atualizado abaixo.';
  }
  if (code === 'CHARGE_NOT_PAID') {
    return 'Só é possível estornar uma cobrança que já foi paga.';
  }
  if (code === 'CHARGE_VOID') {
    return 'Esta cobrança está anulada e não pode receber baixa Pix.';
  }
  if (code === 'MONTHLY_USE_MONTHLY_FEES') {
    return 'No racha mensal o aluguel é cobrado pela mensalidade na Home Racha. Use a mensalidade em vez de gerar rateio por jogo.';
  }
  if (err.status === 403) {
    return 'Sem permissão: somente a presidente ou a tesoureira pode realizar esta operação no caixa.';
  }
  return 'Não foi possível concluir a operação. Verifique sua conexão e tente novamente.';
}

@Component({
  selector: 'app-caixa',
  templateUrl: './caixa.html',
  imports: [FinanceLogsSection],
  styleUrl: './caixa.css'
})
export class Caixa implements OnInit {
  private readonly api = inject(CaixaApiService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly teamContext = inject(TeamContext);

  private readonly balanceState = signal(0);
  private readonly entriesState = signal<LedgerEntry[]>([]);
  private readonly gamesState = signal<CaixaGame[]>([]);
  private readonly selectedGameIdState = signal<string | null>(null);
  private readonly chargesState = signal<Charge[]>([]);
  private readonly ledgerHasMoreState = signal(false);
  private readonly ledgerLoadingMoreState = signal(false);
  private lastTeamId: string | null = null;
  private readonly ledgerSentinel = viewChild<ElementRef<HTMLElement>>('ledgerSentinel');

  readonly balanceCents = this.balanceState.asReadonly();
  readonly entries = this.entriesState.asReadonly();
  readonly games = this.gamesState.asReadonly();
  readonly selectedGameId = this.selectedGameIdState.asReadonly();
  readonly charges = this.chargesState.asReadonly();
  readonly ledgerHasMore = this.ledgerHasMoreState.asReadonly();
  readonly ledgerLoadingMore = this.ledgerLoadingMoreState.asReadonly();

  readonly submitting = signal(false);
  readonly errorMessage = signal('');
  readonly online = signal(typeof navigator === 'undefined' ? true : navigator.onLine);
  readonly pendingAction = signal<PendingConfirmation | null>(null);
  readonly reverseNote = signal('');

  readonly hasTeam = computed(() => this.teamContext.activeTeamId() !== null);
  readonly canWrite = computed(() => {
    const role = this.teamContext.activeRole();
    return role === 'presidente' || role === 'tesoureira';
  });
  readonly isMonthly = computed(() => this.teamContext.activeTeam()?.paymentFrequency === 'mensal');

  constructor() {
    this.lastTeamId = this.teamContext.activeTeamId();
    effect(() => {
      const teamId = this.teamContext.activeTeamId();
      if (teamId === this.lastTeamId) return;
      this.lastTeamId = teamId;
      this.balanceState.set(0);
      this.entriesState.set([]);
      this.ledgerHasMoreState.set(false);
      void this.reload();
    });
    effect((onCleanup) => {
      const sentinel = this.ledgerSentinel();
      if (!this.isMonthly() || !this.ledgerHasMore() || !sentinel || typeof IntersectionObserver === 'undefined') {
        return;
      }
      const observer = new IntersectionObserver((observed) => {
        if (observed.some((item) => item.isIntersecting)) void this.loadMoreLedger();
      });
      observer.observe(sentinel.nativeElement);
      onCleanup(() => observer.disconnect());
    });
  }

  ngOnInit(): void {
    const onOnline = () => this.online.set(true);
    const onOffline = () => this.online.set(false);
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);
    this.destroyRef.onDestroy(() => {
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
    });
    void this.reload();
  }

  async reload(): Promise<void> {
    this.errorMessage.set('');
    this.pendingAction.set(null);
    const teamId = this.teamContext.activeTeamId();
    if (!teamId) {
      this.balanceState.set(0);
      this.entriesState.set([]);
      this.ledgerHasMoreState.set(false);
      this.gamesState.set([]);
      this.selectedGameIdState.set(null);
      this.chargesState.set([]);
      return;
    }
    await Promise.all([this.loadLedger(teamId, false), this.loadGames(teamId)]);
  }

  onGameChange(event: Event): void {
    const gameId = (event.target as HTMLSelectElement).value;
    this.selectedGameIdState.set(gameId);
    this.chargesState.set([]);
    const teamId = this.teamContext.activeTeamId();
    if (teamId && gameId) void this.loadCharges(teamId, gameId, false);
  }

  openConfirm(kind: 'settle' | 'reverse', charge: Charge): void {
    if (this.submitting() || !this.online()) return;
    this.errorMessage.set('');
    this.reverseNote.set('');
    this.pendingAction.set({ kind, charge });
  }

  cancelConfirm(): void {
    if (!this.submitting()) this.pendingAction.set(null);
  }

  onReverseNoteInput(event: Event): void {
    this.reverseNote.set((event.target as HTMLInputElement).value);
  }

  async generateRateio(): Promise<void> {
    const teamId = this.teamContext.activeTeamId();
    const gameId = this.selectedGameId();
    if (this.submitting() || !this.online() || !teamId || !gameId || this.isMonthly() || !this.canWrite()) return;
    this.submitting.set(true);
    this.errorMessage.set('');
    try {
      await firstValueFrom(this.api.generateCharges(teamId, gameId));
    } catch (err) {
      this.errorMessage.set(describeError(err));
    } finally {
      await this.reloadFinancials(teamId, gameId);
      this.submitting.set(false);
    }
  }

  async confirmPending(): Promise<void> {
    const pending = this.pendingAction();
    const teamId = this.teamContext.activeTeamId();
    if (!pending || !teamId || this.submitting() || !this.online()) return;
    this.submitting.set(true);
    this.errorMessage.set('');
    try {
      if (pending.kind === 'settle') {
        await firstValueFrom(this.api.settleCharge(teamId, pending.charge.id));
      } else {
        await firstValueFrom(this.api.reverseCharge(teamId, pending.charge.id, this.reverseNote()));
      }
    } catch (err) {
      this.errorMessage.set(describeError(err));
    } finally {
      this.pendingAction.set(null);
      await this.reloadFinancials(teamId, pending.charge.gameId);
      this.submitting.set(false);
    }
  }

  formatBRL(cents: number): string {
    return formatBRL(cents);
  }

  formatSigned(cents: number): string {
    return cents > 0 ? `+${formatBRL(cents)}` : formatBRL(cents);
  }

  formatDate(iso: string): string {
    const date = new Date(iso);
    return Number.isNaN(date.getTime()) ? iso : DATE_TIME.format(date);
  }

  kindLabel(kind: LedgerEntry['kind']): string {
    return KIND_LABELS[kind] ?? kind;
  }

  entryName(entry: LedgerEntry): string {
    return entry.displayName || entry.note || 'Lançamento do caixa';
  }

  statusLabel(status: Charge['status']): string {
    if (status === 'PENDING') return 'Pendente';
    if (status === 'PAID') return 'Paga';
    return 'Estornada';
  }

  private async reloadFinancials(teamId: string, gameId: string): Promise<void> {
    await Promise.all([this.loadLedger(teamId, true), this.loadCharges(teamId, gameId, true)]);
  }

  private async loadLedger(teamId: string, silent: boolean): Promise<void> {
    try {
      if (!this.isMonthly()) {
        const ledger = await firstValueFrom(this.api.getLedger(teamId));
        this.balanceState.set(ledger.balanceCents);
        this.entriesState.set(ledger.entries);
        this.ledgerHasMoreState.set(false);
        return;
      }
      const ledger = await firstValueFrom(this.api.getLedger(teamId, { limit: 10, offset: 0 }));
      if (this.teamContext.activeTeamId() !== teamId) return;
      const entries = ledger.entries ?? [];
      this.balanceState.set(ledger.balanceCents);
      this.entriesState.set(entries);
      this.ledgerHasMoreState.set(ledger.hasMore ?? entries.length === 10);
    } catch {
      if (!silent) this.errorMessage.set('Não foi possível carregar o saldo e o extrato do caixa.');
    }
  }

  protected async loadMoreLedger(): Promise<void> {
    if (!this.isMonthly() || !this.ledgerHasMore() || this.ledgerLoadingMore()) return;
    const teamId = this.teamContext.activeTeamId();
    if (!teamId) return;
    const offset = this.entriesState().length;
    this.ledgerLoadingMoreState.set(true);
    try {
      const res = await firstValueFrom(this.api.getLedger(teamId, { limit: 10, offset }));
      if (this.teamContext.activeTeamId() !== teamId) return;
      const pageEntries = res.entries ?? [];
      const knownIds = new Set(this.entriesState().map((entry) => entry.id));
      const fresh = pageEntries.filter((entry) => {
        if (knownIds.has(entry.id)) return false;
        knownIds.add(entry.id);
        return true;
      });
      this.balanceState.set(res.balanceCents);
      this.entriesState.update((current) => [...current, ...fresh]);
      this.ledgerHasMoreState.set(res.hasMore ?? pageEntries.length === 10);
    } catch {
      this.errorMessage.set('Não foi possível carregar o saldo e o extrato do caixa.');
    } finally {
      this.ledgerLoadingMoreState.set(false);
    }
  }

  private async loadGames(teamId: string): Promise<void> {
    try {
      const games = await firstValueFrom(this.api.listGames(teamId));
      const sorted = [...games].sort((a, b) => a.startsAt.localeCompare(b.startsAt));
      this.gamesState.set(sorted);
      const firstId = sorted[0]?.id ?? null;
      this.selectedGameIdState.set(firstId);
      this.chargesState.set([]);
      if (firstId) await this.loadCharges(teamId, firstId, false);
    } catch {
      this.errorMessage.set('Não foi possível carregar os jogos do racha.');
    }
  }

  private async loadCharges(teamId: string, gameId: string, silent: boolean): Promise<void> {
    try {
      const response = await firstValueFrom(this.api.getCharges(teamId, gameId));
      this.chargesState.set(response.charges);
    } catch {
      if (!silent) this.errorMessage.set('Não foi possível carregar as cobranças deste jogo.');
    }
  }
}
