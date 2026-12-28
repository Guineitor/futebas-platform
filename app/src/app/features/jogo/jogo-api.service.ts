import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../../core/auth/auth.service';
import { CreateGameRequest, Game, GamesResponse, RsvpRequest } from './jogo.model';

@Service()
export class JogoApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  listUpcoming(teamId: string): Observable<Game[]> {
    return this.http
      .get<GamesResponse>(`${this.baseUrl}/${teamId}/games`, {
        params: { upcoming: 'true' },
        headers: this.headers()
      })
      .pipe(map((response) => response.games));
  }

  getGame(teamId: string, gameId: string): Observable<Game> {
    return this.http.get<Game>(`${this.baseUrl}/${teamId}/games/${gameId}`, {
      headers: this.headers()
    });
  }

  createGame(teamId: string, body: CreateGameRequest): Observable<Game> {
    return this.http.post<Game>(`${this.baseUrl}/${teamId}/games`, body, {
      headers: this.headers()
    });
  }

  sendRsvp(teamId: string, gameId: string, body: RsvpRequest): Observable<Game> {
    return this.http.post<Game>(
      `${this.baseUrl}/${teamId}/games/${gameId}/rsvp`,
      body,
      { headers: this.headers() }
    );
  }

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }
}
