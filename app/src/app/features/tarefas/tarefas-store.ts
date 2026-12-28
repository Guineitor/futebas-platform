import { HttpErrorResponse } from '@angular/common/http';
import { Service, computed, inject, signal } from '@angular/core';
import { forkJoin, firstValueFrom } from 'rxjs';
import { Member } from '../../core/team/team.model';
import { TeamApiService } from '../../core/team/team-api.service';
import { TarefasApiService } from './tarefas-api.service';
import { PatchTaskRequest, Task } from './tarefas.model';

@Service()
export class TarefasStore {
  private readonly api = inject(TarefasApiService);
  private readonly teamApi = inject(TeamApiService);

  private readonly tasksState = signal<Task[]>([]);
  private readonly membersState = signal<Member[]>([]);
  private readonly activeGameIdState = signal<string | null>(null);
  private readonly loadingState = signal(false);
  private readonly preparingState = signal(false);
  private readonly errorMessageState = signal('');
  private readonly mutationErrorState = signal('');
  private readonly submittingTaskIdState = signal<string | null>(null);
  private loadSequence = 0;

  readonly tasks = this.tasksState.asReadonly();
  readonly members = this.membersState.asReadonly();
  readonly activeGameId = this.activeGameIdState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  readonly preparing = this.preparingState.asReadonly();
  readonly errorMessage = this.errorMessageState.asReadonly();
  readonly mutationError = this.mutationErrorState.asReadonly();
  readonly submittingTaskId = this.submittingTaskIdState.asReadonly();

  // Pendente inclui 'open' e 'done', pois concluída ainda precisa de confirmação.
  readonly pendingCount = computed(
    () => this.tasksState().filter((task) => task.status !== 'confirmed').length
  );
  readonly confirmedCount = computed(
    () => this.tasksState().filter((task) => task.status === 'confirmed').length
  );

  async load(teamId: string, requestedGameId: string | null): Promise<void> {
    const sequence = ++this.loadSequence;
    this.loadingState.set(true);
    this.errorMessageState.set('');
    this.mutationErrorState.set('');
    try {
      const gameId = await this.resolveGameId(teamId, requestedGameId);
      if (sequence !== this.loadSequence) return;
      if (!gameId) {
        this.activeGameIdState.set(null);
        this.tasksState.set([]);
        this.membersState.set([]);
        return;
      }
      const result = await firstValueFrom(
        forkJoin({
          tasks: this.api.listTasks(teamId, gameId),
          members: this.teamApi.listMembers(teamId)
        })
      );
      if (sequence !== this.loadSequence) return;
      this.activeGameIdState.set(gameId);
      this.tasksState.set(result.tasks);
      this.membersState.set(result.members);
    } catch {
      if (sequence !== this.loadSequence) return;
      this.tasksState.set([]);
      this.errorMessageState.set('Não foi possível carregar as tarefas. Tente novamente.');
    } finally {
      if (sequence === this.loadSequence) this.loadingState.set(false);
    }
  }

  async prepare(teamId: string, gameId: string): Promise<boolean> {
    if (this.preparingState()) return false;
    this.preparingState.set(true);
    this.mutationErrorState.set('');
    try {
      const tasks = await firstValueFrom(this.api.prepareTasks(teamId, gameId));
      this.tasksState.set(tasks);
      return true;
    } catch {
      this.mutationErrorState.set('Não foi possível preparar as tarefas. Tente novamente.');
      return false;
    } finally {
      this.preparingState.set(false);
    }
  }

  async updateTask(teamId: string, taskId: string, body: PatchTaskRequest): Promise<boolean> {
    if (this.submittingTaskIdState()) return false;
    this.submittingTaskIdState.set(taskId);
    this.mutationErrorState.set('');
    try {
      const updated = await firstValueFrom(this.api.patchTask(teamId, taskId, body));
      this.tasksState.update((list) =>
        list.map((task) => (task.id === updated.id ? updated : task))
      );
      return true;
    } catch (error: unknown) {
      this.mutationErrorState.set(this.mutationErrorMessage(error));
      return false;
    } finally {
      this.submittingTaskIdState.set(null);
    }
  }

  private async resolveGameId(
    teamId: string,
    requestedGameId: string | null
  ): Promise<string | null> {
    if (requestedGameId) return requestedGameId;
    try {
      const games = await firstValueFrom(this.api.listUpcomingGames(teamId));
      return games[0]?.id ?? null;
    } catch (error: unknown) {
      if (error instanceof HttpErrorResponse && error.status === 404) return null;
      throw error;
    }
  }

  private mutationErrorMessage(error: unknown): string {
    const status = error instanceof HttpErrorResponse ? error.status : 0;
    const code = this.errorCode(error);
    if (code === 'ASSIGNEE_NOT_MEMBER') {
      return 'O responsável escolhido não é membro deste racha.';
    }
    if (code === 'ASSIGNEE_REQUIRED') {
      return 'Escolha um responsável antes de concluir a tarefa.';
    }
    if (code === 'INVALID_TRANSITION') {
      return 'Não é possível mudar a tarefa para este status.';
    }
    return status === 422
      ? 'Não foi possível aplicar esta mudança na tarefa.'
      : 'Não foi possível salvar a alteração. Tente novamente.';
  }

  private errorCode(error: unknown): string | null {
    if (!(error instanceof HttpErrorResponse) || typeof error.error !== 'object' || !error.error) {
      return null;
    }
    const body = error.error as { error?: { code?: unknown } };
    return typeof body.error?.code === 'string' ? body.error.code : null;
  }
}
