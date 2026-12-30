import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';

export interface GameWithConfirmedResponse {
  startsAt: string;
  confirmed: Array<{ name: string }>;
}

interface GameAvulsosResponse {
  avulsos: Array<{ name: string }>;
}

@Service()
export class SortearTimesApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);

  getGame(teamId: string, gameId: string): Observable<GameWithConfirmedResponse> {
    return this.http.get<GameWithConfirmedResponse>(`/api/teams/${teamId}/games/${gameId}`, {
      headers: this.headers()
    });
  }

  listAvulsos(teamId: string, gameId: string): Observable<Array<{ name: string }>> {
    return this.http
      .get<GameAvulsosResponse>(`/api/teams/${teamId}/games/${gameId}/avulsos`, {
        headers: this.headers()
      })
      .pipe(map((res) => res.avulsos ?? []));
  }

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }
}
