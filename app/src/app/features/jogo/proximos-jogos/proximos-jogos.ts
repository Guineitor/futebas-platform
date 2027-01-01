import { Component, computed, effect, inject, output, signal, untracked } from '@angular/core';
import { LucideCalendarCheck } from '@lucide/angular';
import { firstValueFrom } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';
import { TeamContext } from '../../../core/team/team-context';
import { buildDailyCards } from './jogos-schedule';
import { ProximosJogosApiService } from './proximos-jogos-api.service';
import { DailyCardModel, GameView, NextGameInfo } from './proximos-jogos.model';

const DATE_TIME_FORMAT = new Intl.DateTimeFormat('pt-BR', {
  dateStyle: 'short',
  timeStyle: 'short'
});

@Component({
  selector: 'app-proximos-jogos',
  imports: [LucideCalendarCheck],
  templateUrl: './proximos-jogos.html',
  styleUrl: './proximos-jogos.css'
})
export class ProximosJogos {
  readonly teamContext = inject(TeamContext);
  readonly nextGameChange = output<NextGameInfo | null>();

  private readonly api = inject(ProximosJogosApiService);
  private readonly auth = inject(AuthService);

  private readonly cardsState = signal<DailyCardModel[]>([]);
  private readonly loadingState = signal(false);
  private readonly loadErrorState = signal('');
  private readonly submittingIdState = signal<string | null>(null);

  protected readonly cards = this.cardsState.asReadonly();
  protected readonly loading = this.loadingState.asReadonly();
  protected readonly loadError = this.loadErrorState.asReadonly();
  protected readonly submittingId = this.submittingIdState.asReadonly();

  protected readonly isMonthly = computed(
    () => this.teamContext.activeTeam()?.paymentFrequency === 'mensal'
  );

  protected readonly canManage = computed(() => {
    const role = this.teamContext.activeRole();
    return role === 'presidente' || role === 'tesoureira';
  });

  protected readonly nextTargetGameId = computed(
    () => this.cards().find((card) => card.isPersisted && card.gameId !== null)?.gameId ?? null
  );

  private requestSeq = 0;
  private lastEmittedId: string | null | undefined = undefined;
  private lastScheduleKey: string | undefined = undefined;

  constructor() {
    effect(() => {
      const teamId = this.teamContext.activeTeamId();
      const team = this.teamContext.activeTeam();
      const scheduleKey = [
        teamId ?? '',
        team?.paymentFrequency ?? '',
        team?.weekday ?? '',
        team?.startTime ?? ''
      ].join('|');
      untracked(() => {
        if (scheduleKey === this.lastScheduleKey) return;
        this.lastScheduleKey = scheduleKey;
        this.cardsState.set([]);
        this.emitNext();
        void this.reload();
      });
    });
  }

  async reload(): Promise<void> {
    const seq = ++this.requestSeq;
    const teamId = this.teamContext.activeTeamId();
    this.loadErrorState.set('');

    if (!teamId) {
      this.cardsState.set([]);
      this.loadingState.set(false);
      this.emitNext();
      return;
    }

    this.loadingState.set(true);
    try {
      const team = this.teamContext.activeTeam();
      if (team?.paymentFrequency === 'mensal') {
        const res = await firstValueFrom(this.api.ensureNext(teamId));
        if (seq !== this.requestSeq) return;
        const games = res.games ?? [];
        this.cardsState.set(games.slice(0, 2).map((game) => this.cardFromGame(game)));
      } else {
        const games = await firstValueFrom(this.api.listUpcoming(teamId));
        if (seq !== this.requestSeq) return;
        this.cardsState.set(
          buildDailyCards(games, team?.weekday ?? '', team?.startTime ?? '', new Date())
        );
      }
      this.emitNext();
    } catch {
      if (seq !== this.requestSeq) return;
      this.cardsState.set([]);
      this.loadErrorState.set('Não foi possível carregar os próximos jogos. Tente novamente.');
      this.emitNext();
    } finally {
      if (seq === this.requestSeq) {
        this.loadingState.set(false);
      }
    }
  }

