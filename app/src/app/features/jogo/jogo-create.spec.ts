import { WritableSignal, computed, provideZonelessChangeDetection, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Team } from '../../core/team/team.model';
import { Game } from './jogo.model';
import { Jogo, parseRentAmountToCents } from './jogo';

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-1', name: 'Racha Âncora', kind: 'racha_ancora', weekday: 'sábado', startTime: '20:00',
    venueName: 'Arena Central', rentAmountCents: 20000, welcomeText: '', inviteCode: 'ANCHOR9',
    role: 'presidente', createdBy: 'user-1', createdAt: '2026-12-28T12:00:00Z', ...overrides
  };
}

function makeGame(overrides: Partial<Game> = {}): Game {
  return {
    id: 'game-1', teamId: 'team-1', startsAt: '2027-03-06T23:00:00.000Z', closesAt: '2027-03-04T23:00:00.000Z',
    venueName: 'Arena Central', rentAmountCents: 20000, listClosed: false, confirmedCount: 2,
    firstTimeCount: 0, confirmed: [], createdBy: 'user-1', createdAt: '2026-12-28T12:00:00Z', ...overrides
  };
}

function text(fixture: ComponentFixture<Jogo>): string {
  return (fixture.nativeElement as HTMLElement).textContent ?? '';
}

function buttonWithText(fixture: ComponentFixture<Jogo>, label: string): HTMLButtonElement {
  const found = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('button'))
    .find((b) => b.textContent?.includes(label));
  if (!found) throw new Error(`Botão não encontrado: ${label}`);
  return found;
}

async function typeInto(fixture: ComponentFixture<Jogo>, selector: string, value: string): Promise<void> {
  const input = (fixture.nativeElement as HTMLElement).querySelector<HTMLInputElement>(selector);
  if (!input) throw new Error(`Input não encontrado: ${selector}`);
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await fixture.whenStable();
}

