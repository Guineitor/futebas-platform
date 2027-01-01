import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { Observable, map } from 'rxjs';
import { AuthService } from '../../../core/auth/auth.service';
import {
  ChargesSummaryResponse,
  ExternalParticipantItem,
  ExternalsListResponse,
  GameSummaryItem,
  GamesSummaryResponse,
  MemberSummaryResponse,
  MonthlyFeesSummaryResponse,
  RachaMemberSummary,
  ReverseMonthlyFeeResponse,
  SettleMonthlyFeeResponse
} from './summary.model';

@Service()
export class RachaSummaryApiService {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthService);
  private readonly baseUrl = '/api/teams';

  listUpcomingGames(teamId: string): Observable<GameSummaryItem[]> {
    return this.http
      .get<GamesSummaryResponse>(`${this.baseUrl}/${teamId}/games`, {
        headers: this.headers(),
        params: { upcoming: 'true' }
      })
      .pipe(
        map((response) =>
          (response.games ?? []).map((game) => ({
            id: game.id,
            startsAt: game.startsAt,
            venueName: game.venueName,
            rentAmountCents: game.rentAmountCents,
            confirmedCount: game.confirmedCount ?? 0
          }))
        )
      );
  }

  listCharges(teamId: string, gameId: string): Observable<ChargesSummaryResponse> {
    return this.http.get<ChargesSummaryResponse>(
      `${this.baseUrl}/${teamId}/games/${gameId}/charges`,
      { headers: this.headers() }
    );
  }

  listMembers(teamId: string): Observable<RachaMemberSummary[]> {
    return this.http
      .get<MemberSummaryResponse>(`${this.baseUrl}/${teamId}/members`, { headers: this.headers() })
      .pipe(
        map((response) =>
          (response.members ?? []).map((member) => ({
            userId: member.userId,
            name: member.name,
            role: member.role,
            hasBall: member.hasBall ?? false
          }))
        )
      );
  }

  setBallFlag(
    teamId: string,
    body: { targetType: 'member' | 'external'; targetId: string; hasBall: boolean }
  ): Observable<unknown> {
    return this.http.put(`${this.baseUrl}/${teamId}/ball-holders`, body, { headers: this.headers() });
  }

  removeExternal(teamId: string, externalId: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/${teamId}/externals/${externalId}`, {
      headers: this.headers()
    });
  }

  getMonthlyFees(teamId: string, month?: string): Observable<MonthlyFeesSummaryResponse> {
    return this.http.get<MonthlyFeesSummaryResponse>(`${this.baseUrl}/${teamId}/monthly-fees`, {
      headers: this.headers(),
      params: month ? { month } : {}
    });
  }

  settleMonthlyFee(teamId: string, userId: string, month?: string): Observable<SettleMonthlyFeeResponse> {
    return this.http.post<SettleMonthlyFeeResponse>(
      `${this.baseUrl}/${teamId}/monthly-fees/${userId}/settle`,
      month ? { month } : {},
      { headers: this.headers() }
    );
  }

  listExternals(teamId: string): Observable<ExternalParticipantItem[]> {
    return this.http
      .get<ExternalsListResponse>(`${this.baseUrl}/${teamId}/externals`, { headers: this.headers() })
      .pipe(map((response) => response.externals ?? []));
  }

  settleExternalMonthlyFee(teamId: string, externalId: string, month?: string): Observable<SettleMonthlyFeeResponse> {
    return this.http.post<SettleMonthlyFeeResponse>(
      `${this.baseUrl}/${teamId}/monthly-fees/externals/${externalId}/settle`,
      month ? { month } : {},
      { headers: this.headers() }
    );
  }

  reverseMonthlyFee(teamId: string, userId: string, month?: string): Observable<ReverseMonthlyFeeResponse> {
    return this.http.post<ReverseMonthlyFeeResponse>(
      `${this.baseUrl}/${teamId}/monthly-fees/${userId}/reverse`,
      month ? { month } : {},
      { headers: this.headers() }
    );
  }

  reverseExternalMonthlyFee(teamId: string, externalId: string, month?: string): Observable<ReverseMonthlyFeeResponse> {
    return this.http.post<ReverseMonthlyFeeResponse>(
      `${this.baseUrl}/${teamId}/monthly-fees/externals/${externalId}/reverse`,
      month ? { month } : {},
      { headers: this.headers() }
    );
  }

  private headers(): Record<string, string> {
    const token = this.auth.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }
}
