import { Component, computed, inject, input, linkedSignal, output, resource, signal } from '@angular/core';
import { FormField, form, required, submit, validate } from '@angular/forms/signals';
import { HttpErrorResponse } from '@angular/common/http';
import { LucideUserPlus } from '@lucide/angular';
import { firstValueFrom } from 'rxjs';
import type { Team, TeamKind } from '../../../core/team/team.model';
import { buildExternalInviteMessage, buildInviteWhatsappUrl } from './invite-message';
import { TeamConfigPanel } from '../team-config/team-config';
import { RachaDetailApiService } from './racha-detail-api.service';
import type { BallHolder, SetBallHolderRequest } from './racha-detail.model';

export function formatTeamKind(kind: TeamKind): string {
  return kind === 'racha_ancora' ? 'Racha âncora' : 'Coletivo';
}

export function formatWeekday(weekday: string): string {
  const trimmed = weekday.trim();
  return trimmed ? trimmed.charAt(0).toLocaleUpperCase('pt-BR') + trimmed.slice(1) : 'A definir';
}

export function formatBrl(cents: number): string {
  return new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(cents / 100);
}

export function formatBRL(cents: number): string {
  return formatBrl(cents).replace(/\u00a0/g, ' ');
}

export function modalityLabel(modality?: string): string {
  const labels: Record<string, string> = {
    society: 'Society',
    futsal: 'Futsal',
    varzea: 'Várzea',
    outros: 'Outros',
  };
  return (modality && labels[modality]) || 'Society';
}

function responseBallHolder(response: unknown): BallHolder | null {
  if (typeof response !== 'object' || response === null) return null;
  if ('kind' in response && 'id' in response && 'name' in response) {
    const candidate = response as Partial<BallHolder>;
    if (
      (candidate.kind === 'member' || candidate.kind === 'external') &&
      typeof candidate.id === 'string' &&
      typeof candidate.name === 'string'
    ) {
      return { kind: candidate.kind, id: candidate.id, name: candidate.name };
    }
  }
  if ('ballHolder' in response) {
    const nested = (response as { ballHolder?: BallHolder | null }).ballHolder;
    return nested ?? null;
  }
  return null;
}

@Component({
  selector: 'app-racha-detail',
  imports: [FormField, LucideUserPlus, TeamConfigPanel],
  templateUrl: './racha-detail.html',
  styleUrl: './racha-detail.css',
})
export class RachaDetail {
  private readonly api = inject(RachaDetailApiService);

  readonly team = input.required<Team>();
  readonly canEditBall = input<boolean>(false);
  readonly externalsChanged = output<void>();

  readonly expanded = signal(false);

  private readonly membersResource = resource({
    params: () => this.team().id || undefined,
    loader: async ({ params }) => {
      if (!params) return { teamId: '', items: [] };
      const items = await firstValueFrom(this.api.listMembers(params));
      return { teamId: params, items };
    },
  });

  private readonly externalsResource = resource({
    params: () => this.team().id || undefined,
    loader: async ({ params }) => {
      if (!params) return { teamId: '', items: [] };
      const items = await firstValueFrom(this.api.listExternals(params));
      return { teamId: params, items };
    },
  });

  readonly members = computed(() => {
    const value = this.membersResource.value();
    return value && value.teamId === this.team().id ? value.items : [];
  });

  readonly externals = computed(() => {
    const value = this.externalsResource.value();
    const items = value && value.teamId === this.team().id ? value.items : [];
    return items.filter((external) => external.active);
  });

  private readonly ballOverride = signal<{ forTeamId: string; value: BallHolder | null } | null>(null);
  readonly currentBallHolder = computed<BallHolder | null>(() => {
    const override = this.ballOverride();
    if (override && override.forTeamId === this.team().id) return override.value;
    return (this.team() as Team & { ballHolder?: BallHolder | null }).ballHolder ?? null;
  });
  readonly ballHolderName = computed(() => this.currentBallHolder()?.name || 'Ninguém definido');

  readonly ballModel = linkedSignal({
    source: () => this.currentBallHolder(),
    computation: (holder) => ({ selection: holder ? `${holder.kind}:${holder.id}` : '' }),
  });
  readonly ballForm = form(this.ballModel);

  readonly externalModel = linkedSignal({
    source: () => this.team().id,
    computation: () => ({ nickname: '' }),
  });
  readonly externalForm = form(this.externalModel, (path) => {
    required(path.nickname, { message: 'Informe o nome ou apelido.' });
    validate(path.nickname, ({ value }) => {
      const length = value().trim().length;
      if (length > 0 && (length < 2 || length > 80)) {
        return { kind: 'trimLength', message: 'Use entre 2 e 80 caracteres sem contar espaços externos.' };
      }
      return null;
    });
  });

