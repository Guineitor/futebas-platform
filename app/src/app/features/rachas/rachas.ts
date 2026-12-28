import { HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { FormField, form, minLength, required, submit } from '@angular/forms/signals';
import { LucideCopy, LucideUsers } from '@lucide/angular';
import { firstValueFrom } from 'rxjs';
import { TeamApiService } from '../../core/team/team-api.service';
import { TeamContext } from '../../core/team/team-context';
import { Member, Role, Team, TeamKind } from '../../core/team/team.model';
import { CreateRachaForm } from './create-racha-form/create-racha-form';

export { parseRentAmountToCents } from './create-racha-form/create-racha-form';

function apiErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof HttpErrorResponse && typeof err.error === 'object' && err.error !== null) {
    const outer = err.error as { error?: unknown };
    if (typeof outer.error === 'object' && outer.error !== null) {
      const inner = outer.error as { message?: unknown };
      if (typeof inner.message === 'string' && inner.message.trim()) return inner.message;
    }
  }
  return fallback;
}

@Component({
  selector: 'app-rachas',
  imports: [FormField, LucideCopy, LucideUsers, CreateRachaForm],
  templateUrl: './rachas.html',
  styleUrl: './rachas.css'
})
export class Rachas implements OnInit {
  protected readonly teamContext = inject(TeamContext);
  private readonly api = inject(TeamApiService);

  protected readonly membersState = signal<Member[]>([]);
  protected readonly membersLoading = signal(false);
  protected readonly membersError = signal('');
  protected readonly joinError = signal('');
  protected readonly successMessage = signal('');
  protected readonly joining = signal(false);
  protected readonly copyFeedback = signal('');
  protected readonly copyFallback = signal(false);

  protected readonly members = this.membersState.asReadonly();
  private membersRequestId = 0;

  protected readonly joinModel = signal({ inviteCode: '' });
  protected readonly joinForm = form(this.joinModel, (path) => {
    required(path.inviteCode, { message: 'Informe o código de convite.' });
    minLength(path.inviteCode, 4, { message: 'O código de convite tem pelo menos 4 caracteres.' });
  });

  ngOnInit(): void {
    void this.loadInitialData();
  }

  protected roleLabel(role: Role): string {
    const labels: Record<Role, string> = {
      presidente: 'Presidente',
      tesoureira: 'Tesoureira',
      membro: 'Membro'
    };
    return labels[role];
  }

  protected kindLabel(kind: TeamKind): string {
    return kind === 'racha_ancora' ? 'Racha âncora' : 'Coletivo';
  }

  protected scheduleLabel(team: Team): string {
    return [team.weekday, team.startTime, team.venueName].filter((part) => part.length > 0).join(' · ');
  }

  protected selectTeam(teamId: string): void {
    this.teamContext.selectTeam(teamId);
    this.copyFeedback.set('');
    this.copyFallback.set(false);
    void this.loadMembers(teamId);
  }

  protected reload(): void {
    void this.loadInitialData(true);
  }

  protected async onRachaCreated(team: Team): Promise<void> {
    this.successMessage.set('Racha "' + team.name + '" criado com sucesso.');
    await this.loadMembers(team.id);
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
          await this.loadMembers(team.id);
        } catch (err) {
          this.joinError.set(apiErrorMessage(err, 'Código de convite inválido ou não encontrado.'));
        } finally {
          this.joining.set(false);
        }
        return undefined;
      }
    });
  }

  protected async copyInviteCode(): Promise<void> {
    const active = this.teamContext.activeTeam();
    if (!active) return;
    this.copyFallback.set(false);
    this.copyFeedback.set('');
    try {
      if (!navigator.clipboard?.writeText) throw new Error('Clipboard indisponível');
      await navigator.clipboard.writeText(active.inviteCode);
      this.copyFeedback.set('Código copiado');
    } catch {
      this.copyFallback.set(true);
      this.selectInviteCodeText();
    }
  }

  private async loadInitialData(force = false): Promise<void> {
    if (force || !this.teamContext.loaded()) {
      await this.teamContext.loadTeams();
    }
    const activeId = this.teamContext.activeTeamId();
    if (activeId && this.teamContext.activeTeam()) {
      await this.loadMembers(activeId);
    }
  }

  private async loadMembers(teamId: string): Promise<void> {
    const requestId = ++this.membersRequestId;
    this.membersLoading.set(true);
    this.membersError.set('');
    try {
      const members = await firstValueFrom(this.api.listMembers(teamId));
      if (requestId === this.membersRequestId) this.membersState.set(members);
    } catch (err) {
      if (requestId === this.membersRequestId) {
        this.membersState.set([]);
        this.membersError.set(apiErrorMessage(err, 'Não foi possível carregar os membros deste racha.'));
      }
    } finally {
      if (requestId === this.membersRequestId) this.membersLoading.set(false);
    }
  }

  private selectInviteCodeText(): void {
    const element = document.getElementById('invite-code-value');
    const selection = globalThis.getSelection?.();
    if (!element || !selection || typeof document.createRange !== 'function') return;
    const range = document.createRange();
    range.selectNodeContents(element);
    selection.removeAllRanges();
    selection.addRange(range);
  }
}
