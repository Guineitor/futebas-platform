import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';

export interface ExternalMemberItem {
  id: string;
  nickname: string;
  active?: boolean;
}

@Service()
export class ExternalMemberApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }

  addExternal(teamId: string, nickname: string): Observable<ExternalMemberItem> {
    return this.http.post<ExternalMemberItem>(
      `${this.baseUrl}/${teamId}/externals`,
      { nickname: nickname.trim() },
      { headers: this.headers() },
    );
  }
}
