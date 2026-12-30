import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';
import { GameView, GamesResponseView } from './proximos-jogos.model';

@Service()
export class ProximosJogosApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  ensureNext(teamId: string): Observable<{ games: GameView[] }> {
    return this.http.post<{ games: GameView[] }>(
      `${this.baseUrl}/${teamId}/games/ensure-next`,
      {},
      { headers: this.headers() }
    );
  }

  listUpcoming(teamId: string): Observable<GameView[]> {
    return this.http
      .get<GamesResponseView>(`${this.baseUrl}/${teamId}/games`, {
        params: { upcoming: 'true' },
        headers: this.headers()
      })
      .pipe(map((response) => response.games ?? []));
  }

  confirmDate(teamId: string, startsAtIso: string): Observable<GameView> {
    return this.http.post<GameView>(
      `${this.baseUrl}/${teamId}/games/confirm-date`,
      { startsAt: startsAtIso },
      { headers: this.headers() }
    );
  }

  sendRsvp(
    teamId: string,
    gameId: string,
    status: 'confirmed' | 'declined'
  ): Observable<unknown> {
    return this.http.post<unknown>(
      `${this.baseUrl}/${teamId}/games/${gameId}/rsvp`,
      { status },
      { headers: this.headers() }
    );
  }

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }
}
