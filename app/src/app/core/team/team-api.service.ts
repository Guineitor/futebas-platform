import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../auth/auth.service';
import {
  CreateTeamRequest,
  JoinTeamRequest,
  Member,
  MembersResponse,
  Role,
  SwitchFrequencyRequest,
  Team,
  TeamsResponse,
  UpdateRoleRequest,
  UpdateTeamConfigRequest
} from './team.model';

@Service()
export class TeamApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }

  createTeam(body: CreateTeamRequest): Observable<Team> {
    return this.http.post<Team>(this.baseUrl, body, { headers: this.headers() });
  }

  listTeams(): Observable<Team[]> {
    return this.http
      .get<TeamsResponse>(this.baseUrl, { headers: this.headers() })
      .pipe(map((response) => response.teams));
  }

  joinTeam(inviteCode: string): Observable<Team> {
    const body: JoinTeamRequest = { inviteCode };
    return this.http.post<Team>(`${this.baseUrl}/join`, body, { headers: this.headers() });
  }

  getTeam(teamId: string): Observable<Team> {
    return this.http.get<Team>(`${this.baseUrl}/${teamId}`, { headers: this.headers() });
  }

  listMembers(teamId: string): Observable<Member[]> {
    return this.http
      .get<MembersResponse>(`${this.baseUrl}/${teamId}/members`, { headers: this.headers() })
      .pipe(map((response) => response.members));
  }

  updateMemberRole(teamId: string, userId: string, role: Role): Observable<Member> {
    const body: UpdateRoleRequest = { role };
    return this.http.patch<Member>(
      `${this.baseUrl}/${teamId}/members/${userId}/role`,
      body,
      { headers: this.headers() }
    );
  }

  updateTeamConfig(teamId: string, body: UpdateTeamConfigRequest): Observable<Team> {
    return this.http.patch<Team>(`${this.baseUrl}/${teamId}`, body, { headers: this.headers() });
  }

  switchTeamFrequency(teamId: string, body: SwitchFrequencyRequest): Observable<Team> {
    return this.http.post<Team>(
      `${this.baseUrl}/${teamId}/switch-frequency`,
      body,
      { headers: this.headers() }
    );
  }
}
