import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideHttpClient } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthService } from '../../../core/auth/auth.service';
import { PaymentTasksApiService } from './payment-tasks-api.service';
import { PaymentTaskItem } from './task-payment.model';

const ITEM: PaymentTaskItem = {
  id: 'pt-1',
  targetType: 'member',
  targetId: 'm-1',
  targetName: 'Maria',
  taskKey: 'lavar_coletes',
  taskLabel: 'Lavar coletes',
  note: '',
  confirmedBy: 'u-1',
  createdAt: '2026-12-01T12:00:00Z'
};

describe('PaymentTasksApiService', () => {
  let service: PaymentTasksApiService;
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()]
    });
    service = TestBed.inject(PaymentTasksApiService);
    httpMock = TestBed.inject(HttpTestingController);
    vi.spyOn(TestBed.inject(AuthService), 'getAccessToken').mockReturnValue('jwt-token');
  });

  afterEach(() => {
    httpMock.verify();
    vi.restoreAllMocks();
  });

  it('GET envia query month e Bearer, retornando items', () => {
    let result: PaymentTaskItem[] | undefined;
    service.list('team-1', { month: '2026-12' }).subscribe((items) => (result = items));

    const req = httpMock.expectOne('/api/teams/team-1/payment-tasks?month=2026-12');
    expect(req.request.method).toBe('GET');
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush({ items: [ITEM] });
    expect(result).toEqual([ITEM]);
  });

  it('GET envia query gameId (nunca month junto)', () => {
    service.list('team-1', { gameId: 'game-9' }).subscribe();

    const req = httpMock.expectOne((r) => r.url === '/api/teams/team-1/payment-tasks');
    expect(req.request.method).toBe('GET');
    expect(req.request.params.get('gameId')).toBe('game-9');
    expect(req.request.params.has('month')).toBe(false);
    req.flush({ items: null });
  });

  it('GET trata resposta sem items retornando array vazio', () => {
    let result: PaymentTaskItem[] | undefined;
    service.list('team-1', { month: '2026-12' }).subscribe((items) => (result = items));

    const req = httpMock.expectOne('/api/teams/team-1/payment-tasks?month=2026-12');
    req.flush({});
    expect(result).toEqual([]);
  });

  it('POST envia apenas campos válidos com note trimada e Bearer', () => {
    service
      .create('team-1', {
        month: '2026-12',
        gameId: undefined,
        targetType: 'external',
        targetId: 'ext-2',
        taskKey: 'outros',
        note: '  lavar chuteiras  '
      })
      .subscribe();

    const req = httpMock.expectOne('/api/teams/team-1/payment-tasks');
    expect(req.request.method).toBe('POST');
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    expect(req.request.body).toEqual({
      targetType: 'external',
      targetId: 'ext-2',
      taskKey: 'outros',
      note: 'lavar chuteiras',
      month: '2026-12'
    });
    req.flush(ITEM, { status: 200, statusText: 'OK' });
  });

  it('POST envia note vazia por padrão e gameId quando informado', () => {
    service
      .create('team-1', {
        gameId: 'game-7',
        targetType: 'member',
        targetId: 'm-1',
        taskKey: 'levar_bola'
      })
      .subscribe();

    const req = httpMock.expectOne('/api/teams/team-1/payment-tasks');
    expect(req.request.body).toEqual({
      targetType: 'member',
      targetId: 'm-1',
      taskKey: 'levar_bola',
      note: '',
      gameId: 'game-7'
    });
    req.flush(ITEM);
  });

  it('createMonthlySettle faz POST em task-settle com month e note trimada sem gameId', () => {
    let result: PaymentTaskItem | undefined;
    service
      .createMonthlySettle('team-1', {
        month: '2027-01',
        targetType: 'member',
        targetId: 'm-1',
        taskKey: 'outros',
        note: '  lavar chuteiras  '
      })
      .subscribe((item) => (result = item));

    const req = httpMock.expectOne('/api/teams/team-1/monthly-fees/task-settle');
    expect(req.request.method).toBe('POST');
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    expect(req.request.body).toEqual({
      month: '2027-01',
      targetType: 'member',
      targetId: 'm-1',
      taskKey: 'outros',
      note: 'lavar chuteiras'
    });
    req.flush(ITEM, { status: 200, statusText: 'OK' });
    expect(result).toEqual(ITEM);
  });

  it('createMonthlySettle envia note vazia por padrão quando omitida', () => {
    service
      .createMonthlySettle('team-1', {
        month: '2027-01',
        targetType: 'external',
        targetId: 'ext-1',
        taskKey: 'levar_bola'
      })
      .subscribe();

    const req = httpMock.expectOne('/api/teams/team-1/monthly-fees/task-settle');
    expect(req.request.body).toEqual({
      month: '2027-01',
      targetType: 'external',
      targetId: 'ext-1',
      taskKey: 'levar_bola',
      note: ''
    });
    req.flush(ITEM);
  });

  it('DELETE chama URL com paymentTaskId e Bearer esperando 204', () => {
    let completed = false;
    service.remove('team-1', 'pt-99').subscribe({ complete: () => (completed = true) });

    const req = httpMock.expectOne('/api/teams/team-1/payment-tasks/pt-99');
    expect(req.request.method).toBe('DELETE');
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush(null, { status: 204, statusText: 'No Content' });
    expect(completed).toBe(true);
  });
});
