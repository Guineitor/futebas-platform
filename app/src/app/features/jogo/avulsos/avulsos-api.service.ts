import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';
import {
  CreateGameAvulsoInput,
  GameAvulso,
  GameAvulsosResponse,
  SettleGameAvulsoResponse
} from './avulsos.model';

@Service()
export class AvulsosApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  list(teamId: string, gameId: string): Observable<GameAvulso[]> {
    return this.http
      .get<GameAvulsosResponse>(`${this.baseUrl}/${teamId}/games/${gameId}/avulsos`, {
        headers: this.headers()
      })
      .pipe(map((res) => res.avulsos ?? []));
  }

  create(teamId: string, gameId: string, input: CreateGameAvulsoInput): Observable<GameAvulso> {
    return this.http.post<GameAvulso>(
      `${this.baseUrl}/${teamId}/games/${gameId}/avulsos`,
      { name: input.name.trim(), isFirstTime: input.isFirstTime },
      { headers: this.headers() }
    );
  }

  settle(teamId: string, avulsoId: string): Observable<SettleGameAvulsoResponse> {
    return this.http.post<SettleGameAvulsoResponse>(
      `${this.baseUrl}/${teamId}/avulsos/${avulsoId}/settle`,
      {},
      { headers: this.headers() }
    );
  }

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }
}
