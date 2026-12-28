import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../../core/auth/auth.service';
import { GamesResponse, PatchTaskRequest, Task, TasksResponse } from './tarefas.model';

@Service()
export class TarefasApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);

  listTasks(teamId: string, gameId: string): Observable<Task[]> {
    return this.http
      .get<TasksResponse>(`/api/teams/${teamId}/games/${gameId}/tasks`, { headers: this.headers() })
      .pipe(map((response) => response.tasks));
  }

  prepareTasks(teamId: string, gameId: string): Observable<Task[]> {
    return this.http
      .post<TasksResponse>(`/api/teams/${teamId}/games/${gameId}/tasks`, {}, { headers: this.headers() })
      .pipe(map((response) => response.tasks));
  }

  patchTask(teamId: string, taskId: string, body: PatchTaskRequest): Observable<Task> {
    return this.http.patch<Task>(`/api/teams/${teamId}/tasks/${taskId}`, body, {
      headers: this.headers()
    });
  }

  listUpcomingGames(teamId: string): Observable<{ id: string }[]> {
    return this.http
      .get<GamesResponse>(`/api/teams/${teamId}/games`, {
        params: { upcoming: 'true' },
        headers: this.headers()
      })
      .pipe(map((response) => response.games));
  }

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }
}