describe('Jogo — criação de jogo e reação ao time ativo', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Jogo>;
  let teamIdSignal: WritableSignal<string | null>;
  let teamSignal: WritableSignal<Team | null>;

  beforeEach(() => {
    teamIdSignal = signal<string | null>('team-1');
    teamSignal = signal<Team | null>(makeTeam());
    TestBed.configureTestingModule({
      imports: [Jogo],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } },
        {
          provide: TeamContext,
          useValue: {
            activeTeamId: teamIdSignal.asReadonly(),
            activeTeam: teamSignal.asReadonly(),
            activeRole: computed(() => 'presidente'),
            teams: signal([makeTeam()]).asReadonly()
          }
        }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => httpMock.verify());

  it('converte aluguel pt-BR para centavos com validação robusta', () => {
    expect(parseRentAmountToCents('200,50')).toBe(20050);
    expect(parseRentAmountToCents('1.200,99')).toBe(120099);
    expect(parseRentAmountToCents('20.000')).toBe(2000000);
    expect(parseRentAmountToCents('200.50')).toBe(20050);
    expect(parseRentAmountToCents('-5')).toBeNull();
    expect(parseRentAmountToCents('abc')).toBeNull();
  });

  it('estado vazio mostra mensagem e formulário, e criação converte ISO + centavos e exibe jogo', async () => {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    httpMock.expectOne((r) => r.url === '/api/teams/team-1/games').flush({ games: [] });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('Nenhum jogo agendado');
    expect(text(fixture)).toContain('Criar jogo da semana');
    const venue = (fixture.nativeElement as HTMLElement).querySelector<HTMLInputElement>('#game-venue');
    expect(venue?.value).toBe('Arena Central');

    await typeInto(fixture, '#game-starts-at', '2027-03-06T20:00');
    await typeInto(fixture, '#game-venue', 'Quadra do Parque');
    await typeInto(fixture, '#game-rent', '250,50');
    buttonWithText(fixture, 'Criar jogo').click();
    await fixture.whenStable();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url === '/api/teams/team-1/games');
    expect(post.request.body).toEqual({
      startsAt: new Date('2027-03-06T20:00').toISOString(),
      venueName: 'Quadra do Parque',
      rentAmountCents: 25050
    });
    post.flush(makeGame({ venueName: 'Quadra do Parque', rentAmountCents: 25050 }), {
      status: 201, statusText: 'Created'
    });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('Quadra do Parque');
    expect(text(fixture)).toContain('R$ 250,50');
    expect((fixture.nativeElement as HTMLElement).querySelector('#game-starts-at')).toBeNull();
  });

  it('botão "Nova data" abre formulário quando já existe jogo e cancela', async () => {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/games?upcoming=true').flush({ games: [makeGame()] });
    await fixture.whenStable();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('#game-starts-at')).toBeNull();
    buttonWithText(fixture, 'Nova data').click();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('#game-starts-at')).not.toBeNull();
    buttonWithText(fixture, 'Cancelar').click();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('#game-starts-at')).toBeNull();
  });

  it('mudança de activeTeamId recarrega jogos do novo time sem effect()', async () => {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/games?upcoming=true').flush({ games: [makeGame()] });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('Arena Central');

    teamSignal.set(makeTeam({ id: 'team-2', name: 'Racha Norte', venueName: 'Ginásio Norte' }));
    teamIdSignal.set('team-2');
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-2/games?upcoming=true').flush({
      games: [makeGame({ id: 'game-2', teamId: 'team-2', venueName: 'Ginásio Norte' })]
    });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('Racha Norte');
    expect(text(fixture)).toContain('Ginásio Norte');
    expect(text(fixture)).not.toContain('Arena Central');
  });

  it('sem activeTeamId orienta escolher racha e não dispara HTTP', async () => {
    teamIdSignal.set(null);
    teamSignal.set(null);
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('Selecione ou crie um racha');
    httpMock.expectNone(() => true);
  });

  it('racha mensal sem jogo mostra mensagem amigável e suprime criação e boas-vindas', async () => {
    teamSignal.set(makeTeam({ paymentFrequency: 'mensal' }));
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/games?upcoming=true').flush({ games: [] });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(text(fixture)).toContain('Nenhum jogo futuro agendado para este racha mensal no momento.');
    expect(text(fixture)).not.toContain('Crie o jogo da semana para começar a lista de presença.');
    expect(text(fixture)).not.toContain('Criar jogo da semana');
    expect(text(fixture)).not.toContain('Nova data');
    expect(text(fixture)).not.toContain('Primeira vez jogando com a gente');
    expect((fixture.nativeElement as HTMLElement).querySelector('#create-game-title')).toBeNull();
    httpMock.expectNone((r) => r.method === 'POST');
  });

  it('racha mensal com jogo preserva card/presença/convidadas e suprime Nova data mesmo com form já aberto', async () => {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/games?upcoming=true').flush({ games: [makeGame()] });
    await fixture.whenStable();
    fixture.detectChanges();
    buttonWithText(fixture, 'Nova data').click();
    await fixture.whenStable();
    expect((fixture.nativeElement as HTMLElement).querySelector('#game-starts-at')).not.toBeNull();

    teamSignal.set(makeTeam({ paymentFrequency: 'mensal' }));
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(text(fixture)).toContain('Sua presença');
    expect(text(fixture)).toContain('Levar convidada (sem conta)');
    expect(text(fixture)).not.toContain('Criar jogo da semana');
    expect(text(fixture)).not.toContain('Nova data');
    expect(text(fixture)).not.toContain('Primeira vez jogando com a gente');
    expect((fixture.nativeElement as HTMLElement).querySelector('#create-game-title')).toBeNull();
  });

  it('racha diaria explícita mantém formulário de criação e botão Nova data sem boas-vindas', async () => {
    teamSignal.set(makeTeam({ paymentFrequency: 'diaria' }));
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/games?upcoming=true').flush({ games: [makeGame()] });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(text(fixture)).not.toContain('Primeira vez jogando com a gente');
    buttonWithText(fixture, 'Nova data').click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('Criar jogo da semana');
    expect((fixture.nativeElement as HTMLElement).querySelector('#game-starts-at')).not.toBeNull();
  });
});
