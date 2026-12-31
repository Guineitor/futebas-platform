import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../auth/auth.service';
import { TeamApiService } from './team-api.service';
import {
  CreateTeamRequest,
  SwitchFrequencyRequest,
  Team,
  UpdateTeamConfigRequest
} from './team.model';

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-1',
    name: 'Racha Âncora',
    kind: 'racha_ancora',
    weekday: 'sábado',
    startTime: '20:00',
    venueName: 'Arena Central',
    rentAmountCents: 20000,
    welcomeText: 'Bem-vindas',
    inviteCode: 'ANCHOR1',
    role: 'presidente',
    createdBy: 'user-1',
    createdAt: '2026-12-28T12:00:00Z',
    ...overrides
  };
}

describe('TeamApiService — configuração e derivação', () => {
  let httpMock: HttpTestingController;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it('mantém literais legados de Team e CreateTeamRequest válidos sem campos novos', () => {
    const team: Team = makeTeam();
    const request: CreateTeamRequest = {
      name: 'Racha Novo',
      kind: 'coletivo',
      rentAmountCents: 15000
    };
    expect(team.id).toBe('team-1');
    expect(request.name).toBe('Racha Novo');
  });

  it('updateTeamConfig envia PATCH /api/teams/<id> com body exato, Bearer e novos campos', () => {
    const api = TestBed.inject(TeamApiService);
    const body: UpdateTeamConfigRequest = {
      memberMonthlyFeeCents: 12000,
      applyToCurrentMonth: true
    };
    const updated = makeTeam({
      modality: 'futsal',
      weekdays: ['terça-feira', 'quinta-feira'],
      memberMonthlyFeeCents: 12000,
      lockedAt: '2026-12-31T12:00:00Z'
    });

    let received: Team | undefined;
    api.updateTeamConfig('team-1', body).subscribe((team) => (received = team));

    const req = httpMock.expectOne('/api/teams/team-1');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body).toEqual(body);
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush(updated);

    expect(received).toEqual(updated);
    expect(received?.modality).toBe('futsal');
    expect(received?.weekdays).toEqual(['terça-feira', 'quinta-feira']);
    expect(received?.lockedAt).toBe('2026-12-31T12:00:00Z');
  });

  it('updateTeamConfig aceita payload completo de tesoureira', () => {
    const api = TestBed.inject(TeamApiService);
    const body: UpdateTeamConfigRequest = {
      rentAmountCents: 80000,
      valorAvulsoCents: 5000,
      expectedMembers: 10,
      paymentDueDay: 10,
      weekdays: ['sábado'],
      modality: 'society'
    };

    api.updateTeamConfig('team-9', body).subscribe();

    const req = httpMock.expectOne('/api/teams/team-9');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body).toEqual(body);
    req.flush(makeTeam({ id: 'team-9' }));
  });

  it('switchTeamFrequency envia POST /api/teams/<id>/switch-frequency e retorna o racha B', () => {
    const api = TestBed.inject(TeamApiService);
    const body: SwitchFrequencyRequest = {
      paymentFrequency: 'mensal',
      rentAmountCents: 80000,
      memberMonthlyFeeCents: 10000,
      expectedMembers: 10,
      paymentDueDay: 31,
      weekdays: ['terça-feira', 'quinta-feira']
    };
    const derived = makeTeam({
      id: 'team-b',
      name: 'Mensal - Pelada',
      paymentFrequency: 'mensal',
      originTeamId: 'team-1',
      modality: 'society',
      weekdays: ['terça-feira', 'quinta-feira']
    });

    let received: Team | undefined;
    api.switchTeamFrequency('team-1', body).subscribe((team) => (received = team));

    const req = httpMock.expectOne('/api/teams/team-1/switch-frequency');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual(body);
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush(derived);

    expect(received).toEqual(derived);
    expect(received?.name).toBe('Mensal - Pelada');
    expect(received?.originTeamId).toBe('team-1');
  });
});
