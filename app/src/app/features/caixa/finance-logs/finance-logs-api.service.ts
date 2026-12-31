import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';
import { FinanceLogsResponse } from './finance-logs.model';

@Service()
export class FinanceLogsApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  listFinanceLogs(teamId: string): Observable<FinanceLogsResponse> {
    const token = this.auth.getAccessToken();
    const headers: Record<string, string> = token ? { Authorization: `Bearer ${token}` } : {};
    return this.http.get<FinanceLogsResponse>(`${this.baseUrl}/${teamId}/finance-logs`, { headers });
  }
}
