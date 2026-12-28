import { HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { FormField, form, maxLength, minLength, required, submit, validate } from '@angular/forms/signals';
import { LucideCopy, LucideUsers } from '@lucide/angular';
import { firstValueFrom } from 'rxjs';
import { TeamApiService } from '../../core/team/team-api.service';
import { TeamContext } from '../../core/team/team-context';
import { CreateTeamRequest, Member, Role, Team, TeamKind } from '../../core/team/team.model';

interface CreateRachaFormModel {
  name: string;
  kind: TeamKind;
  weekday: string;
  startTime: string;
  venueName: string;
  rentAmount: string;
  welcomeText: string;
}

const INITIAL_CREATE_MODEL: CreateRachaFormModel = {
  name: '',
  kind: 'racha_ancora',
  weekday: '',
  startTime: '',
  venueName: '',
  rentAmount: '0,00',
  welcomeText: ''
};

export function parseRentAmountToCents(value: string): number | null {
  const raw = value.trim();
  if (!raw) return null;
  const thousandsOnly = /^\d{1,3}(\.\d{3})+$/.test(raw);
  const normalized = raw.includes(',')
    ? raw.replace(/\./g, '').replace(',', '.')
    : thousandsOnly ? raw.replace(/\./g, '') : raw;
  const amount = Number(normalized);
  return Number.isFinite(amount) && amount >= 0 ? Math.round(amount * 100) : null;
}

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
  imports: [FormField, LucideCopy, LucideUsers],
  templateUrl: './rachas.html',
  styleUrl: './rachas.css'
})
export class Rachas implements OnInit {
  protected readonly teamContext = inject(TeamContext);
  private readonly api = inject(TeamApiService);

  protected readonly membersState = signal<Member[]>([]);
  protected readonly membersLoading = signal(false);
  protected readonly membersError = signal('');
  protected readonly createError = signal('');
  protected readonly joinError = signal('');
  protected readonly successMessage = signal('');
  protected readonly creating = signal(false);
  protected readonly joining = signal(false);
  protected readonly copyFeedback = signal('');
  protected readonly copyFallback = signal(false);

  protected readonly members = this.membersState.asReadonly();
  private membersRequestId = 0;

  protected readonly createModel = signal<CreateRachaFormModel>({ ...INITIAL_CREATE_MODEL });
  protected readonly createForm = form(this.createModel, (path) => {
    required(path.name, { message: 'Informe o nome do racha.' });
    minLength(path.name, 2, { message: 'Use pelo menos 2 caracteres no nome.' });
    maxLength(path.name, 80, { message: 'Use no máximo 80 caracteres no nome.' });
    required(path.kind);
    maxLength(path.weekday, 20);
    maxLength(path.startTime, 10);
    maxLength(path.venueName, 120);
    maxLength(path.welcomeText, 500);
    validate(path.rentAmount, ({ value }) =>
      parseRentAmountToCents(value()) === null
        ? { kind: 'rentAmount', message: 'Informe um valor de aluguel válido (R$ 0,00 ou mais).' }
        : null
    );
  });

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

  protected onCreateSubmit(event: Event): void {
    event.preventDefault();
    this.createError.set('');
    this.successMessage.set('');
    void submit(this.createForm, {
      action: async (field) => {
        const value = field().value();
        const rentAmountCents = parseRentAmountToCents(value.rentAmount) ?? 0;
        this.creating.set(true);
        try {
          const body: CreateTeamRequest = {
            name: value.name.trim(),
            kind: value.kind,
            rentAmountCents,
            weekday: value.weekday.trim(),
            startTime: value.startTime.trim(),
            venueName: value.venueName.trim(),
            welcomeText: value.welcomeText.trim()
          };
          const team = await firstValueFrom(this.api.createTeam(body));
          this.teamContext.addTeam(team);
          this.createModel.set({ ...INITIAL_CREATE_MODEL });
          this.successMessage.set(`Racha "${team.name}" criado com sucesso.`);
          await this.loadMembers(team.id);
        } catch (err) {
          this.createError.set(apiErrorMessage(err, 'Não foi possível criar o racha. Tente novamente.'));
        } finally {
          this.creating.set(false);
        }
        return undefined;
      }
    });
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
