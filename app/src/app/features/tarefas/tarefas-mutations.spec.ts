import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Tarefas } from './tarefas';
import { Task, TaskStatus } from './tarefas.model';

const MEMBERS = [
  { userId: 'user-1', name: 'Ana', email: 'a@b.c', role: 'membro', joinedAt: '2026-01-01' },
  { userId: 'user-2', name: 'Bia', email: 'b@b.c', role: 'membro', joinedAt: '2026-01-01' }
];

function task(id: string, status: TaskStatus = 'open', assigneeId: string | null = null): Task {
  return {
    id,
    teamId: 'team-1',
    gameId: 'game-1',
    kind: 'bola',
    status,
    assigneeId,
    assigneeName: assigneeId === 'user-2' ? 'Bia' : assigneeId === 'user-1' ? 'Ana' : null,
    dueDate: '2026-12-30',
    updatedAt: '2026-12-28T10:00:00Z'
  };
}

function findButton(root: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find(
    (button) => button.textContent?.trim() === text
  );
}

describe('Tarefas — ações e contrato HTTP', () => {
  let httpMock: HttpTestingController;

  beforeEach(() => {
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
        {
          provide: TeamContext,
          useValue: { activeTeamId: signal<string | null>('team-1').asReadonly() }
        }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => httpMock.verify());

  async function mount(tasks: Task[]): Promise<ReturnType<typeof TestBed.createComponent<Tarefas>>> {
    const fixture = TestBed.createComponent(Tarefas);
    fixture.componentRef.setInput('gameId', 'game-1');
    fixture.detectChanges();
    await Promise.resolve();
    await Promise.resolve();
    httpMock
      .expectOne('/api/teams/team-1/games/game-1/tasks')
      .flush({ gameId: 'game-1', tasks });
    httpMock.expectOne('/api/teams/team-1/members').flush({ members: MEMBERS });
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture;
  }

  it('Eu levo usa AuthService.user().id, atualiza imutavelmente e trava duplo envio', async () => {
    const original = task('task-1');
    const fixture = await mount([original]);
    const beforeList = fixture.componentInstance.store.tasks();
    const button = findButton(fixture.nativeElement, 'Eu levo');
    expect(button?.disabled).toBe(false);
    button?.click();
    button?.click();
    const req = httpMock.expectOne('/api/teams/team-1/tasks/task-1');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body).toEqual({ assigneeId: 'user-1', status: 'open' });
    const updated = { ...original, assigneeId: 'user-1', assigneeName: 'Ana' };
    req.flush(updated);
    await fixture.whenStable();
    fixture.detectChanges();
    const afterList = fixture.componentInstance.store.tasks();
    expect(afterList).not.toBe(beforeList);
    expect(afterList[0]).toBe(updated);
    expect(fixture.nativeElement.textContent).toContain('Ana');
  });

  it('faz open → done → confirmed atualizando badge e computed counts', async () => {
    const fixture = await mount([task('task-1', 'open', 'user-1')]);
    expect(fixture.componentInstance.store.pendingCount()).toBe(1);
    findButton(fixture.nativeElement, 'Marquei como feito')?.click();
    const first = httpMock.expectOne('/api/teams/team-1/tasks/task-1');
    expect(first.request.body).toEqual({ status: 'done' });
    first.flush(task('task-1', 'done', 'user-1'));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Concluído');
    expect(findButton(fixture.nativeElement, 'Confirmar')).toBeTruthy();

    findButton(fixture.nativeElement, 'Confirmar')?.click();
    const second = httpMock.expectOne('/api/teams/team-1/tasks/task-1');
    expect(second.request.body).toEqual({ status: 'confirmed' });
    second.flush(task('task-1', 'confirmed', 'user-1'));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Confirmado');
    expect(fixture.componentInstance.store.pendingCount()).toBe(0);
    expect(fixture.componentInstance.store.confirmedCount()).toBe(1);
    expect(findButton(fixture.nativeElement, 'Eu levo')).toBeUndefined();
  });

  it('select troca para Member.userId e Libera com assigneeId null', async () => {
    const fixture = await mount([task('task-1', 'open', 'user-1')]);
    const select = fixture.nativeElement.querySelector('select') as HTMLSelectElement;
    expect(fixture.nativeElement.querySelector(`label[for="${select.id}"]`)).toBeTruthy();
    select.value = 'user-2';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    const changeReq = httpMock.expectOne('/api/teams/team-1/tasks/task-1');
    expect(changeReq.request.body).toEqual({ assigneeId: 'user-2', status: 'open' });
    changeReq.flush(task('task-1', 'open', 'user-2'));
    await fixture.whenStable();
    fixture.detectChanges();

    const nextSelect = fixture.nativeElement.querySelector('select') as HTMLSelectElement;
    nextSelect.value = '';
    nextSelect.dispatchEvent(new Event('change', { bubbles: true }));
    const releaseReq = httpMock.expectOne('/api/teams/team-1/tasks/task-1');
    expect(releaseReq.request.body).toEqual({ assigneeId: null, status: 'open' });
    releaseReq.flush(task('task-1'));
    await fixture.whenStable();
  });

  it('422 ASSIGNEE_NOT_MEMBER no select mostra alert e mantém estado anterior', async () => {
    const original = task('task-1', 'open', 'user-1');
    const fixture = await mount([original]);
    const select = fixture.nativeElement.querySelector('select') as HTMLSelectElement;
    select.value = 'user-2';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    httpMock.expectOne('/api/teams/team-1/tasks/task-1').flush(
      { error: { code: 'ASSIGNEE_NOT_MEMBER', message: 'fora do racha' } },
      { status: 422, statusText: 'Unprocessable Entity' }
    );
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')?.textContent).toContain('membro');
    expect(fixture.componentInstance.store.tasks()[0]).toBe(original);
    expect(fixture.nativeElement.textContent).toContain('Responsável: Ana');
  });

  it('500 e 422 ASSIGNEE_REQUIRED preservam tarefa sem GET extra', async () => {
    const original = task('task-1');
    const fixture = await mount([original]);
    findButton(fixture.nativeElement, 'Marquei como feito')?.click();
    httpMock.expectOne('/api/teams/team-1/tasks/task-1').flush(
      { error: { code: 'ASSIGNEE_REQUIRED', message: 'sem responsável' } },
      { status: 422, statusText: 'Unprocessable Entity' }
    );
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')?.textContent).toContain('responsável');
    expect(fixture.componentInstance.store.tasks()[0]).toBe(original);

    findButton(fixture.nativeElement, 'Marquei como feito')?.click();
    httpMock.expectOne('/api/teams/team-1/tasks/task-1').flush(
      { error: { code: 'INTERNAL', message: 'falha' } },
      { status: 500, statusText: 'Server Error' }
    );
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')).toBeTruthy();
    expect(fixture.componentInstance.store.tasks()[0]?.status).toBe('open');
  });
});
