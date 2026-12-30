import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';
import type {
  ExternalParticipant,
  SetBallHolderRequest,
  TeamMemberOption,
  TeamWithBallHolder,
} from './racha-detail.model';

interface MembersApiResponse {
  members: Array<{ userId: string; name: string }>;
}

interface ExternalsApiResponse {
  externals: ExternalParticipant[];
}

@Service()
export class RachaDetailApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }

  listMembers(teamId: string): Observable<TeamMemberOption[]> {
    return this.http
      .get<MembersApiResponse>(`${this.baseUrl}/${teamId}/members`, { headers: this.headers() })
      .pipe(
        map((response) =>
          (response.members ?? []).map((member) => ({ id: member.userId, name: member.name })),
        ),
      );
  }

  listExternals(teamId: string): Observable<ExternalParticipant[]> {
    return this.http
      .get<ExternalsApiResponse>(`${this.baseUrl}/${teamId}/externals`, { headers: this.headers() })
      .pipe(map((response) => response.externals ?? []));
  }

  setBallHolder(
    teamId: string,
    body: SetBallHolderRequest,
  ): Observable<TeamWithBallHolder> {
    return this.http.patch<TeamWithBallHolder>(
      `${this.baseUrl}/${teamId}/ball-holder`,
      body,
      { headers: this.headers() },
    );
  }

  addExternal(teamId: string, nickname: string): Observable<ExternalParticipant> {
    return this.http.post<ExternalParticipant>(
      `${this.baseUrl}/${teamId}/externals`,
      { nickname },
      { headers: this.headers() },
    );
  }

  removeExternal(teamId: string, externalId: string): Observable<void> {
    return this.http.delete<void>(
      `${this.baseUrl}/${teamId}/externals/${externalId}`,
      { headers: this.headers() },
    );
  }
}
