import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';
import { VenueAccountsResponse, VenueAccountStateResponse } from './venue-summary.model';

@Service()
export class VenueSummaryApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  getVenueAccounts(teamId: string): Observable<VenueAccountsResponse> {
    return this.http.get<VenueAccountsResponse>(`${this.baseUrl}/${teamId}/venue-accounts`, {
      headers: this.headers()
    });
  }

  settleVenueAccount(teamId: string, accountId: string): Observable<VenueAccountStateResponse> {
    return this.http.post<VenueAccountStateResponse>(
      `${this.baseUrl}/${teamId}/venue-accounts/${accountId}/settle`,
      {},
      { headers: this.headers() }
    );
  }

  reverseVenueAccount(teamId: string, accountId: string): Observable<VenueAccountStateResponse> {
    return this.http.post<VenueAccountStateResponse>(
      `${this.baseUrl}/${teamId}/venue-accounts/${accountId}/reverse`,
      {},
      { headers: this.headers() }
    );
  }

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }
}
