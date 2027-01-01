import { computed, provideZonelessChangeDetection, signal, WritableSignal } from '@angular/core';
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
    role: 'presidente', paymentFrequency: 'diaria', createdBy: 'user-1',
    createdAt: '2026-12-28T12:00:00Z', ...overrides
  };
}

function futureIso(days: number): string {
  return new Date(Date.now() + days * 24 * 60 * 60 * 1000).toISOString();
}

function futureLocalInput(): string {
  const d = new Date(Date.now() + 2 * 24 * 60 * 60 * 1000);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T20:00`;
}

function makeGame(overrides: Partial<Game> = {}): Game {
  return {
    id: 'game-1', teamId: 'team-1', startsAt: futureIso(7), closesAt: futureIso(5),
    venueName: 'Arena Central', rentAmountCents: 20000, listClosed: false, confirmedCount: 2,
    firstTimeCount: 0, confirmed: [], createdBy: 'user-1', createdAt: '2026-12-28T12:00:00Z', ...overrides
  };
}

describe('Jogo — criação manual no diário e integração com ProximosJogos', () => {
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
        {
          provide: AuthService,
          useValue: { getAccessToken: () => 'jwt-token', user: signal(null).asReadonly() }
        },
        {
          provide: TeamContext,
          useValue: {
            activeTeamId: teamIdSignal.asReadonly(),
            activeTeam: teamSignal.asReadonly(),
            activeRole: computed(() => teamSignal()?.role ?? null),
            teams: computed(() => (teamSignal() ? [teamSignal()!] : []))
          }
        }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
    vi.restoreAllMocks();
  });

  function el(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function text(): string {
    return el().textContent ?? '';
  }

  function buttonWithText(label: string): HTMLButtonElement {
    const found = Array.from(el().querySelectorAll('button'))
      .find((b) => b.textContent?.includes(label));
    if (!found) throw new Error(`Botão não encontrado: ${label}`);
    return found;
  }

  async function typeInto(selector: string, value: string): Promise<void> {
    const input = el().querySelector<HTMLInputElement>(selector);
    if (!input) throw new Error(`Input não encontrado: ${selector}`);
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
  }

  function flushUpcoming(teamId: string, games: Game[]): void {
    httpMock.expectOne((r) => r.method === 'GET' && r.url === `/api/teams/${teamId}/games`)
      .flush({ games });
  }

  async function flushAvulsosIfPresent(): Promise<void> {
    httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/avulsos'))
      .forEach((r) => r.flush({ avulsos: [] }));
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('converte aluguel pt-BR para centavos com validação robusta', () => {
    expect(parseRentAmountToCents('200,50')).toBe(20050);
    expect(parseRentAmountToCents('1.200,99')).toBe(120099);
    expect(parseRentAmountToCents('20.000')).toBe(2000000);
    expect(parseRentAmountToCents('200.50')).toBe(20050);
    expect(parseRentAmountToCents('-5')).toBeNull();
    expect(parseRentAmountToCents('abc')).toBeNull();
  });

  it('estado vazio do diário mostra form, cria jogo e recarrega ProximosJogos antes de fechar form', async () => {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    flushUpcoming('team-1', []);
    await fixture.whenStable();
    fixture.detectChanges();

    expect(text()).toContain('Criar jogo da semana');
    const venue = el().querySelector<HTMLInputElement>('#game-venue');
    expect(venue?.value).toBe('Arena Central');

    const localInput = futureLocalInput();
    await typeInto('#game-starts-at', localInput);
    await typeInto('#game-venue', 'Quadra do Parque');
    await typeInto('#game-rent', '250,50');
    buttonWithText('Criar jogo').click();
    await fixture.whenStable();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url === '/api/teams/team-1/games');
    expect(post.request.body).toEqual({
      startsAt: new Date(localInput).toISOString(),
      venueName: 'Quadra do Parque',
      rentAmountCents: 25050
    });
    const created = makeGame({
      id: 'game-new', venueName: 'Quadra do Parque', rentAmountCents: 25050,
      startsAt: new Date(localInput).toISOString()
    });
    post.flush(created, { status: 201, statusText: 'Created' });
    await fixture.whenStable();

    flushUpcoming('team-1', [created]);
    await fixture.whenStable();
    fixture.detectChanges();

    expect(text()).toContain('Quadra do Parque');
    expect(el().querySelector('#game-starts-at')).toBeNull();
    expect(text()).toContain('Nova data');
  });

  it('botão "Nova data" abre formulário quando existe jogo persistido e cancela', async () => {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    flushUpcoming('team-1', [makeGame()]);
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el().querySelector('#game-starts-at')).toBeNull();
    buttonWithText('Nova data').click();
    fixture.detectChanges();
    expect(el().querySelector('#game-starts-at')).not.toBeNull();
    buttonWithText('Cancelar').click();
    fixture.detectChanges();
    expect(el().querySelector('#game-starts-at')).toBeNull();
  });

  it('mudança de activeTeamId recarrega ProximosJogos do novo time', async () => {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    flushUpcoming('team-1', [makeGame({ venueName: 'Arena Central' })]);
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text()).toContain('Arena Central');

    teamSignal.set(makeTeam({ id: 'team-2', name: 'Racha Norte', venueName: 'Ginásio Norte' }));
    teamIdSignal.set('team-2');
    fixture.detectChanges();
    flushUpcoming('team-2', [makeGame({ id: 'game-2', teamId: 'team-2', venueName: 'Ginásio Norte' })]);
    await fixture.whenStable();
    fixture.detectChanges();

    expect(text()).toContain('Racha Norte');
    expect(text()).toContain('Ginásio Norte');
    expect(text()).not.toContain('Arena Central');
  });

  it('sem activeTeamId orienta escolher racha e não dispara HTTP', async () => {
    teamIdSignal.set(null);
    teamSignal.set(null);
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text()).toContain('Selecione ou crie um racha');
    httpMock.expectNone(() => true);
  });

  it('racha mensal suprime criação, Nova data, convidada e boas-vindas mesmo vindo do diário com form aberto', async () => {
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    flushUpcoming('team-1', [makeGame()]);
    await fixture.whenStable();
    fixture.detectChanges();
    buttonWithText('Nova data').click();
    await fixture.whenStable();
    expect(el().querySelector('#game-starts-at')).not.toBeNull();

    teamSignal.set(makeTeam({ paymentFrequency: 'mensal' }));
    fixture.detectChanges();
    await fixture.whenStable();
    httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/games/ensure-next'))
      .flush({ games: [makeGame()] });
    await fixture.whenStable();
    fixture.detectChanges();
    await flushAvulsosIfPresent();

    expect(el().querySelector('article.game-card .draw-trigger')?.textContent?.trim()).toBe('Sortear');
    expect(el().querySelector('app-jogo-avulsos')).not.toBeNull();
    expect(text()).not.toContain('Criar jogo da semana');
    expect(text()).not.toContain('Nova data');
    expect(text()).not.toContain('Levar convidada');
    expect(el().querySelector('.guest-form')).toBeNull();
    expect(text()).not.toContain('Primeira vez jogando com a gente');
    expect(el().querySelector('#game-starts-at')).toBeNull();
    expect(el().querySelector('#create-game-title')).toBeNull();
  });

  it('racha diária explícita mantém form de criação quando vazia e Nova data quando há jogo', async () => {
    teamSignal.set(makeTeam({ paymentFrequency: 'diaria' }));
    fixture = TestBed.createComponent(Jogo);
    fixture.detectChanges();
    flushUpcoming('team-1', [makeGame()]);
    await fixture.whenStable();
    fixture.detectChanges();

    expect(text()).not.toContain('Primeira vez jogando com a gente');
    expect(text()).toContain('Nova data');
    buttonWithText('Nova data').click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(text()).toContain('Criar jogo da semana');
    expect(el().querySelector('#game-starts-at')).not.toBeNull();
  });
});
