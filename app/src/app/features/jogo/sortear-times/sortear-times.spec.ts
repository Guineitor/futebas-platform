import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthService } from '../../../core/auth/auth.service';
import { TeamContext } from '../../../core/team/team-context';
import { NEXT_GROUP_REMINDER, buildTeamsWhatsappMessage } from './draw-teams';
import { SortearTimes } from './sortear-times';

const STARTS_AT = new Date(2027, 0, 12, 20, 0).toISOString();
const originalClipboard = Object.getOwnPropertyDescriptor(globalThis.navigator, 'clipboard');

interface AvulsoPayload {
  name: string;
  status: string;
}

function buttonByText(root: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find(
    (button) => button.textContent?.trim() === text
  );
}

function mockClipboard(writeText: (text: string) => Promise<void>): void {
  Object.defineProperty(globalThis.navigator, 'clipboard', {
    configurable: true,
    value: { writeText }
  });
}

describe('SortearTimes', () => {
  let fixture: ReturnType<typeof TestBed.createComponent<SortearTimes>>;
  let httpMock: HttpTestingController;
  const activeTeamId = signal<string | null>('team-1');

  beforeEach(() => {
    activeTeamId.set('team-1');
    TestBed.configureTestingModule({
      imports: [SortearTimes],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'token' } },
        { provide: TeamContext, useValue: { activeTeamId: activeTeamId.asReadonly() } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(SortearTimes);
    fixture.componentRef.setInput('gameId', 'game-1');
    fixture.detectChanges();
  });

  afterEach(() => {
    httpMock.verify();
    vi.restoreAllMocks();
    if (originalClipboard) {
      Object.defineProperty(globalThis.navigator, 'clipboard', originalClipboard);
    }
  });

  function root(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  async function openAndFlush(
    confirmedNames: string[],
    avulsos: AvulsoPayload[] = [],
    gameId = 'game-1'
  ): Promise<void> {
    buttonByText(root(), 'Sortear times')?.click();
    fixture.detectChanges();
    await fixture.whenStable();

    const gameReq = httpMock.expectOne(`/api/teams/team-1/games/${gameId}`);
    expect(gameReq.request.method).toBe('GET');
    expect(gameReq.request.headers.get('Authorization')).toBe('Bearer token');
    const avulsosReq = httpMock.expectOne(`/api/teams/team-1/games/${gameId}/avulsos`);
    expect(avulsosReq.request.method).toBe('GET');

    gameReq.flush({
      startsAt: STARTS_AT,
      confirmed: confirmedNames.map((name) => ({ name }))
    });
    avulsosReq.flush({ avulsos });
    fixture.detectChanges();
    await fixture.whenStable();
  }

  it('carrega lazy apenas na abertura, junta confirmados e todos os avulsos e default é 5', async () => {
    expect(httpMock.match(() => true)).toHaveLength(0);

    await openAndFlush(
      ['Ana', 'Bia', 'Carla'],
      [
        { name: 'Avulsa Pendente', status: 'PENDING' },
        { name: 'Avulsa Paga', status: 'PAID' }
      ]
    );

    const dialog = root().querySelector('[role="dialog"]');
    expect(dialog).not.toBeNull();
    expect(dialog?.getAttribute('aria-modal')).toBe('true');
    expect(dialog?.getAttribute('aria-labelledby')).toBe('sortear-times-title');
    expect(dialog?.textContent).toContain('Participantes: 5');

    const select = root().querySelector<HTMLSelectElement>('#draw-team-size');
    expect(select?.value).toBe('5');
    expect(root().querySelector('label[for="draw-team-size"]')?.textContent).toBe('Tamanho do time');
    expect(root().querySelector('svg[lucideShuffle]')).not.toBeNull();
    expect(buttonByText(root(), 'Sortear')).toBeDefined();
    httpMock.expectNone((req) => req.method !== 'GET');
  });

  it('trocar tamanho não sorteia sozinho; clicar em Sortear gera grupos de 4 e Próximo', async () => {
    await openAndFlush(Array.from({ length: 9 }, (_, i) => `Confirmado ${i + 1}`), [
      { name: 'Avulsa P', status: 'PENDING' },
      { name: 'Avulsa Q', status: 'PAID' }
    ]);

    const select = root().querySelector<HTMLSelectElement>('#draw-team-size');
    expect(select).not.toBeNull();
    select!.value = '4';
    select!.dispatchEvent(new Event('input', { bubbles: true }));
    select!.dispatchEvent(new Event('change', { bubbles: true }));
    fixture.detectChanges();
    await fixture.whenStable();

    expect(root().querySelector('.draw-results')).toBeNull();

    buttonByText(root(), 'Sortear')?.click();
    fixture.detectChanges();
    await fixture.whenStable();

    const teamCards = Array.from(root().querySelectorAll('.draw-team-card'));
    expect(teamCards).toHaveLength(2);
    teamCards.forEach((card, index) => {
      expect(card.querySelector('h3')?.textContent).toBe(`Time ${index + 1}`);
      expect(card.querySelectorAll('li')).toHaveLength(4);
    });
    const nextGroup = root().querySelector('.draw-next-group');
    expect(nextGroup?.querySelector('h3')?.textContent).toBe('Próximo');
    expect(nextGroup?.querySelector('p')?.textContent).toContain(NEXT_GROUP_REMINDER);
    expect(nextGroup?.querySelectorAll('li')).toHaveLength(3);

    const allNames = Array.from(root().querySelectorAll('.draw-results li')).map((li) => li.textContent);
    expect(allNames).toContain('Avulsa P');
    expect(allNames).toContain('Avulsa Q');
    expect(new Set(allNames).size).toBe(11);
  });

  it('oculta bloco Próximo quando sobra é zero e Re-sortear gera novo resultado', async () => {
    await openAndFlush(Array.from({ length: 10 }, (_, i) => `Jogadora ${i + 1}`));

    const randomSpy = vi.spyOn(Math, 'random').mockReturnValue(0.99);
    buttonByText(root(), 'Sortear')?.click();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(root().querySelector('.draw-next-group')).toBeNull();
    const firstResult = fixture.componentInstance.result();
    expect(firstResult).not.toBeNull();

    const rerollButton = buttonByText(root(), 'Re-sortear');
    expect(rerollButton).toBeDefined();
    randomSpy.mockReturnValue(0.42);
    rerollButton?.click();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(fixture.componentInstance.result()).not.toBe(firstResult);
    expect(fixture.componentInstance.result()).not.toEqual(firstResult);
  });

  it('Envia no WhatsApp com URL wa.me e texto decodificado igual ao esperado', async () => {
    await openAndFlush(['Ana', 'Bia', 'Carla', 'Duda'], [{ name: 'Avulsa Sônia', status: 'PENDING' }]);
    const openSpy = vi.spyOn(globalThis, 'open').mockImplementation(() => null);

    buttonByText(root(), 'Sortear')?.click();
    fixture.detectChanges();
    buttonByText(root(), 'Enviar no WhatsApp')?.click();

    expect(openSpy).toHaveBeenCalledTimes(1);
    const [url, target, features] = openSpy.mock.calls[0];
    expect(target).toBe('_blank');
    expect(features).toBe('noopener');
    expect(url).toMatch(/^https:\/\/wa\.me\/\?text=/);
    const decoded = decodeURIComponent(String(url).split('?text=')[1]);
    const current = fixture.componentInstance.result();
    expect(current).not.toBeNull();
    expect(decoded).toBe(buildTeamsWhatsappMessage(current!, STARTS_AT));
    expect(decoded).toContain('• Avulsa Sônia');
    httpMock.expectNone((req) => req.method !== 'GET');
  });

  it('Copiar texto chama clipboard.writeText com texto exato e mostra Texto copiado', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    mockClipboard(writeText);
    await openAndFlush(['Ana', 'Bia', 'Carla', 'Duda'], [{ name: 'Avulsa C', status: 'PAID' }]);

    buttonByText(root(), 'Sortear')?.click();
    fixture.detectChanges();
    buttonByText(root(), 'Copiar texto')?.click();
    await fixture.whenStable();
    fixture.detectChanges();

    const current = fixture.componentInstance.result();
    expect(writeText).toHaveBeenCalledWith(buildTeamsWhatsappMessage(current!, STARTS_AT));
    expect(root().querySelector('[role="status"]')?.textContent).toContain('Texto copiado');
  });

  it('mostra fallback com texto completo quando cópia falha, sem lançar exceção', async () => {
    mockClipboard(vi.fn().mockRejectedValue(new Error('clipboard bloqueado')));
    await openAndFlush(['Ana', 'Bia', 'Carla', 'Duda']);

    buttonByText(root(), 'Sortear')?.click();
    fixture.detectChanges();
    buttonByText(root(), 'Copiar texto')?.click();
    await fixture.whenStable();
    fixture.detectChanges();

    const textarea = root().querySelector<HTMLTextAreaElement>('textarea[readonly]');
    expect(textarea).not.toBeNull();
    const current = fixture.componentInstance.result();
    expect(textarea?.value).toBe(buildTeamsWhatsappMessage(current!, STARTS_AT));
  });

  it('0 participantes mostra mensagem amigável e impede sorteio, envio e cópia', async () => {
    await openAndFlush([], []);
    expect(root().textContent).toContain(
      'Nenhum participante confirmado ou avulso até o momento para sortear.'
    );

    const sortButton = buttonByText(root(), 'Sortear');
    const whatsappButton = buttonByText(root(), 'Enviar no WhatsApp');
    const copyButton = buttonByText(root(), 'Copiar texto');
    expect(sortButton?.disabled).toBe(true);
    expect(whatsappButton?.disabled).toBe(true);
    expect(copyButton?.disabled).toBe(true);

    sortButton?.click();
    fixture.componentInstance.runDraw();
    fixture.detectChanges();
    expect(fixture.componentInstance.result()).toBeNull();
    expect(root().querySelector('.draw-results')).toBeNull();
  });

  it('erro exibe role=alert e Tentar novamente recarrega sem fechar modal', async () => {
    buttonByText(root(), 'Sortear times')?.click();
    fixture.detectChanges();
    await fixture.whenStable();

    httpMock
      .expectOne('/api/teams/team-1/games/game-1/avulsos')
      .flush({ avulsos: [{ name: 'Avulsa' }] });
    httpMock
      .expectOne('/api/teams/team-1/games/game-1')
      .flush('falha', { status: 500, statusText: 'Internal Server Error' });
    fixture.detectChanges();
    await fixture.whenStable();

    expect(root().querySelector('[role="alert"]')).not.toBeNull();
    expect(buttonByText(root(), 'Sortear')).toBeUndefined();

    buttonByText(root(), 'Tentar novamente')?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    httpMock
      .expectOne('/api/teams/team-1/games/game-1')
      .flush({ startsAt: STARTS_AT, confirmed: [{ name: 'Ana' }] });
    httpMock
      .expectOne('/api/teams/team-1/games/game-1/avulsos')
      .flush({ avulsos: [{ name: 'Bia' }] });
    fixture.detectChanges();
    await fixture.whenStable();

    expect(root().querySelector('[role="alert"]')).toBeNull();
    expect(root().textContent).toContain('Participantes: 2');
  });

  it('recarrega quando gameId muda com modal aberto e fecha por Fechar ou Esc', async () => {
    await openAndFlush(['Ana', 'Bia'], []);

    fixture.componentRef.setInput('gameId', 'game-2');
    fixture.detectChanges();
    await fixture.whenStable();
    httpMock
      .expectOne('/api/teams/team-1/games/game-2')
      .flush({ startsAt: STARTS_AT, confirmed: [{ name: 'Carla' }] });
    httpMock
      .expectOne('/api/teams/team-1/games/game-2/avulsos')
      .flush({ avulsos: [{ name: 'Duda' }] });
    fixture.detectChanges();
    await fixture.whenStable();
    expect(root().textContent).toContain('Participantes: 2');

    buttonByText(root(), 'Fechar')?.click();
    fixture.detectChanges();
    expect(root().querySelector('[role="dialog"]')).toBeNull();

    buttonByText(root(), 'Sortear times')?.click();
    fixture.detectChanges();
    await fixture.whenStable();
    httpMock.expectOne('/api/teams/team-1/games/game-2').flush({
      startsAt: STARTS_AT,
      confirmed: [{ name: 'Carla' }]
    });
    httpMock.expectOne('/api/teams/team-1/games/game-2/avulsos').flush({ avulsos: [] });
    fixture.detectChanges();
    await fixture.whenStable();
    expect(root().querySelector('[role="dialog"]')).not.toBeNull();

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    expect(root().querySelector('[role="dialog"]')).toBeNull();
  });

  it('game.confirmed nulo/indefinido não lança erro e usa avulsos', async () => {
    buttonByText(root(), 'Sortear times')?.click();
    fixture.detectChanges();
    await fixture.whenStable();

    httpMock
      .expectOne('/api/teams/team-1/games/game-1')
      .flush({ startsAt: STARTS_AT, confirmed: null });
    httpMock
      .expectOne('/api/teams/team-1/games/game-1/avulsos')
      .flush({ avulsos: [{ name: 'Avulsa' }] });
    fixture.detectChanges();
    await fixture.whenStable();

    expect(root().querySelector('[role="alert"]')).toBeNull();
    expect(fixture.componentInstance.participants()).toEqual(['Avulsa']);
  });

  describe('foco, Esc, focus trap e restauração', () => {
    it('abre com foco dentro do diálogo, Esc imediato fecha uma vez e devolve foco ao acionador', async () => {
      const triggerBtn = buttonByText(root(), 'Sortear times')!;
      triggerBtn.focus();
      triggerBtn.click();
      fixture.detectChanges();
      await fixture.whenStable();

      const dialog = root().querySelector('[role="dialog"]') as HTMLElement;
      expect(dialog).not.toBeNull();
      expect(dialog.contains(document.activeElement)).toBe(true);

      const escapeSpy = vi.spyOn(fixture.componentInstance, 'onEscape');
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      fixture.detectChanges();
      await fixture.whenStable();

      expect(escapeSpy).toHaveBeenCalledTimes(1);
      expect(root().querySelector('[role="dialog"]')).toBeNull();
      expect(document.activeElement).toBe(triggerBtn);
      httpMock.expectOne('/api/teams/team-1/games/game-1');
      httpMock.expectOne('/api/teams/team-1/games/game-1/avulsos');
    });

    it('Tab no último focável vai para o primeiro e Shift+Tab no primeiro vai para o último', async () => {
      await openAndFlush(['Ana', 'Bia'], []);
      const dialog = root().querySelector('[role="dialog"]') as HTMLElement;
      const focusables = Array.from(
        dialog.querySelectorAll<HTMLElement>(
          'button:not([disabled]), select:not([disabled]), textarea:not([disabled])'
        )
      );
      const first = focusables[0];
      const last = focusables[focusables.length - 1];

      last.focus();
      document.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true })
      );
      expect(document.activeElement).toBe(first);

      first.focus();
      document.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true, cancelable: true })
      );
      expect(document.activeElement).toBe(last);
    });
  });
});
