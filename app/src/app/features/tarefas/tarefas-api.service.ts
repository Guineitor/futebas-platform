import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { GamesResponse, PatchTaskRequest, Task, TasksResponse } from './tarefas.model';

@Service()
export class TarefasApiService {
  private readonly http = inject(HttpClient);

  listTasks(teamId: string, gameId: string): Observable<Task[]> {
    return this.http
      .get<TasksResponse>(`/api/teams/${teamId}/games/${gameId}/tasks`)
      .pipe(map((response) => response.tasks));
  }

  prepareTasks(teamId: string, gameId: string): Observable<Task[]> {
    return this.http
      .post<TasksResponse>(`/api/teams/${teamId}/games/${gameId}/tasks`, {})
      .pipe(map((response) => response.tasks));
  }

  patchTask(teamId: string, taskId: string, body: PatchTaskRequest): Observable<Task> {
    return this.http.patch<Task>(`/api/teams/${teamId}/tasks/${taskId}`, body);
  }

  listUpcomingGames(teamId: string): Observable<{ id: string }[]> {
    return this.http
      .get<GamesResponse>(`/api/teams/${teamId}/games`, {
        params: { upcoming: 'true' }
      })
      .pipe(map((response) => response.games));
  }
}
