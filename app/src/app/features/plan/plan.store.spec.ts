import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { PlanStore } from './plan.store';

describe('PlanStore', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({ providers: [provideZonelessChangeDetection()] });
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    localStorage.clear();
  });

  it('deriva dia atual e progresso sem duplicar estado', () => {
    const store = TestBed.inject(PlanStore);
    store.selectDay(9);
    expect(store.currentPlan().day).toBe(9);
    expect(store.planProgress()).toBe(0);
    store.togglePlanTask(9, 0);
    expect(store.planProgress()).toBe(Math.round(1 / 42 * 100));
    store.togglePlanTask(9, 0);
    expect(store.planProgress()).toBe(0);
  });
});
