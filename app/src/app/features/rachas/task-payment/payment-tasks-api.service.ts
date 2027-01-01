import { HttpClient, HttpParams } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';
import {
  CreatePaymentTaskInput,
  PaymentTaskItem,
  PaymentTasksListResponse,
  PaymentTaskKey,
  PaymentTaskTargetType
} from './task-payment.model';

@Service()
export class PaymentTasksApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }

  list(
    teamId: string,
    period: { month: string } | { gameId: string }
  ): Observable<PaymentTaskItem[]> {
    let params = new HttpParams();
    if ('month' in period) {
      params = params.set('month', period.month);
    } else {
      params = params.set('gameId', period.gameId);
    }
    return this.http
      .get<PaymentTasksListResponse>(this.baseUrl(teamId), { headers: this.headers(), params })
      .pipe(map((res) => res.items ?? []));
  }

  create(teamId: string, input: CreatePaymentTaskInput): Observable<PaymentTaskItem> {
    const body: CreatePaymentTaskInput = {
      targetType: input.targetType,
      targetId: input.targetId,
      taskKey: input.taskKey,
      note: (input.note ?? '').trim()
    };
    if (input.month !== undefined) {
      body.month = input.month;
    } else if (input.gameId !== undefined) {
      body.gameId = input.gameId;
    }
    return this.http.post<PaymentTaskItem>(this.baseUrl(teamId), body, { headers: this.headers() });
  }

  createMonthlySettle(
    teamId: string,
    input: {
      month: string;
      targetType: PaymentTaskTargetType;
      targetId: string;
      taskKey: PaymentTaskKey;
      note?: string;
    }
  ): Observable<PaymentTaskItem> {
    const body = {
      month: input.month,
      targetType: input.targetType,
      targetId: input.targetId,
      taskKey: input.taskKey,
      note: (input.note ?? '').trim()
    };
    return this.http.post<PaymentTaskItem>(
      `/api/teams/${teamId}/monthly-fees/task-settle`,
      body,
      { headers: this.headers() }
    );
  }

  remove(teamId: string, paymentTaskId: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl(teamId)}/${paymentTaskId}`, {
      headers: this.headers()
    });
  }

  private baseUrl(teamId: string): string {
    return `/api/teams/${teamId}/payment-tasks`;
  }
}
