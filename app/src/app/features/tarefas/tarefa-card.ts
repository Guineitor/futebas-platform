import { Component, input, linkedSignal, output } from '@angular/core';
import { FormField, form } from '@angular/forms/signals';
import { Member } from '../../core/team/team.model';
import { TASK_STATUS_LABELS, TASK_TITLES, Task, TaskStatus } from './tarefas.model';

export interface AssigneeSelection {
  task: Task;
  assigneeId: string | null;
  revert: () => void;
}

@Component({
  selector: 'app-tarefa-card',
  imports: [FormField],
  templateUrl: './tarefa-card.html',
  styleUrl: './tarefa-card.css'
})
export class TarefaCard {
  readonly task = input.required<Task>();
  readonly members = input<Member[]>([]);
  readonly userId = input<string | null>(null);
  readonly submitting = input(false);

  readonly claim = output<Task>();
  readonly advance = output<Task>();
  readonly assigneeSelected = output<AssigneeSelection>();

  protected readonly titles = TASK_TITLES;
  protected readonly statusLabels = TASK_STATUS_LABELS;
  private readonly model = linkedSignal(() => ({
    assigneeId: this.task().assigneeId ?? ''
  }));
  protected readonly assigneeForm = form(this.model);

  protected onAssigneeChange(event: Event): void {
    if (this.submitting()) return;
    const value = (event.target as HTMLSelectElement).value;
    const previous = this.task().assigneeId ?? '';
    this.assigneeSelected.emit({
      task: this.task(),
      assigneeId: value || null,
      revert: () => this.model.set({ assigneeId: previous })
    });
  }
}