  readonly savingBall = signal(false);
  readonly savingExternal = signal(false);
  readonly removingExternalId = signal<string | null>(null);

  readonly ballError = linkedSignal({
    source: () => this.team().id,
    computation: () => '',
  });
  readonly ballFeedback = linkedSignal({
    source: () => this.team().id,
    computation: () => '',
  });
  readonly externalError = linkedSignal({
    source: () => this.team().id,
    computation: () => '',
  });

  readonly teamKindLabel = computed(() => formatTeamKind(this.team().kind));
  readonly weekdayLabel = computed(() => formatWeekday(this.team().weekday));
  readonly rentLabel = computed(() => formatBrl(this.team().rentAmountCents));
  readonly paymentFrequency = computed(() => this.team().paymentFrequency ?? 'diaria');
  readonly isMonthly = computed(() => this.paymentFrequency() === 'mensal');
  readonly showDueDay = computed(
    () => this.isMonthly() && this.team().paymentDueDay !== null && this.team().paymentDueDay !== undefined,
  );
  readonly modalityLabel = modalityLabel;
  readonly formatBRL = formatBRL;
  readonly weekdaysLabel = computed(() => {
    const current = this.team();
    const days = current.weekdays?.length ? current.weekdays : current.weekday ? [current.weekday] : [];
    return days.map(formatWeekday).join(', ');
  });

  toggleDetail(): void {
    this.expanded.update((value) => !value);
  }

  async saveBall(event?: Event): Promise<void> {
    event?.preventDefault();
    const teamId = this.team().id;
    if (!this.canEditBall() || !teamId || this.savingBall()) return;

    await submit(this.ballForm, {
      action: async () => {
        this.savingBall.set(true);
        this.ballError.set('');
        this.ballFeedback.set('');
        try {
          const body = this.buildBallBody(this.ballModel().selection);
          const response = await firstValueFrom(this.api.setBallHolder(teamId, body));
          this.ballOverride.set({ forTeamId: teamId, value: responseBallHolder(response) });
          this.ballFeedback.set('Responsável pela bola atualizado');
        } catch {
          this.ballError.set('Não foi possível atualizar quem está com a bola. Tente novamente.');
        } finally {
          this.savingBall.set(false);
        }
        return undefined;
      },
    });
  }

  async addExternal(event?: Event): Promise<void> {
    event?.preventDefault();
    const teamId = this.team().id;
    if (!teamId || this.savingExternal()) return;

    await submit(this.externalForm, {
      action: async () => {
        const nickname = this.externalModel().nickname.trim();
        if (nickname.length < 2 || nickname.length > 80) {
          this.externalError.set('O apelido deve ter entre 2 e 80 caracteres.');
          return undefined;
        }

        this.savingExternal.set(true);
        this.externalError.set('');
        try {
          await firstValueFrom(this.api.addExternal(teamId, nickname));
          this.externalForm().reset({ nickname: '' });
          this.externalsResource.reload();
          this.externalsChanged.emit();
        } catch (error) {
          this.externalError.set(
            error instanceof HttpErrorResponse && error.status === 409
              ? 'Já existe uma pessoa sem conta com esse apelido.'
              : 'Não foi possível adicionar a pessoa sem conta. Tente novamente.',
          );
        } finally {
          this.savingExternal.set(false);
        }
        return undefined;
      },
    });
  }

  async removeExternal(externalId: string): Promise<void> {
    const teamId = this.team().id;
    if (!teamId || this.removingExternalId()) return;

    this.removingExternalId.set(externalId);
    this.externalError.set('');
    try {
      await firstValueFrom(this.api.removeExternal(teamId, externalId));
      this.externalsResource.reload();
      this.externalsChanged.emit();
    } catch {
      this.externalError.set('Não foi possível remover a pessoa sem conta. Tente novamente.');
    } finally {
      this.removingExternalId.set(null);
    }
  }

  onBallSelectionChange(event: Event): void {
    const select = event.target as HTMLSelectElement | null;
    if (select) this.ballModel.set({ selection: select.value });
  }

  inviteExternal(nickname: string): void {
    const team = this.team();
    const baseUrl = globalThis.location?.origin || '';
    const message = buildExternalInviteMessage({
      teamName: team.name,
      inviteCode: team.inviteCode,
      baseUrl,
    });
    globalThis.open(buildInviteWhatsappUrl(message), '_blank', 'noopener');
  }

  private buildBallBody(selection: string): SetBallHolderRequest {
    if (selection.startsWith('member:') && selection.length > 'member:'.length) {
      return { userId: selection.slice('member:'.length), externalId: null };
    }
    if (selection.startsWith('external:') && selection.length > 'external:'.length) {
      return { userId: null, externalId: selection.slice('external:'.length) };
    }
    return { userId: null, externalId: null };
  }
}