  protected trackKey(card: DailyCardModel): string {
    return card.gameId ?? card.startsAt;
  }

  protected formatDateTime(iso: string): string {
    const date = new Date(iso);
    return Number.isFinite(date.getTime()) ? DATE_TIME_FORMAT.format(date) : '';
  }

  protected venueLabel(card: DailyCardModel): string {
    return card.venueName || this.teamContext.activeTeam()?.venueName || 'Local a definir';
  }

  protected isNextTarget(card: DailyCardModel): boolean {
    return card.isPersisted && card.gameId !== null && card.gameId === this.nextTargetGameId();
  }

  protected currentListClosed(card: DailyCardModel): boolean {
    const closesTime = new Date(card.closesAt).getTime();
    return card.listClosed || !Number.isFinite(closesTime) || closesTime <= Date.now();
  }

  protected isOwnConfirmed(card: DailyCardModel): boolean {
    const userId = this.auth.user()?.id;
    if (!userId) return false;
    return card.confirmed.some((person) => person.userId === userId);
  }

  protected confirmProjectedDate(card: DailyCardModel): void {
    const teamId = this.teamContext.activeTeamId();
    if (!teamId || this.submittingIdState() !== null || card.isPersisted) return;
    void this.runAction(card.startsAt, async () => {
      await firstValueFrom(this.api.confirmDate(teamId, card.startsAt));
    }, 'Não foi possível confirmar a data do jogo. Tente novamente.');
  }

  protected sendOwnRsvp(card: DailyCardModel, status: 'confirmed' | 'declined'): void {
    const teamId = this.teamContext.activeTeamId();
    const gameId = card.gameId;
    if (!teamId || !gameId || this.submittingIdState() !== null) return;
    if (status === 'confirmed' && this.currentListClosed(card)) return;
    void this.runAction(gameId, async () => {
      await firstValueFrom(this.api.sendRsvp(teamId, gameId, status));
    }, 'Não foi possível salvar sua presença. Tente novamente.');
  }

  private async runAction(
    key: string,
    action: () => Promise<void>,
    errorMessage: string
  ): Promise<void> {
    this.submittingIdState.set(key);
    this.loadErrorState.set('');
    try {
      await action();
      await this.reload();
    } catch {
      this.loadErrorState.set(errorMessage);
    } finally {
      this.submittingIdState.set(null);
    }
  }

  private cardFromGame(game: GameView): DailyCardModel {
    return {
      gameId: game.id,
      isPersisted: true,
      startsAt: game.startsAt,
      closesAt: game.closesAt,
      venueName: game.venueName,
      rentAmountCents: game.rentAmountCents,
      listClosed: game.listClosed,
      confirmedCount: game.confirmedCount,
      confirmed: game.confirmed ?? []
    };
  }

  // Regra fixa (B4/B5): emite o jogo persistido mais próximo exibido (cards().find(isPersisted))
  // ou null quando não há jogo persistido; deduplica por último ID emitido para não repetir output.
  private emitNext(): void {
    const nextCard = this.cards().find((card) => this.isNextTarget(card));
    const next: NextGameInfo | null =
      nextCard && nextCard.gameId !== null
        ? {
            id: nextCard.gameId,
            startsAt: nextCard.startsAt,
            closesAt: nextCard.closesAt,
            venueName: nextCard.venueName,
            rentAmountCents: nextCard.rentAmountCents,
            listClosed: nextCard.listClosed,
            confirmedCount: nextCard.confirmedCount
          }
        : null;
    const nextId = next?.id ?? null;
    if (nextId !== this.lastEmittedId) {
      this.lastEmittedId = nextId;
      this.nextGameChange.emit(next);
    }
  }
}
