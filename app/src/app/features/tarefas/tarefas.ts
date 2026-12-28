import { Component, OnChanges, OnInit, SimpleChanges, inject, input } from '@angular/core';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { TarefaCard, AssigneeSelection } from './tarefa-card';
import { TarefasStore } from './tarefas-store';
import { Task } from './tarefas.model';

@Component({
  selector: 'app-tarefas',
  imports: [TarefaCard],
  templateUrl: './tarefas.html',
  styleUrl: './tarefas.css'
})
export class Tarefas implements OnInit, OnChanges {
  readonly gameId = input<string | null>(null);
  readonly store = inject(TarefasStore);
  readonly teamContext = inject(TeamContext);
  readonly auth = inject(AuthService);

  private initialized = false;

  ngOnInit(): void {
    this.initialized = true;
    void this.load();
  }

  ngOnChanges(changes: SimpleChanges): void {
    if (this.initialized && changes['gameId']) void this.load();
  }

  retry(): void {
    void this.load();
  }

  prepare(): void {
    const teamId = this.teamContext.activeTeamId();
    const gameId = this.store.activeGameId();
    if (teamId && gameId) void this.store.prepare(teamId, gameId);
  }

  claim(task: Task): void {
    const teamId = this.teamContext.activeTeamId();
    const userId = this.auth.user()?.id;
    if (!teamId || !userId) return;
    void this.store.updateTask(teamId, task.id, { assigneeId: userId, status: 'open' });
  }

  advance(task: Task): void {
    const teamId = this.teamContext.activeTeamId();
    if (!teamId) return;
    if (task.status === 'open') {
      void this.store.updateTask(teamId, task.id, { status: 'done' });
    } else if (task.status === 'done') {
      void this.store.updateTask(teamId, task.id, { status: 'confirmed' });
    }
  }

  async changeAssignee(selection: AssigneeSelection): Promise<void> {
    const teamId = this.teamContext.activeTeamId();
    if (!teamId) return;
    const { task, assigneeId } = selection;
    const ok = await this.store.updateTask(teamId, task.id, {
      assigneeId,
      status: assigneeId === null || task.status === 'confirmed' ? 'open' : task.status
    });
    if (!ok) selection.revert();
  }

  private load(): Promise<void> | undefined {
    const teamId = this.teamContext.activeTeamId();
    if (!teamId) return undefined;
    return this.store.load(teamId, this.gameId());
  }
}
