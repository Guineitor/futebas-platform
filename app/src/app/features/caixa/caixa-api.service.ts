import { HttpClient, HttpParams } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../../core/auth/auth.service';
import { CaixaGame, Charge, ChargesResponse, GamesResponse, LedgerResponse } from './caixa.model';

@Service()
export class CaixaApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  listGames(teamId: string): Observable<CaixaGame[]> {
    const params = new HttpParams().set('upcoming', 'true');
    return this.http
      .get<GamesResponse>(`${this.baseUrl}/${teamId}/games`, { headers: this.headers(), params })
      .pipe(map((response) => response.games ?? []));
  }

  getLedger(teamId: string, page?: { limit: number; offset: number }): Observable<LedgerResponse> {
    if (!page) {
      return this.http.get<LedgerResponse>(`${this.baseUrl}/${teamId}/ledger`, {
        headers: this.headers()
      });
    }
    const params = new HttpParams().set('limit', page.limit).set('offset', page.offset);
    return this.http.get<LedgerResponse>(`${this.baseUrl}/${teamId}/ledger`, {
      headers: this.headers(),
      params
    });
  }

  getCharges(teamId: string, gameId: string): Observable<ChargesResponse> {
    return this.http.get<ChargesResponse>(`${this.baseUrl}/${teamId}/games/${gameId}/charges`, {
      headers: this.headers()
    });
  }

  generateCharges(teamId: string, gameId: string): Observable<ChargesResponse> {
    return this.http.post<ChargesResponse>(
      `${this.baseUrl}/${teamId}/games/${gameId}/charges`,
      {},
      { headers: this.headers() }
    );
  }

  settleCharge(teamId: string, chargeId: string): Observable<Charge> {
    return this.http.post<Charge>(
      `${this.baseUrl}/${teamId}/charges/${chargeId}/settle`,
      {},
      { headers: this.headers() }
    );
  }

  reverseCharge(teamId: string, chargeId: string, note?: string): Observable<Charge> {
    const trimmed = note?.trim();
    const body = trimmed ? { note: trimmed } : {};
    return this.http.post<Charge>(
      `${this.baseUrl}/${teamId}/charges/${chargeId}/reverse`,
      body,
      { headers: this.headers() }
    );
  }

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }
}
