import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../auth/auth.service';
import { STORAGE_KEYS } from '../constants/storage-keys';
import { TeamContext } from './team-context';
import { Team } from './team.model';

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

describe('TeamContext e TeamApiService', () => {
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
    localStorage.clear();
  });

  it('carrega envelope { teams }, restaura activeTeamId persistido e deriva activeRole', async () => {
    const saved = makeTeam({ id: 'team-2', name: 'Coletivo Sul', role: 'tesoureira' });
    localStorage.setItem(STORAGE_KEYS.activeTeamId, saved.id);

    const context = TestBed.inject(TeamContext);
    const loadingPromise = context.loadTeams();

    const req = httpMock.expectOne((r) => r.url === '/api/teams' && r.method === 'GET');
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush({ teams: [makeTeam(), saved] });
    await loadingPromise;

    expect(context.teams()).toHaveLength(2);
    expect(context.activeTeamId()).toBe('team-2');
    expect(context.activeTeam()?.name).toBe('Coletivo Sul');
    expect(context.activeRole()).toBe('tesoureira');
    expect(localStorage.getItem(STORAGE_KEYS.activeTeamId)).toBe('team-2');
  });

  it('usa o primeiro time quando ID persistido não pertence mais à lista', async () => {
    localStorage.setItem(STORAGE_KEYS.activeTeamId, 'team-removido');
    const context = TestBed.inject(TeamContext);

    const promise = context.loadTeams();
    httpMock.expectOne('/api/teams').flush({ teams: [makeTeam({ id: 'team-first', role: 'membro' })] });
    await promise;

    expect(context.activeTeamId()).toBe('team-first');
    expect(context.activeRole()).toBe('membro');
    expect(localStorage.getItem(STORAGE_KEYS.activeTeamId)).toBe('team-first');
  });

  it('addTeam atualiza imutavelmente e persiste apenas o novo ID ativo', () => {
    const context = TestBed.inject(TeamContext);
    const first = makeTeam();
    context.addTeam(first);
    const snapshot = context.teams();

    const created = makeTeam({ id: 'team-3', name: 'Racha Novo', role: 'presidente' });
    context.addTeam(created);

    expect(context.teams()).not.toBe(snapshot);
    expect(snapshot).toHaveLength(1);
    expect(context.teams()).toHaveLength(2);
    expect(context.activeTeamId()).toBe('team-3');
    expect(context.activeTeam()).toEqual(created);
    expect(localStorage.getItem(STORAGE_KEYS.activeTeamId)).toBe('team-3');
  });

  it('reset limpa times, time ativo, loaded e remove activeTeamId do storage', async () => {
    const context = TestBed.inject(TeamContext);
    const promise = context.loadTeams();
    httpMock.expectOne('/api/teams').flush({ teams: [makeTeam()] });
    await promise;

    expect(context.teams()).toHaveLength(1);
    expect(context.loaded()).toBe(true);
    expect(context.activeTeamId()).toBe('team-1');
    expect(localStorage.getItem(STORAGE_KEYS.activeTeamId)).toBe('team-1');

    context.reset();

    expect(context.teams()).toEqual([]);
    expect(context.activeTeamId()).toBeNull();
    expect(context.activeTeam()).toBeNull();
    expect(context.loaded()).toBe(false);
    expect(context.loading()).toBe(false);
    expect(context.loadError()).toBe('');
    expect(localStorage.getItem(STORAGE_KEYS.activeTeamId)).toBeNull();
  });
});
