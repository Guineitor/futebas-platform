import { Service, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { STORAGE_KEYS } from '../constants/storage-keys';
import { TeamApiService } from './team-api.service';
import { Team } from './team.model';

@Service()
export class TeamContext {
  private readonly api = inject(TeamApiService);

  private readonly teamsState = signal<Team[]>([]);
  private readonly activeTeamIdState = signal<string | null>(this.readStoredTeamId());
  private readonly loadingState = signal(false);
  private readonly loadedState = signal(false);
  private readonly loadErrorState = signal('');

  readonly teams = this.teamsState.asReadonly();
  readonly activeTeamId = this.activeTeamIdState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  readonly loaded = this.loadedState.asReadonly();
  readonly loadError = this.loadErrorState.asReadonly();

  readonly activeTeam = computed<Team | null>(
    () => this.teams().find((team) => team.id === this.activeTeamId()) ?? null
  );
  readonly activeRole = computed(() => this.activeTeam()?.role ?? null);

  async loadTeams(): Promise<void> {
    this.loadingState.set(true);
    this.loadErrorState.set('');
    try {
      const teams = await firstValueFrom(this.api.listTeams());
      this.teamsState.set(teams);
      const currentId = this.activeTeamId();
      const validId = teams.some((team) => team.id === currentId)
        ? currentId
        : (teams[0]?.id ?? null);
      if (validId) {
        this.selectTeam(validId);
      } else {
        this.clearActiveTeam();
      }
      this.loadedState.set(true);
    } catch {
      this.loadErrorState.set('Não foi possível carregar seus rachas. Tente novamente.');
    } finally {
      this.loadingState.set(false);
    }
  }

  selectTeam(teamId: string): void {
    this.activeTeamIdState.set(teamId);
    try {
      globalThis.localStorage?.setItem(STORAGE_KEYS.activeTeamId, teamId);
    } catch {
      // Mantém o time ativo em memória quando o storage está indisponível.
    }
  }

  addTeam(team: Team): void {
    this.teamsState.update((teams) =>
      teams.some((item) => item.id === team.id)
        ? teams.map((item) => (item.id === team.id ? team : item))
        : [...teams, team]
    );
    this.selectTeam(team.id);
  }

  reset(): void {
    this.teamsState.set([]);
    this.clearActiveTeam();
    this.loadErrorState.set('');
    this.loadedState.set(false);
    this.loadingState.set(false);
  }

  private clearActiveTeam(): void {
    this.activeTeamIdState.set(null);
    try {
      globalThis.localStorage?.removeItem(STORAGE_KEYS.activeTeamId);
    } catch {
      // Ignora falha de acesso ao storage.
    }
  }

  private readStoredTeamId(): string | null {
    try {
      return globalThis.localStorage?.getItem(STORAGE_KEYS.activeTeamId) ?? null;
    } catch {
      return null;
    }
  }
}
