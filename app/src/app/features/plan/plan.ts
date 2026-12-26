import { Component, inject } from '@angular/core';
import { LucideClock, LucideSparkles } from '@lucide/angular';
import { PlanStore } from './plan.store';
import { DEPARTMENT_FILTERS } from './plan.data';

@Component({
  selector: 'app-plan',
  imports: [
    LucideClock,
    LucideSparkles
  ],
  templateUrl: './plan.html',
  styles: ':host { display: block; }',
})
export class Plan {

  protected readonly planStore = inject(PlanStore);
  protected readonly filterOptions = DEPARTMENT_FILTERS;

  protected onDepartmentFilterChange(event: Event): void {
    this.planStore.setDepartmentFilter((event.target as HTMLSelectElement).value);
  }
}
