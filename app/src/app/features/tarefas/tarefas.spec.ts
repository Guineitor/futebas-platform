import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Tarefas } from './tarefas';
import { Task, TaskKind } from './tarefas.model';

const KINDS: TaskKind[] = ['bola', 'coletes', 'pagar_aluguel', 'levar_caixa', 'sumula'];
const TITLES = [
  'Levar a bola',
  'Levar coletes',
  'Pagar/entregar o aluguel no campo',
  'Levar o caixa do racha',
  'Fazer a lista/súmula de presença'
];
const MEMBERS = [
  { userId: 'user-1', name: 'Ana', email: 'a@b.c', role: 'membro', joinedAt: '2026-01-01' },
  { userId: 'user-2', name: 'Bia', email: 'b@b.c', role: 'membro', joinedAt: '2026-01-01' }
];

function task(index: number, gameId = 'game-1'): Task {
  return {
    id: `task-${index}`,
    teamId: 'team-1',
    gameId,
    kind: KINDS[index % KINDS.length],
    status: 'open',
    assigneeId: null,
    assigneeName: null,
    dueDate: '2026-12-30',
    updatedAt: '2026-12-28T10:00:00Z'
  };
}

function button(root: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find(
    (item) => item.textContent?.trim() === text
  );
}

describe('Tarefas', () => {
  let httpMock: HttpTestingController;
  const activeTeamId = signal<string | null>('team-1');

  beforeEach(() => {
    activeTeamId.set('team-1');
    TestBed.configureTestingModule({
      imports: [Tarefas],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: AuthService,
          useValue: {
            user: signal({ id: 'user-1', email: 'a@b.c', name: 'Ana', provider: 'email' }).asReadonly(),
            getAccessToken: () => 'token'
          }
        },
        { provide: TeamContext, useValue: { activeTeamId: activeTeamId.asReadonly() } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => httpMock.verify());

  async function settle(): Promise<void> {
    await Promise.resolve();
    await Promise.resolve();
  }

  async function flushTasks(
    gameId = 'game-1',
    tasks = KINDS.map((_, i) => task(i, gameId))
  ): Promise<void> {
    await settle();
    const tasksReq = httpMock.expectOne(`/api/teams/team-1/games/${gameId}/tasks`);
    expect(tasksReq.request.headers.get('Authorization')).toBe('Bearer token');
    tasksReq.flush({ gameId, tasks });
    httpMock
      .match('/api/teams/team-1/members')
      .filter((req) => !req.cancelled)
      .forEach((req) => req.flush({ members: MEMBERS }));
  }

  it('carrega por gameId e renderiza os títulos, responsáveis e apoio', async () => {
    const fixture = TestBed.createComponent(Tarefas);
    fixture.componentRef.setInput('gameId', 'game-1');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Carregando tarefas');
    await flushTasks();
    await fixture.whenStable();
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent as string;
    for (const title of TITLES) expect(text).toContain(title);
    expect(text).toContain('Ninguém assumiu ainda');
    expect(text).toContain('Tarefas mudam toda semana: assumir uma tarefa não muda seu papel no racha.');
  });

  it('busca próximo jogo quando input é null', async () => {
    const fixture = TestBed.createComponent(Tarefas);
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/games?upcoming=true').flush({ games: [{ id: 'game-next' }] });
    await flushTasks('game-next');
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Levar a bola');
  });

  it('recarrega quando o input gameId muda', async () => {
    const fixture = TestBed.createComponent(Tarefas);
    fixture.componentRef.setInput('gameId', 'game-1');
    fixture.detectChanges();
    await flushTasks();
    await fixture.whenStable();
    fixture.componentRef.setInput('gameId', 'game-2');
    fixture.detectChanges();
    await flushTasks('game-2', [task(0, 'game-2')]);
    await fixture.whenStable();
    expect(fixture.componentInstance.store.activeGameId()).toBe('game-2');
  });

  it('orienta criar jogo quando games está vazio', async () => {
    const fixture = TestBed.createComponent(Tarefas);
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/games?upcoming=true').flush({ games: [] });
    await settle();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      'Crie o jogo da semana primeiro para organizar as tarefas.'
    );
    httpMock.expectNone('/api/teams/team-1/games/null/tasks');
  });

  it('estado vazio chama POST idempotente e mostra os 5 títulos', async () => {
    const fixture = TestBed.createComponent(Tarefas);
    fixture.componentRef.setInput('gameId', 'game-1');
    fixture.detectChanges();
    await flushTasks('game-1', []);
    await fixture.whenStable();
    fixture.detectChanges();
    const prepare = button(fixture.nativeElement, 'Preparar tarefas deste jogo');
    expect(prepare).toBeTruthy();
    prepare?.click();
    const req = httpMock.expectOne('/api/teams/team-1/games/game-1/tasks');
    expect(req.request.method).toBe('POST');
    req.flush({ gameId: 'game-1', tasks: KINDS.map((_, i) => task(i)) });
    await fixture.whenStable();
    fixture.detectChanges();
    for (const title of TITLES) expect(fixture.nativeElement.textContent).toContain(title);
  });

  it('erro de carga mostra alert e botão Tentar novamente recarrega', async () => {
    const fixture = TestBed.createComponent(Tarefas);
    fixture.componentRef.setInput('gameId', 'game-err');
    fixture.detectChanges();
    await settle();
    httpMock
      .expectOne('/api/teams/team-1/games/game-err/tasks')
      .flush({ message: 'erro' }, { status: 500, statusText: 'Server Error' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')).toBeTruthy();
    button(fixture.nativeElement, 'Tentar novamente')?.click();
    await flushTasks('game-err', [task(0, 'game-err')]);
    await fixture.whenStable();
    expect(fixture.componentInstance.store.errorMessage()).toBe('');
  });

  it('não dispara HTTP quando activeTeamId é null', async () => {
    activeTeamId.set(null);
    const fixture = TestBed.createComponent(Tarefas);
    fixture.detectChanges();
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Selecione ou crie um racha');
    httpMock.expectNone(() => true);
  });
});
