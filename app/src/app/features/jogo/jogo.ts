import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, signal, viewChild } from '@angular/core';
import { FormField, form, maxLength, minLength, required, submit, validate } from '@angular/forms/signals';
import { LucideUserPlus } from '@lucide/angular';
import { firstValueFrom } from 'rxjs';
import { TeamContext } from '../../core/team/team-context';
import { JogoApiService } from './jogo-api.service';
import { JogoAvulsos } from './avulsos/jogo-avulsos';
import { CreateGameRequest, Game, RsvpRequest } from './jogo.model';
import { ProximosJogos } from './proximos-jogos/proximos-jogos';
import { SortearTimes } from './sortear-times/sortear-times';

interface CreateGameFormModel {
  startsAt: string;
  venueName: string;
  rentAmount: string;
}

interface GuestFormModel {
  guestName: string;
  isFirstTime: boolean;
}

const DATE_ONLY_FORMAT = new Intl.DateTimeFormat('pt-BR', {
  day: '2-digit',
  month: '2-digit',
  year: 'numeric'
});

export function parseRentAmountToCents(value: string): number | null {
  const raw = value.trim();
  if (!raw) return null;
  const thousandsOnly = /^\d{1,3}(\.\d{3})+$/.test(raw);
  const normalized = raw.includes(',')
    ? raw.replace(/\./g, '').replace(',', '.')
    : thousandsOnly
      ? raw.replace(/\./g, '')
      : raw;
  const amount = Number(normalized);
  return Number.isFinite(amount) && amount >= 0 ? Math.round(amount * 100) : null;
}

export function formatBRL(cents: number): string {
  return new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })
    .format(cents / 100)
    .replace(/\u00A0/g, ' ');
}

function formatWeekdayLabel(value: string): string {
  const trimmed = value.trim();
  return trimmed ? trimmed.charAt(0).toUpperCase() + trimmed.slice(1) : '';
}

function isFutureDate(value: string): boolean {
  const time = new Date(value).getTime();
  return Boolean(value) && Number.isFinite(time) && time > Date.now();
}

function isListClosedError(err: unknown): boolean {
  if (!(err instanceof HttpErrorResponse) || err.status !== 409) return false;
  const body: unknown = err.error;
  if (typeof body !== 'object' || body === null || !('error' in body)) return false;
  const inner = (body as { error?: unknown }).error;
  return (
    typeof inner === 'object' &&
    inner !== null &&
    (inner as { code?: unknown }).code === 'LIST_CLOSED'
  );
}

@Component({
  selector: 'app-jogo',
  imports: [FormField, LucideUserPlus, ProximosJogos, SortearTimes, JogoAvulsos],
  templateUrl: './jogo.html',
  styleUrl: './jogo.css'
})
export class Jogo {
  protected readonly teamContext = inject(TeamContext);
  private readonly api = inject(JogoApiService);
  private readonly proximosJogos = viewChild(ProximosJogos);
  private readonly avulsosPanel = viewChild(JogoAvulsos);

  protected readonly nextPersistedGame = signal<{ id: string; startsAt: string } | null>(null);
  protected readonly isMonthly = computed(
    () => this.teamContext.activeTeam()?.paymentFrequency === 'mensal'
  );

  protected readonly fixedWeekdaysLabel = computed<string | null>(() => {
    const team = this.teamContext.activeTeam();
    if (!team || team.paymentFrequency !== 'mensal') return null;
    if (team.weekdays && team.weekdays.length > 0) {
      const labels = team.weekdays.map(formatWeekdayLabel).filter(Boolean);
      return labels.length > 0 ? labels.join(', ') : null;
    }
    const fallback = team.weekday ? formatWeekdayLabel(team.weekday) : '';
    return fallback || null;
  });

  protected readonly hasMultipleFixedDays = computed(
    () => (this.teamContext.activeTeam()?.weekdays?.length ?? 0) > 1
  );

  protected readonly showCreateForm = signal(false);
  protected readonly creating = signal(false);
  protected readonly createError = signal('');
  protected readonly rsvpSubmitting = signal(false);
  protected readonly rsvpError = signal('');

  protected readonly createModel = signal<CreateGameFormModel>(this.emptyCreateModel());
  protected readonly createForm = form(this.createModel, (path) => {
    validate(path.startsAt, ({ value }) =>
      isFutureDate(value())
        ? null
        : { kind: 'futureDate', message: 'Escolha uma data e horário válidos e no futuro.' }
    );
    required(path.venueName, { message: 'Informe o nome da quadra ou local.' });
    maxLength(path.venueName, 120, { message: 'Use no máximo 120 caracteres no local.' });
    validate(path.rentAmount, ({ value }) =>
      parseRentAmountToCents(value()) === null
        ? { kind: 'rentAmount', message: 'Informe um aluguel válido (R$ 0,00 ou mais).' }
        : null
    );
  });

