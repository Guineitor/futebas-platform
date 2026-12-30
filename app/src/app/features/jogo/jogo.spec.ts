import { provideZonelessChangeDetection, signal, computed } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Team } from '../../core/team/team.model';
import { Game } from './jogo.model';
import { Jogo, formatBRL } from './jogo';

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-1', name: 'Racha Âncora', kind: 'racha_ancora', weekday: 'sábado', startTime: '20:00',
    venueName: 'Arena Central', rentAmountCents: 20000, welcomeText: 'Bem-vinda ao racha!',
    inviteCode: 'ANCHOR9', role: 'presidente', createdBy: 'user-1', createdAt: '2026-12-28T12:00:00Z',
    ...overrides
  };
}

function makeGame(overrides: Partial<Game> = {}): Game {
  const base: Game = {
    id: 'game-1', teamId: 'team-1', startsAt: '2027-02-06T23:00:00.000Z', closesAt: '2027-02-04T23:00:00.000Z',
    venueName: 'Arena Central', rentAmountCents: 20000, listClosed: false, confirmedCount: 5,
    firstTimeCount: 1, createdBy: 'user-1', createdAt: '2026-12-28T12:00:00Z',
    confirmed: [
      { rsvpId: 'r1', userId: 'u1', name: 'Ana', isFirstTime: true },
      { rsvpId: 'r2', userId: 'u2', name: 'Carla', isFirstTime: false }
    ]
  };
  return { ...base, ...overrides };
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

async function checkBox(fixture: ComponentFixture<Jogo>, selector: string): Promise<void> {
  const input = (fixture.nativeElement as HTMLElement).querySelector<HTMLInputElement>(selector);
  if (!input) throw new Error(`Checkbox não encontrada: ${selector}`);
  input.click();
  await fixture.whenStable();
}

describe('Jogo — RSVP e acolhimento', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Jogo>;

  beforeEach(() => {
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
            activeTeamId: signal<string | null>('team-1').asReadonly(),
            activeTeam: signal<Team | null>(makeTeam()).asReadonly(),
            activeRole: computed(() => 'presidente'),
            teams: signal([makeTeam()]).asReadonly()
          }
        }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => httpMock.verify());

  async function mount(games: Game[]): Promise<void> {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    const req = httpMock.expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/games');
    expect(req.request.params.get('upcoming')).toBe('true');
    req.flush({ games });
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('formata BRL normalizando espaço não separável', () => {
    expect(formatBRL(20000)).toBe('R$ 200,00');
    expect(formatBRL(20050)).toBe('R$ 200,50');
  });

  it('exibe estado de carregamento inicial e informações do próximo jogo com meta', async () => {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    expect(text(fixture)).toContain('Carregando jogo da semana');
    httpMock.expectOne((r) => r.url === '/api/teams/team-1/games').flush({ games: [makeGame()] });
    await fixture.whenStable();
    fixture.detectChanges();
    const content = text(fixture);
    expect(content).toContain('06/02/2027');
    expect(content).toContain('20:00');
    expect(content).toContain('Arena Central');
    expect(content).toContain('R$ 200,00');
    expect(content).toContain('Faltam 3 para 8 confirmadas');
    expect(content).toContain('1 de primeira vez');
    expect(content).not.toContain('Primeira vez jogando com a gente?');
    expect((fixture.nativeElement as HTMLElement).querySelector('.welcome-block')).toBeNull();
    expect(content).toContain('Ana');
    expect(content).toContain('1ª vez');
  });

  it('"Vou jogar" atualiza contador só após resposta e "Não vou" reverte/decrementa', async () => {
    await mount([makeGame({ confirmedCount: 5 })]);
    buttonWithText(fixture, 'Vou jogar').click();
    await fixture.whenStable();
    expect(text(fixture)).toContain('5 confirmadas');
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/games/game-1/rsvp'));
    expect(post.request.body).toMatchObject({ status: 'confirmed' });
    expect(post.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    post.flush(makeGame({ confirmedCount: 6 }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('6 confirmadas');

    buttonWithText(fixture, 'Não vou').click();
    await fixture.whenStable();
    const decline = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/games/game-1/rsvp'));
    expect(decline.request.body).toMatchObject({ status: 'declined' });
    decline.flush(makeGame({ confirmedCount: 5 }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('5 confirmadas');
  });

  it('marca isFirstTime próprio no RSVP quando checkbox é marcado', async () => {
    await mount([makeGame({ confirmedCount: 5 })]);
    await checkBox(fixture, '#own-first-time');
    buttonWithText(fixture, 'Vou jogar').click();
    await fixture.whenStable();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/rsvp'));
    expect(post.request.body).toEqual({ status: 'confirmed', isFirstTime: true });
    post.flush(makeGame({ confirmedCount: 6, firstTimeCount: 2 }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('2 de primeira vez');
  });

  it('com listClosed=true bloqueia "Vou jogar", explica fechamento 48h e mantém "Não vou" funcional', async () => {
    await mount([makeGame({ listClosed: true, confirmedCount: 8 })]);
    expect(text(fixture)).toContain('Meta mínima batida');
    expect(text(fixture)).toContain('Lista fechada');
    expect(text(fixture)).toContain('48 horas');
    const attend = buttonWithText(fixture, 'Vou jogar');
    const decline = buttonWithText(fixture, 'Não vou');
    expect(attend.disabled).toBe(true);
    expect(decline.disabled).toBe(false);
    const guestBtn = buttonWithText(fixture, 'Adicionar convidada');
    expect(guestBtn.disabled).toBe(true);

    decline.click();
    await fixture.whenStable();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/rsvp'));
    expect(post.request.body).toMatchObject({ status: 'declined' });
    post.flush(makeGame({ listClosed: true, confirmedCount: 7 }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('7 confirmadas');
  });

  it('em 409 LIST_CLOSED recarrega jogo via GET e mostra mensagem clara sem contador falso', async () => {
    await mount([makeGame({ confirmedCount: 5, listClosed: false })]);
    buttonWithText(fixture, 'Vou jogar').click();
    await fixture.whenStable();
    httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/rsvp')).flush(
      { error: { code: 'LIST_CLOSED', message: 'Lista fechada' } },
      { status: 409, statusText: 'Conflict' }
    );
    await fixture.whenStable();
    const getGame = httpMock.expectOne(
      (r) => r.method === 'GET' && r.url === '/api/teams/team-1/games/game-1'
    );
    getGame.flush(makeGame({ listClosed: true, confirmedCount: 5 }));
    await fixture.whenStable();
    fixture.detectChanges();
    const alert = (fixture.nativeElement as HTMLElement).querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('48 horas');
    expect(text(fixture)).toContain('Lista fechada');
    expect(text(fixture)).toContain('5 confirmadas');
    expect(buttonWithText(fixture, 'Vou jogar').disabled).toBe(true);
  });

  it('erro 500 em presença mostra <p role="alert"> e mantém contador inalterado', async () => {
    await mount([makeGame({ confirmedCount: 5 })]);
    buttonWithText(fixture, 'Vou jogar').click();
    await fixture.whenStable();
    httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/rsvp'))
      .flush('erro', { status: 500, statusText: 'Server Error' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('p[role="alert"]')).not.toBeNull();
    expect(text(fixture)).toContain('5 confirmadas');
  });

  it('adiciona convidada com isFirstTime=true e exibe nome e selo "1ª vez" após resposta', async () => {
    await mount([makeGame({ confirmedCount: 5 })]);
    await typeInto(fixture, '#guest-name', 'Bianca');
    await checkBox(fixture, '#guest-first-time');
    buttonWithText(fixture, 'Adicionar convidada').click();
    await fixture.whenStable();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/rsvp'));
    expect(post.request.body).toEqual({ status: 'confirmed', guestName: 'Bianca', isFirstTime: true });
    post.flush(makeGame({
      confirmedCount: 6, firstTimeCount: 2,
      confirmed: [
        { rsvpId: 'r1', name: 'Ana', isFirstTime: true },
        { rsvpId: 'r-guest', userId: null, name: 'Bianca', isFirstTime: true }
      ]
    }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text(fixture)).toContain('Bianca');
    expect(text(fixture)).toContain('6 confirmadas');
    const badges = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('.first-badge'));
    expect(badges.length).toBe(2);
  });
});
