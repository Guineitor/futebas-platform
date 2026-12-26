import { computed, inject, signal, Service } from '@angular/core';
import { BrowserStorage } from '../../core/storage/browser-storage';
import { STORAGE_KEYS } from '../../core/constants/storage-keys';
import { DAY_PLANS, DEPARTMENTS } from './plan.data';

@Service()
export class PlanStore {
  private readonly storage = inject(BrowserStorage);
  private readonly completedTaskIdsState = signal<string[]>(this.storage.read(STORAGE_KEYS.tasks, []));
  private readonly selectedDayState = signal(1);
  private readonly departmentFilterState = signal('Todos');

  readonly dayPlans = DAY_PLANS;
  readonly departments = DEPARTMENTS;
  readonly completedTaskIds = this.completedTaskIdsState.asReadonly();
  readonly selectedDay = this.selectedDayState.asReadonly();
  readonly departmentFilter = this.departmentFilterState.asReadonly();

  readonly totalPlanTasks = DAY_PLANS.reduce((sum, day) => sum + day.tasks.length, 0);
  readonly completedCount = computed(() => this.completedTaskIds().length);
  readonly planProgress = computed(() => Math.round((this.completedCount() / this.totalPlanTasks) * 100));
  readonly currentPlan = computed(() => DAY_PLANS.find(day => day.day === this.selectedDay()) ?? DAY_PLANS[0]);

  selectDay(day: number): void { this.selectedDayState.set(day); }
  setDepartmentFilter(filter: string): void { this.departmentFilterState.set(filter); }

  taskKey(day: number, index: number): string { return `d${day}-t${index}`; }

  isTaskDone(day: number, index: number): boolean {
    return this.completedTaskIds().includes(this.taskKey(day, index));
  }

  dayDoneCount(day: number): number {
    return [0, 1, 2].filter(index => this.isTaskDone(day, index)).length;
  }

  togglePlanTask(day: number, index: number): void {
    const key = this.taskKey(day, index);
    const next = this.isTaskDone(day, index)
      ? this.completedTaskIds().filter(item => item !== key)
      : [...this.completedTaskIds(), key];
    this.completedTaskIdsState.set(next);
    this.storage.write(STORAGE_KEYS.tasks, next);
  }
}
