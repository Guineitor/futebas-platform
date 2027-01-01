import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Team } from '../../../core/team/team.model';
import { formatTeamKind } from './racha-detail';
import { RachaDetail } from './racha-detail';
import type { ExternalParticipant, TeamWithBallHolder } from './racha-detail.model';

const TEAM: TeamWithBallHolder = {
  id: 'team-1',
  name: 'Meu Racha',
  kind: 'racha_ancora',
  weekday: 'sábado',
  startTime: '18:00',
  venueName: 'Quadra Central',
  rentAmountCents: 24000,
  welcomeText: '',
  inviteCode: 'ABC123',
  role: 'presidente',
  createdBy: 'u1',
  createdAt: '2026-01-01T00:00:00Z',
  paymentFrequency: 'mensal',
  paymentDueDay: 10,
  ballHolder: { kind: 'member', id: 'u1', name: 'Ana' },
};

const DAILY_TEAM: TeamWithBallHolder = {
  ...TEAM,
  paymentFrequency: 'diaria',
  paymentDueDay: null,
};

function makeExternal(id: string, nickname: string): ExternalParticipant {
  return {
    id,
    teamId: 'team-1',
    nickname,
    active: true,
    createdAt: '2026-01-01T00:00:00Z',
  };
}

describe('RachaDetail', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<RachaDetail>;

  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [RachaDetail],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
    vi.restoreAllMocks();
  });

  async function createExpanded(
    team: TeamWithBallHolder = TEAM,
    canEditBall = false,
    externals: ExternalParticipant[] = [],
  ): Promise<void> {
    fixture = TestBed.createComponent(RachaDetail);
    fixture.componentRef.setInput('team', team);
    fixture.componentRef.setInput('canEditBall', canEditBall);
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/members').flush({
      members: [{ userId: 'u1', name: 'Ana', email: 'a@a.com', role: 'presidente' }],
    });
    httpMock.expectOne('/api/teams/team-1/externals').flush({ externals });
    await fixture.whenStable();
    const toggle = fixture.nativeElement.querySelector('.detail-toggle') as HTMLButtonElement;
    toggle.click();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function flushExternalReload(externals: ExternalParticipant[]): Promise<void> {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/externals').flush({ externals });
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('começa recolhido com aria-expanded=false, sem corpo, e não chama HTTP com id vazio', async () => {
    fixture = TestBed.createComponent(RachaDetail);
    fixture.componentRef.setInput('team', TEAM);
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/members').flush({ members: [] });
    httpMock.expectOne('/api/teams/team-1/externals').flush({ externals: [] });
    await fixture.whenStable();

    const toggle = fixture.nativeElement.querySelector('.detail-toggle') as HTMLButtonElement;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(toggle.getAttribute('aria-controls')).toBe('racha-detail-body');
    expect(fixture.nativeElement.querySelector('#racha-detail-body')).toBeNull();

    const emptyFixture = TestBed.createComponent(RachaDetail);
    emptyFixture.componentRef.setInput('team', { ...TEAM, id: '' });
    emptyFixture.detectChanges();
    await emptyFixture.whenStable();
    httpMock.expectNone((req) => req.url.startsWith('/api/teams//'));
  });

  it('expandido no mensal mostra dados/config sem bola nem externos, e na diária exibe bola e externos', async () => {
    fixture = TestBed.createComponent(RachaDetail);
    fixture.componentRef.setInput('team', { ...TEAM, expectedMembers: 20, memberMonthlyFeeCents: 5000 });
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-1/members').flush({ members: [] });
    httpMock.expectOne('/api/teams/team-1/externals').flush({ externals: [makeExternal('ext-1', 'Bia')] });
    await fixture.whenStable();

    const toggle = fixture.nativeElement.querySelector('.detail-toggle') as HTMLButtonElement;
    expect(toggle.textContent?.trim()).toBe('Detalhe do racha');
    toggle.click();
    await fixture.whenStable();
    fixture.detectChanges();

    const body = fixture.nativeElement.querySelector('#racha-detail-body') as HTMLElement;
    expect(body).not.toBeNull();
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(body.textContent).toContain('Meu Racha');
    expect(body.textContent).toContain('Racha âncora');
    expect(body.textContent).toContain('Sábado');
    expect(body.textContent).toContain('Dia de vencimento');
    expect(body.querySelector('.detail-modality')?.textContent).toContain('Modalidade:');
    expect(body.querySelector('.monthly-details')?.textContent).toContain('Expectativa de mensalistas: 20');
    expect(body.querySelector('app-team-config-panel')).not.toBeNull();
    expect(body.querySelector('.ball-section')).toBeNull();
    expect(body.textContent).not.toContain('Quem tá com a bola');
    expect(body.querySelector('.externals-section')).toBeNull();
    expect(body.querySelector('#external-nickname')).toBeNull();
    expect(body.textContent).not.toContain('Salvar bola');
    expect(body.querySelector('[role="status"]')).toBeNull();
    expect(formatTeamKind('coletivo')).toBe('Coletivo');

    fixture.componentRef.setInput('team', {
      ...DAILY_TEAM,
      kind: 'coletivo',
      ballHolder: null,
    });
    fixture.componentRef.setInput('canEditBall', true);
    await fixture.whenStable();
    fixture.detectChanges();
    expect(body.textContent).toContain('Por pelada (diária)');
    expect(body.textContent).not.toContain('Dia de vencimento');
    expect(body.querySelector('.ball-section')).not.toBeNull();
    expect(body.querySelector('.externals-section')).not.toBeNull();
    expect(body.querySelector('label[for="ball-holder-select"]')?.textContent).toContain(
      'Escolher quem fica com a bola',
    );
    expect(body.querySelector('.ball-current')?.textContent).toContain('Ninguém definido');
  });

  it('membro com canEditBall=false na diária só lê a bola, mas vê gestão de externos', async () => {
    await createExpanded(DAILY_TEAM, false, [makeExternal('ext-1', 'Bia')]);
    const body = fixture.nativeElement.querySelector('#racha-detail-body') as HTMLElement;
    expect(body.querySelector('.ball-section')).not.toBeNull();
    expect(body.querySelector('.externals-section')).not.toBeNull();
    expect(body.querySelector('select')).toBeNull();
    const buttons = Array.from(body.querySelectorAll('button')) as HTMLButtonElement[];
    expect(buttons.some((button) => button.textContent?.trim() === 'Salvar bola')).toBe(false);
    expect(buttons.some((button) => button.textContent?.trim() === 'Remover')).toBe(true);
  });

  it('salva bola de member, external e limpa enviando XOR e refletindo resposta na diária', async () => {
    await createExpanded(DAILY_TEAM, true, [makeExternal('ext-1', 'Bia')]);
    const select = fixture.nativeElement.querySelector('select') as HTMLSelectElement;
    const saveButton = Array.from(
      fixture.nativeElement.querySelectorAll('button[type="submit"]') as HTMLButtonElement[],
    ).find((button) => button.textContent?.includes('Salvar bola')) as HTMLButtonElement;

    select.value = 'member:u1';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    await fixture.whenStable();
    saveButton.click();
    await fixture.whenStable();
    const memberPatch = httpMock.expectOne('/api/teams/team-1/ball-holder');
    expect(memberPatch.request.method).toBe('PATCH');
    expect(memberPatch.request.body).toEqual({ userId: 'u1', externalId: null });
    memberPatch.flush({ ...TEAM, ballHolder: { kind: 'member', id: 'u1', name: 'Ana Confirmada' } });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Ana Confirmada');
    expect(fixture.nativeElement.querySelector('[role="status"]')?.textContent).toContain(
      'Responsável pela bola atualizado',
    );

    select.value = 'external:ext-1';
    select.dispatchEvent(new Event('input', { bubbles: true }));
    select.dispatchEvent(new Event('change', { bubbles: true }));
    await fixture.whenStable();
    saveButton.click();
    await fixture.whenStable();
    const externalPatch = httpMock.expectOne('/api/teams/team-1/ball-holder');
    expect(externalPatch.request.body).toEqual({ userId: null, externalId: 'ext-1' });
    externalPatch.flush({ ...TEAM, ballHolder: { kind: 'external', id: 'ext-1', name: 'Bia Bola' } });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Bia Bola');

    select.value = '';
    select.dispatchEvent(new Event('input', { bubbles: true }));
    select.dispatchEvent(new Event('change', { bubbles: true }));
    await fixture.whenStable();
    saveButton.click();
    await fixture.whenStable();
    const clearPatch = httpMock.expectOne('/api/teams/team-1/ball-holder');
    expect(clearPatch.request.body).toEqual({ userId: null, externalId: null });
    clearPatch.flush({ ...TEAM, ballHolder: null });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Ninguém definido');

    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();
    saveButton.click();
    await fixture.whenStable();
    httpMock.expectOne('/api/teams/team-1/ball-holder').flush(
      { code: 'FORBIDDEN' },
      { status: 403, statusText: 'Forbidden' },
    );
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')).not.toBeNull();
  });

  it('trocar de racha ignora override anterior, limpa erro e recarrega listas', async () => {
    await createExpanded(DAILY_TEAM, true, []);
    fixture.componentRef.setInput('team', { ...DAILY_TEAM, id: 'team-2', name: 'Outro Racha', ballHolder: null });
    fixture.detectChanges();
    httpMock.expectOne('/api/teams/team-2/members').flush({ members: [] });
    httpMock.expectOne('/api/teams/team-2/externals').flush({ externals: [] });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.ball-current')?.textContent).toContain('Ninguém definido');
  });

  it('adiciona externo na diária com trim emitindo externalsChanged, valida vazio e trata 409', async () => {
    await createExpanded(DAILY_TEAM, false, []);
    let emitted = 0;
    fixture.componentInstance.externalsChanged.subscribe(() => emitted++);

    const input = fixture.nativeElement.querySelector('#external-nickname') as HTMLInputElement;
    input.value = '   ';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.dispatchEvent(new Event('blur'));
    await fixture.whenStable();
    (fixture.nativeElement.querySelector('.external-form button[type="submit"]') as HTMLButtonElement).click();
    await fixture.whenStable();
    httpMock.expectNone((req) => req.method === 'POST');

    input.value = '  Carlinhos  ';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    (fixture.nativeElement.querySelector('.external-form button[type="submit"]') as HTMLButtonElement).click();
    await fixture.whenStable();
    const post = httpMock.expectOne('/api/teams/team-1/externals');
    expect(post.request.body).toEqual({ nickname: 'Carlinhos' });
    post.flush(makeExternal('ext-2', 'Carlinhos'), { status: 201, statusText: 'Created' });
    await flushExternalReload([makeExternal('ext-2', 'Carlinhos')]);
    expect(emitted).toBe(1);
    expect(fixture.nativeElement.textContent).toContain('Carlinhos');
    expect((fixture.nativeElement.querySelector('#external-nickname') as HTMLInputElement).value).toBe('');

    input.value = 'Carlinhos';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    (fixture.nativeElement.querySelector('.external-form button[type="submit"]') as HTMLButtonElement).click();
    await fixture.whenStable();
    httpMock
      .expectOne('/api/teams/team-1/externals')
      .flush({ code: 'EXTERNAL_EXISTS' }, { status: 409, statusText: 'Conflict' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="alert"]')).not.toBeNull();
    expect(emitted).toBe(1);
  });

  it('remove externo na diária com qualquer papel, emite mudança e abre convite wa.me sem telefone', async () => {
    await createExpanded(DAILY_TEAM, false, [makeExternal('ext-1', 'Bia')]);
    let emitted = 0;
    fixture.componentInstance.externalsChanged.subscribe(() => emitted++);
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);

    const inviteButton = fixture.nativeElement.querySelector(
      'button[aria-label="Convidar Bia para o Futebas"]',
    ) as HTMLButtonElement;
    expect(inviteButton).not.toBeNull();
    expect(inviteButton.getAttribute('title')).toBe('Convidar para o Futebas');
    inviteButton.click();
    expect(openSpy).toHaveBeenCalledTimes(1);
    const [url, target, features] = openSpy.mock.calls[0];
    expect(String(url).startsWith('https://wa.me/?text=')).toBe(true);
    expect(String(url)).not.toMatch(/wa\.me\/\d/);
    expect(decodeURIComponent(String(url))).toContain('ABC123');
    expect(decodeURIComponent(String(url))).toContain(window.location.origin);
    expect(target).toBe('_blank');
    expect(features).toBe('noopener');

    const removeButton = fixture.nativeElement.querySelector(
      'button[aria-label="Remover Bia"]',
    ) as HTMLButtonElement;
    removeButton.click();
    await fixture.whenStable();
    const del = httpMock.expectOne('/api/teams/team-1/externals/ext-1');
    expect(del.request.method).toBe('DELETE');
    del.flush(null, { status: 204, statusText: 'No Content' });
    await flushExternalReload([]);
    expect(emitted).toBe(1);
    expect(fixture.nativeElement.textContent).not.toContain('Bia');
  });
});
