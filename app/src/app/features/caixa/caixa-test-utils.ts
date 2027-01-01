import { ComponentFixture, TestBed } from '@angular/core/testing';
import { HttpTestingController } from '@angular/common/http/testing';
import { Caixa } from './caixa';
import { CaixaGame, Charge, LedgerEntry, LedgerResponse } from './caixa.model';

export async function mountCaixa(
  httpMock: HttpTestingController,
  options: { games?: CaixaGame[]; charges?: Charge[]; ledger?: LedgerResponse } = {}
): Promise<ComponentFixture<Caixa>> {
  const fixture = TestBed.createComponent(Caixa);
  fixture.detectChanges();
  const games = options.games ?? [makeGame()];
  httpMock.expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/ledger')
    .flush(options.ledger ?? { balanceCents: 0, entries: [] });
  httpMock.expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/games' && r.params.get('upcoming') === 'true')
    .flush({ games });
  await new Promise((resolve) => setTimeout(resolve, 0));
  const firstId = [...games].sort((a, b) => a.startsAt.localeCompare(b.startsAt))[0]?.id;
  if (firstId) {
    httpMock
      .expectOne((r) => r.method === 'GET' && r.url === `/api/teams/team-1/games/${firstId}/charges`)
      .flush({ gameId: firstId, rentAmountCents: 20000, charges: options.charges ?? [] });
  }
  flushFinanceLogs(httpMock);
  await fixture.whenStable();
  flushFinanceLogs(httpMock);
  await fixture.whenStable();
  fixture.detectChanges();
  return fixture;
}

export function flushFinanceLogs(httpMock: HttpTestingController): void {
  httpMock
    .match((r) => r.method === 'GET' && r.url.endsWith('/finance-logs'))
    .forEach((req) => req.flush({ logs: [] }));
}

export function makeGame(overrides: Partial<CaixaGame> = {}): CaixaGame {
  return {
    id: 'game-1',
    startsAt: '2026-12-26T23:00:00Z',
    venueName: 'Arena Central',
    rentAmountCents: 20000,
    ...overrides
  };
}

export function makeCharge(overrides: Partial<Charge> = {}): Charge {
  return {
    id: 'charge-1',
    teamId: 'team-1',
    gameId: 'game-1',
    rsvpId: 'rsvp-1',
    userId: null,
    displayName: 'Ana Beatriz',
    amountCents: 2223,
    status: 'PENDING',
    createdAt: '2026-12-25T12:00:00Z',
    ...overrides
  };
}

export function makeEntry(overrides: Partial<LedgerEntry> = {}): LedgerEntry {
  return {
    id: 'entry-1',
    teamId: 'team-1',
    chargeId: 'charge-1',
    kind: 'charge_payment',
    signedAmountCents: 2223,
    note: 'Baixa manual Pix',
    displayName: 'Ana Beatriz',
    createdBy: 'user-tesoureira',
    createdAt: '2026-12-26T23:30:00Z',
    ...overrides
  };
}

export function el<T extends Element>(fixture: ComponentFixture<unknown>, selector: string): T {
  const found = (fixture.nativeElement as HTMLElement).querySelector<T>(selector);
  if (!found) throw new Error(`Elemento não encontrado: ${selector}`);
  return found;
}

export function findButton(fixture: ComponentFixture<unknown>, text: string): HTMLButtonElement {
  const buttons = allButtons(fixture, text);
  if (buttons.length === 0) throw new Error(`Botão não encontrado: ${text}`);
  return buttons[0];
}

export function allButtons(fixture: ComponentFixture<unknown>, text: string): HTMLButtonElement[] {
  const buttons = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('button'));
  return buttons.filter((btn) => btn.textContent?.includes(text));
}

export function pageText(fixture: ComponentFixture<unknown>): string {
  return (fixture.nativeElement as HTMLElement).textContent ?? '';
}

export function flushReloads(
  httpMock: HttpTestingController,
  fixture: ComponentFixture<unknown>,
  gameId: string,
  ledger: LedgerResponse,
  charges: Charge[]
): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(() => {
      httpMock
        .expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/ledger')
        .flush(ledger);
      httpMock
        .expectOne((r) => r.method === 'GET' && r.url === `/api/teams/team-1/games/${gameId}/charges`)
        .flush({ gameId, rentAmountCents: 20000, charges });
      setTimeout(() => {
        void fixture.whenStable().then(() => {
          fixture.detectChanges();
          resolve();
        });
      }, 0);
    }, 0);
  });
}
