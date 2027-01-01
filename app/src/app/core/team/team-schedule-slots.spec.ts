import { inject, provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../auth/auth.service';
import { TeamApiService } from './team-api.service';
import { CreateTeamRequest, Team, UpdateTeamConfigRequest } from './team.model';

const legacyTeam: Team = {
  id: 'team-1',
  name: 'Racha Diária',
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
  paymentFrequency: 'diaria'
};

describe('TeamApiService — scheduleSlots', () => {
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } }
      ]
    });
    httpMock = TestBed.runInInjectionContext(() => inject(HttpTestingController));
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('createTeam envia scheduleSlots intacto no POST com Bearer e desserializa a resposta', () => {
    const api = TestBed.runInInjectionContext(() => inject(TeamApiService));
    const body: CreateTeamRequest = {
      name: 'Racha Mensal',
      kind: 'coletivo',
      rentAmountCents: 80000,
      paymentFrequency: 'mensal',
      scheduleSlots: [
        { weekday: 'terça-feira', startTime: '10:00' },
        { weekday: 'quinta-feira', startTime: '22:00' }
      ]
    };
    const responseTeam: Team = {
      ...legacyTeam,
      name: body.name,
      paymentFrequency: 'mensal',
      scheduleSlots: body.scheduleSlots
    };

    let received: Team | undefined;
    api.createTeam(body).subscribe((team) => (received = team));

    const req = httpMock.expectOne('/api/teams');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual(body);
    expect(req.request.body.scheduleSlots).toEqual([
      { weekday: 'terça-feira', startTime: '10:00' },
      { weekday: 'quinta-feira', startTime: '22:00' }
    ]);
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush(responseTeam);

    expect(received).toEqual(responseTeam);
    expect(received?.scheduleSlots).toHaveLength(2);
  });

  it('updateTeamConfig envia scheduleSlots intacto no PATCH /api/teams/{id} com Bearer', () => {
    const api = TestBed.runInInjectionContext(() => inject(TeamApiService));
    const body: UpdateTeamConfigRequest = {
      scheduleSlots: [
        { weekday: 'terça-feira', startTime: '10:00' },
        { weekday: 'quinta-feira', startTime: '22:00' }
      ]
    };
    const responseTeam: Team = { ...legacyTeam, scheduleSlots: body.scheduleSlots };

    let received: Team | undefined;
    api.updateTeamConfig('team-1', body).subscribe((team) => (received = team));

    const req = httpMock.expectOne('/api/teams/team-1');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body).toEqual(body);
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush({ ...legacyTeam, scheduleSlots: body.scheduleSlots });

    expect(received).toEqual(responseTeam);
    expect(received?.scheduleSlots).toEqual(body.scheduleSlots);
  });

  it('mantém literal legado de Team sem scheduleSlots válido e desserializa resposta com slots', () => {
    const api = TestBed.runInInjectionContext(() => inject(TeamApiService));
    const teamSemSlots: Team = { ...legacyTeam };
    expect(teamSemSlots.scheduleSlots).toBeUndefined();

    let received: Team | undefined;
    api.getTeam('team-1').subscribe((team) => (received = team));

    const req = httpMock.expectOne('/api/teams/team-1');
    req.flush({
      ...teamSemSlots,
      scheduleSlots: [{ weekday: 'sábado', startTime: '20:00' }]
    });

    expect(received?.scheduleSlots).toEqual([{ weekday: 'sábado', startTime: '20:00' }]);
  });

  it('racha diária sem scheduleSlots envia o payload inalterado, sem o campo', () => {
    const api = TestBed.runInInjectionContext(() => inject(TeamApiService));
    const body: CreateTeamRequest = {
      name: 'Racha Diária',
      kind: 'racha_ancora',
      rentAmountCents: 20000,
      weekday: 'sábado',
      startTime: '20:00',
      paymentFrequency: 'diaria'
    };

    api.createTeam(body).subscribe();

    const req = httpMock.expectOne('/api/teams');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual(body);
    expect('scheduleSlots' in req.request.body).toBe(false);
    req.flush(legacyTeam);
  });
});
