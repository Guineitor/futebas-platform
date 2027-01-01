import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { FormField, form, submit, validate } from '@angular/forms/signals';
import { LucideUserPlus } from '@lucide/angular';
import { firstValueFrom } from 'rxjs';
import { TeamContext } from '../../../core/team/team-context';
import { ChargeButton } from '../../rachas/charge-button/charge-button';
import { AvulsosApiService } from './avulsos-api.service';
import { GameAvulso } from './avulsos.model';

const BRL_FORMAT = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' });
const EMPTY_AVULSO = { name: '', isFirstTime: false };

function apiErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof HttpErrorResponse) {
    const body: unknown = err.error;
    if (typeof body === 'object' && body !== null && 'error' in body) {
      const inner = (body as { error?: unknown }).error;
      if (typeof inner === 'object' && inner !== null && 'message' in inner) {
        const message = (inner as { message?: unknown }).message;
        if (typeof message === 'string' && message.trim()) return message;
      }
    }
  }
  return fallback;
}

@Component({
  selector: 'app-jogo-avulsos',
  imports: [FormField, LucideUserPlus, ChargeButton],
  templateUrl: './jogo-avulsos.html',
  styleUrl: './jogo-avulsos.css',
  host: {
    '(document:keydown.escape)': 'onEscape()'
  }
})
export class JogoAvulsos {
  readonly gameId = input.required<string>();
  /** Data do jogo já formatada em dd/MM/yyyy, usada na mensagem de cobrança. */
  readonly referenceDate = input.required<string>();
  readonly hideAddButton = input<boolean>(false);

  protected readonly teamContext = inject(TeamContext);
  private readonly api = inject(AvulsosApiService);

  protected readonly isDaily = computed(
    () => this.teamContext.activeTeam()?.paymentFrequency === 'diaria'
  );
  protected readonly canManage = computed(() => {
    const role = this.teamContext.activeRole();
    return role === 'presidente' || role === 'tesoureira';
  });

  private readonly avulsosState = signal<GameAvulso[]>([]);
  private readonly loadingState = signal(false);
  private readonly loadErrorState = signal('');
  private readonly actionErrorState = signal('');
  private readonly settlingIdState = signal<string | null>(null);

  protected readonly avulsos = this.avulsosState.asReadonly();
  protected readonly loading = this.loadingState.asReadonly();
  protected readonly loadError = this.loadErrorState.asReadonly();
  protected readonly actionError = this.actionErrorState.asReadonly();
  protected readonly settlingId = this.settlingIdState.asReadonly();

  protected readonly modalOpen = signal(false);
  protected readonly creating = signal(false);
  protected readonly createError = signal('');
  protected readonly avulsoModel = signal({ ...EMPTY_AVULSO });
  protected readonly avulsoForm = form(this.avulsoModel, (path) => {
    validate(path.name, ({ value }) => {
      const length = value().trim().length;
      return length >= 2 && length <= 80
        ? null
        : { kind: 'nameLength', message: 'O nome deve ter entre 2 e 80 caracteres.' };
    });
  });

  private requestSeq = 0;

  constructor() {
    effect(() => {
      const teamId = this.teamContext.activeTeamId();
      const gameId = this.gameId();
      const daily = this.isDaily();
      untracked(() => {
        if (!daily && teamId && gameId) {
          void this.reload();
        } else {
          this.requestSeq++;
          this.avulsosState.set([]);
          this.loadErrorState.set('');
          this.loadingState.set(false);
        }
      });
    });
  }

  async reload(): Promise<boolean> {
    const seq = ++this.requestSeq;
    const teamId = this.teamContext.activeTeamId();
    const gameId = this.gameId();
    if (!teamId || !gameId || this.isDaily()) return false;

    this.loadingState.set(true);
    this.loadErrorState.set('');
    try {
      const list = await firstValueFrom(this.api.list(teamId, gameId));
      if (seq === this.requestSeq) this.avulsosState.set(list);
      return true;
    } catch {
      if (seq === this.requestSeq) {
        this.loadErrorState.set('Não foi possível carregar os avulsos. Tente novamente.');
      }
      return false;
    } finally {
      if (seq === this.requestSeq) this.loadingState.set(false);
    }
  }

  protected formatBRL(cents: number): string {
    return BRL_FORMAT.format(cents / 100).replace(/\u00A0/g, ' ');
  }

  public openModal(): void {
    this.avulsoModel.set({ ...EMPTY_AVULSO });
    this.createError.set('');
    this.modalOpen.set(true);
  }

  protected closeModal(): void {
    if (this.creating()) return;
    this.modalOpen.set(false);
    this.createError.set('');
  }

  protected onEscape(): void {
    if (this.modalOpen()) this.closeModal();
  }

  protected onCreateSubmit(event: Event): void {
    event.preventDefault();
    this.createError.set('');
    void submit(this.avulsoForm, {
      action: async (field) => {
        const teamId = this.teamContext.activeTeamId();
        const gameId = this.gameId();
        if (!teamId || !gameId || this.creating()) return undefined;
        const value = field().value();
        this.creating.set(true);
        try {
          await firstValueFrom(
            this.api.create(teamId, gameId, { name: value.name, isFirstTime: value.isFirstTime })
          );
          const reloaded = await this.reload();
          if (reloaded) {
            this.avulsoModel.set({ ...EMPTY_AVULSO });
            this.modalOpen.set(false);
          }
        } catch (err) {
          this.createError.set(apiErrorMessage(err, 'Não foi possível adicionar o avulso.'));
        } finally {
          this.creating.set(false);
        }
        return undefined;
      }
    });
  }

  protected async onSettle(avulsoId: string): Promise<void> {
    const teamId = this.teamContext.activeTeamId();
    if (!teamId || this.settlingIdState() !== null) return;
    this.settlingIdState.set(avulsoId);
    this.actionErrorState.set('');
    try {
      await firstValueFrom(this.api.settle(teamId, avulsoId));
      await this.reload();
    } catch (err) {
      await this.reload();
      this.actionErrorState.set(apiErrorMessage(err, 'Não foi possível dar baixa no avulso.'));
    } finally {
      this.settlingIdState.set(null);
    }
  }
}
