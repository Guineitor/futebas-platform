import { provideZonelessChangeDetection, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { STORAGE_KEYS } from '../../core/constants/storage-keys';
import { TeamContext } from '../../core/team/team-context';
import { Member, Team } from '../../core/team/team.model';
import { Rachas, parseRentAmountToCents } from './rachas';

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-a',
    name: 'Racha Âncora',
    kind: 'racha_ancora',
    weekday: 'sábado',
    startTime: '20:00',
    venueName: 'Arena Central',
    rentAmountCents: 20000,
    welcomeText: 'Chegue cedo',
    inviteCode: 'ANCHOR9',
    role: 'presidente',
    createdBy: 'user-1',
    createdAt: '2026-12-28T12:00:00Z',
    ...overrides
  };
}

const MEMBERS: Member[] = [
  { userId: 'user-1', name: 'Ana Beatriz', email: 'ana@exemplo.com', role: 'presidente', joinedAt: '2026-12-01T10:00:00Z' },
  { userId: 'user-2', name: 'Carla Souza', email: 'carla@exemplo.com', role: 'membro', joinedAt: '2026-12-02T10:00:00Z' }
];

function el<T extends Element>(fixture: ComponentFixture<unknown>, selector: string): T {
  const found = (fixture.nativeElement as HTMLElement).querySelector<T>(selector);
  if (!found) throw new Error(`Elemento não encontrado: ${selector}`);
  return found;
}

async function typeInto(fixture: ComponentFixture<unknown>, selector: string, value: string): Promise<void> {
  const input = el<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>(fixture, selector);
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await fixture.whenStable();
}

function buttonWithText(fixture: ComponentFixture<unknown>, text: string): HTMLButtonElement {
  const buttons = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('button'));
  const found = buttons.find((btn) => btn.textContent?.includes(text));
  if (!found) throw new Error(`Botão não encontrado: ${text}`);
  return found;
}

describe('Rachas', () => {
  it('converte aluguel em reais para centavos com decimais e milhar pt-BR', () => {
    expect(parseRentAmountToCents('200,50')).toBe(20050);
    expect(parseRentAmountToCents('200.50')).toBe(20050);
    expect(parseRentAmountToCents('20.000')).toBe(2000000);
    expect(parseRentAmountToCents('1.200,99')).toBe(120099);
    expect(parseRentAmountToCents('-10')).toBeNull();
  });

  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Rachas>;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      imports: [Rachas],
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
    vi.restoreAllMocks();
  });

  async function mountWithTeams(teams: Team[], members: Member[] = MEMBERS): Promise<void> {
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    httpMock.expectOne((r) => r.url === '/api/teams' && r.method === 'GET').flush({ teams });
    await new Promise((resolve) => setTimeout(resolve, 0));
    if (teams.length > 0) {
      const activeId = TestBed.inject(TeamContext).activeTeamId();
      httpMock
        .expectOne((r) => r.method === 'GET' && r.url === `/api/teams/${activeId}/members`)
        .flush({ members });
    }
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('cria racha convertendo aluguel para centavos, atualiza store imutavelmente, seta ativo e mostra membros', async () => {
    await mountWithTeams([]);
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('Você ainda não participa de um racha');

    const context = TestBed.inject(TeamContext);
    const beforeTeams = context.teams();

    await typeInto(fixture, '#team-name', 'Racha Âncora Norte');
    await typeInto(fixture, '#team-weekday', 'sábado');
    await typeInto(fixture, '#team-start-time', '19:30');
    await typeInto(fixture, '#team-venue', 'Quadra do Parque');
    await typeInto(fixture, '#team-rent', '200,50');

    el<HTMLButtonElement>(fixture, 'button[type="submit"]').click();
    await fixture.whenStable();

    const created = makeTeam({ id: 'team-created', name: 'Racha Âncora Norte', inviteCode: 'NOVO123', rentAmountCents: 20050 });
    const post = httpMock.expectOne((r) => r.url === '/api/teams' && r.method === 'POST');
    expect(post.request.body).toMatchObject({
      name: 'Racha Âncora Norte',
      kind: 'racha_ancora',
      weekday: 'sábado',
      startTime: '19:30',
      venueName: 'Quadra do Parque',
      rentAmountCents: 20050
    });
    expect(post.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    post.flush(created, { status: 201, statusText: 'Created' });

    await new Promise((resolve) => setTimeout(resolve, 0));
    httpMock.expectOne('/api/teams/team-created/members').flush({ members: MEMBERS });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(context.teams()).not.toBe(beforeTeams);
    expect(context.teams()).toHaveLength(1);
    expect(context.activeTeamId()).toBe('team-created');
    expect(context.activeRole()).toBe('presidente');
    expect(localStorage.getItem(STORAGE_KEYS.activeTeamId)).toBe('team-created');

    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('NOVO123');
    expect(text).toContain('Ana Beatriz');
    expect(text).toContain('Presidente');
    expect(text).toContain('Carla Souza');
    expect(text).toContain('Membro');
  });

  it('mostra role="alert" em join 4xx e preserva o racha ativo anterior', async () => {
    await mountWithTeams([makeTeam()]);
    const context = TestBed.inject(TeamContext);
    const teamsBefore = context.teams();
    expect(context.activeTeamId()).toBe('team-a');

    await typeInto(fixture, '#invite-code', 'CODIGO-ERRADO');
    buttonWithText(fixture, 'Entrar no racha').click();
    await fixture.whenStable();

    httpMock.expectOne((r) => r.url === '/api/teams/join' && r.method === 'POST').flush(
      { error: { code: 'INVITE_NOT_FOUND', message: 'Código de convite não encontrado.' } },
      { status: 404, statusText: 'Not Found' }
    );
    await fixture.whenStable();
    fixture.detectChanges();

    const alerts = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('[role="alert"]'));
    expect(alerts.length).toBeGreaterThan(0);
    expect(alerts.map((node) => node.textContent).join(' ')).toContain('Código de convite não encontrado');
    expect(context.activeTeamId()).toBe('team-a');
    expect(context.activeTeam()?.id).toBe('team-a');
    expect(context.teams()).toBe(teamsBefore);
    expect(localStorage.getItem(STORAGE_KEYS.activeTeamId)).toBe('team-a');
  });

  it('copia código via navigator.clipboard e mostra feedback e fallback visível em falha', async () => {
    await mountWithTeams([makeTeam()]);
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });

    buttonWithText(fixture, 'Copiar código').click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(writeText).toHaveBeenCalledWith('ANCHOR9');
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('Código copiado');

    writeText.mockRejectedValueOnce(new Error('sem permissão'));
    buttonWithText(fixture, 'Copiar código').click();
    await fixture.whenStable();
    fixture.detectChanges();

    const fallback = el<HTMLElement>(fixture, '.fallback-text');
    expect(fallback.textContent).toContain('ANCHOR9');
  });
});