  protected readonly guestModel = signal<GuestFormModel>({ guestName: '', isFirstTime: false });
  protected readonly guestForm = form(this.guestModel, (path) => {
    required(path.guestName, { message: 'Informe o nome da convidada.' });
    minLength(path.guestName, 2, { message: 'O nome precisa ter pelo menos 2 caracteres.' });
    maxLength(path.guestName, 80, { message: 'Use no máximo 80 caracteres no nome.' });
    validate(path.guestName, (ctx) =>
      ctx.value().trim().length < 2 ? { kind: 'trimMinLength', message: 'Informe o nome da convidada (mínimo 2 letras).' } : null
    );
  });

  protected onNextGameChange(game: { id: string; startsAt: string } | null): void {
    this.nextPersistedGame.set(game ? { id: game.id, startsAt: game.startsAt } : null);
  }

  protected openNextAvulsoModal(): void {
    this.avulsosPanel()?.openModal();
  }

  protected formatDateOnlyBr(iso: string): string {
    const date = new Date(iso);
    return Number.isFinite(date.getTime()) ? DATE_ONLY_FORMAT.format(date) : '';
  }

  protected formatBRL(cents: number): string {
    return formatBRL(cents);
  }

  protected openCreateForm(): void {
    this.createModel.set(this.emptyCreateModel());
    this.createError.set('');
    this.showCreateForm.set(true);
  }

  protected closeCreateForm(): void {
    this.showCreateForm.set(false);
  }

  protected onCreateSubmit(event: Event): void {
    event.preventDefault();
    this.createError.set('');
    void submit(this.createForm, {
      action: async (field) => {
        const teamId = this.teamContext.activeTeamId();
        if (!teamId) return undefined;
        const value = field().value();
        const body: CreateGameRequest = {
          startsAt: new Date(value.startsAt).toISOString(),
          venueName: value.venueName.trim(),
          rentAmountCents: parseRentAmountToCents(value.rentAmount) ?? 0
        };
        this.creating.set(true);
        try {
          await firstValueFrom(this.api.createGame(teamId, body));
          this.createModel.set(this.emptyCreateModel());
          this.showCreateForm.set(false);
          await this.proximosJogos()?.reload();
        } catch {
          this.createError.set('Não foi possível criar o jogo. Tente novamente.');
        } finally {
          this.creating.set(false);
        }
        return undefined;
      }
    });
  }

  protected onAddGuestSubmit(event: Event): void {
    event.preventDefault();
    this.rsvpError.set('');
    void submit(this.guestForm, {
      action: async (field) => {
        const value = field().value();
        const ok = await this.runGuestRsvp({
          status: 'confirmed',
          guestName: value.guestName.trim(),
          isFirstTime: value.isFirstTime
        });
        if (ok) this.guestModel.set({ guestName: '', isFirstTime: false });
        return undefined;
      }
    });
  }

  private async runGuestRsvp(body: RsvpRequest): Promise<boolean> {
    const next = this.nextPersistedGame();
    const teamId = this.teamContext.activeTeamId();
    if (!next || !teamId || this.rsvpSubmitting()) return false;
    this.rsvpSubmitting.set(true);
    this.rsvpError.set('');
    try {
      await firstValueFrom(this.api.sendRsvp(teamId, next.id, body));
      await this.proximosJogos()?.reload();
      return true;
    } catch (err) {
      await this.proximosJogos()?.reload();
      this.rsvpError.set(
        isListClosedError(err)
          ? this.teamContext.activeTeam()?.paymentFrequency === 'mensal'
            ? 'A lista de presença está fechada desde o horário de início do jogo. Não foi possível adicionar a convidada agora.'
            : 'A lista fechou 48 horas antes do início do jogo. Não foi possível adicionar a convidada agora.'
          : 'Não foi possível adicionar a convidada. Verifique a conexão e tente novamente.'
      );
      return false;
    } finally {
      this.rsvpSubmitting.set(false);
    }
  }

  private emptyCreateModel(): CreateGameFormModel {
    return {
      startsAt: '',
      venueName: this.teamContext.activeTeam()?.venueName ?? '',
      rentAmount: '200,00'
    };
  }
}
