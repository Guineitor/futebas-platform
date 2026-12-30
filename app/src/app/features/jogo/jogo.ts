import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, resource, signal } from '@angular/core';
import { FormField, form, maxLength, minLength, required, submit, validate } from '@angular/forms/signals';
import { LucideCalendar, LucideMapPin, LucideUsers } from '@lucide/angular';
import { firstValueFrom } from 'rxjs';
import { TeamContext } from '../../core/team/team-context';
import { JogoApiService } from './jogo-api.service';
import { CreateGameRequest, Game, RsvpRequest, RsvpStatus } from './jogo.model';

interface CreateGameFormModel {
  startsAt: string;
  venueName: string;
  rentAmount: string;
}

interface GuestFormModel {
  guestName: string;
  isFirstTime: boolean;
}

const DATE_TIME_FORMAT = new Intl.DateTimeFormat('pt-BR', {
  dateStyle: 'short',
  timeStyle: 'short',
  timeZone: 'America/Bahia'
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

function isFutureDate(value: string): boolean {
  const time = new Date(value).getTime();
  return Boolean(value) && Number.isFinite(time) && time > Date.now();
}

@Component({
  selector: 'app-jogo',
  imports: [FormField, LucideCalendar, LucideMapPin, LucideUsers],
  templateUrl: './jogo.html',
  styleUrl: './jogo.css'
})
export class Jogo {
  protected readonly teamContext = inject(TeamContext);
  private readonly api = inject(JogoApiService);

  protected readonly gamesResource = resource({
    params: () => this.teamContext.activeTeamId() ?? undefined,
    loader: ({ params: teamId }) =>
      teamId ? firstValueFrom(this.api.listUpcoming(teamId)) : Promise.resolve([])
  });

  protected readonly games = computed<Game[]>(() => {
    const status = this.gamesResource.status();
    return status === 'resolved' || status === 'local' ? (this.gamesResource.value() ?? []) : [];
  });
  protected readonly game = computed<Game | null>(() => this.games()[0] ?? null);
  protected readonly isMonthly = computed(
    () => this.teamContext.activeTeam()?.paymentFrequency === 'mensal'
  );
  protected readonly goalMessage = computed(() => {
    const count = this.game()?.confirmedCount ?? 0;
    return count < 8 ? `Faltam ${8 - count} para 8 confirmadas` : 'Meta mínima batida';
  });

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

  protected readonly presenceModel = signal({ isFirstTime: false });
  protected readonly presenceForm = form(this.presenceModel);

  protected readonly guestModel = signal<GuestFormModel>({ guestName: '', isFirstTime: false });
  protected readonly guestForm = form(this.guestModel, (path) => {
    required(path.guestName, { message: 'Informe o nome da convidada.' });
    minLength(path.guestName, 2, { message: 'O nome precisa ter pelo menos 2 caracteres.' });
    maxLength(path.guestName, 80, { message: 'Use no máximo 80 caracteres no nome.' });
  });

  protected formatDate(iso: string): string {
    return DATE_TIME_FORMAT.format(new Date(iso));
  }

  protected formatBRL(cents: number): string {
    return formatBRL(cents);
  }

  protected reloadGames(): void {
    this.gamesResource.reload();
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
          const created = await firstValueFrom(this.api.createGame(teamId, body));
          this.applyUpdatedGame(created);
          this.createModel.set(this.emptyCreateModel());
          this.showCreateForm.set(false);
        } catch {
          this.createError.set('Não foi possível criar o jogo. Tente novamente.');
        } finally {
          this.creating.set(false);
        }
        return undefined;
      }
    });
  }

  protected sendOwnRsvp(status: RsvpStatus): void {
    const current = this.game();
    if (!current || this.rsvpSubmitting() || (status === 'confirmed' && current.listClosed)) return;
    const body: RsvpRequest = { status, isFirstTime: this.presenceModel().isFirstTime };
    void this.runRsvp(body);
  }

  protected onAddGuestSubmit(event: Event): void {
    event.preventDefault();
    this.rsvpError.set('');
    void submit(this.guestForm, {
      action: async (field) => {
        const value = field().value();
        const ok = await this.runRsvp({
          status: 'confirmed',
          guestName: value.guestName.trim(),
          isFirstTime: value.isFirstTime
        });
        if (ok) this.guestModel.set({ guestName: '', isFirstTime: false });
        return undefined;
      }
    });
  }

  private async runRsvp(body: RsvpRequest): Promise<boolean> {
    const current = this.game();
    const teamId = this.teamContext.activeTeamId();
    if (!current || !teamId || this.rsvpSubmitting()) return false;
    if (body.status === 'confirmed' && current.listClosed) return false;
    this.rsvpSubmitting.set(true);
    this.rsvpError.set('');
    try {
      const updated = await firstValueFrom(this.api.sendRsvp(teamId, current.id, body));
      this.applyUpdatedGame(updated);
      return true;
    } catch (err) {
      await this.handleRsvpError(err, teamId, current.id);
      return false;
    } finally {
      this.rsvpSubmitting.set(false);
    }
  }

  private async handleRsvpError(err: unknown, teamId: string, gameId: string): Promise<void> {
    if (isListClosedError(err)) {
      try {
        const fresh = await firstValueFrom(this.api.getGame(teamId, gameId));
        this.applyUpdatedGame(fresh);
      } catch {
        // Mantém os dados já confirmados pelo servidor se a recarga também falhar.
      }
      this.rsvpError.set(
        'A lista fechou 48 horas antes do início. Não foi possível confirmar agora, mas você ainda pode marcar "Não vou".'
      );
      return;
    }
    this.rsvpError.set('Não foi possível salvar sua presença. Verifique a conexão e tente novamente.');
  }

  private applyUpdatedGame(updated: Game): void {
    this.gamesResource.update((list) => [
      updated,
      ...(list ?? []).filter((item) => item.id !== updated.id)
    ]);
  }

  private emptyCreateModel(): CreateGameFormModel {
    return {
      startsAt: '',
      venueName: this.teamContext.activeTeam()?.venueName ?? '',
      rentAmount: '200,00'
    };
  }
}
