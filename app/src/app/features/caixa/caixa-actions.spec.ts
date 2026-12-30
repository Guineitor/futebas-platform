import { provideZonelessChangeDetection, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TeamContext } from '../../core/team/team-context';
import { AuthService } from '../../core/auth/auth.service';
import { Caixa } from './caixa';
import { allButtons, findButton, flushReloads, makeCharge, makeEntry, mountCaixa, pageText } from './caixa-test-utils';

describe('Caixa — baixa Pix, estorno e erros do servidor', () => {
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [Caixa],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } },
        {
          provide: TeamContext,
          useValue: {
            activeTeamId: signal<string | null>('team-1'),
            activeRole: signal<string | null>('tesoureira'),
            activeTeam: signal<{ paymentFrequency: 'diaria' } | null>({ paymentFrequency: 'diaria' })
          }
        }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('duplo clique rápido em confirmar baixa dispara 1 POST e recarrega saldo e status do servidor', async () => {
    const pendingCharge = makeCharge({ status: 'PENDING' });
    const fixture = await mountCaixa(httpMock, { charges: [pendingCharge] });

    findButton(fixture, 'Dar baixa Pix').click();
    fixture.detectChanges();
    const confirmBtn = findButton(fixture, 'Confirmar baixa');
    confirmBtn.click();
    confirmBtn.click();

    const posts = httpMock.match((r) => r.method === 'POST' && r.url === '/api/teams/team-1/charges/charge-1/settle');
    expect(posts).toHaveLength(1);
    expect(posts[0].request.body).toEqual({});
    posts[0].flush(makeCharge({ status: 'PAID' }));

    const paidLedger = {
      balanceCents: 2223,
      entries: [makeEntry({ signedAmountCents: 2223 })]
    };
    await flushReloads(httpMock, fixture, 'game-1', paidLedger, [makeCharge({ status: 'PAID' })]);

    expect(pageText(fixture)).toContain('Paga');
    expect(pageText(fixture)).not.toContain('Pendente');
    expect(pageText(fixture)).toContain('+R$ 22,23');
    expect(findButton(fixture, 'Estornar')).toBeTruthy();
  });

  it('estorno com confirmação explícita e motivo exibe linha negativa mantendo a original', async () => {
    const originalEntry = makeEntry({ id: 'entry-pay', signedAmountCents: 5000, displayName: 'Bia Lima' });
    const fixture = await mountCaixa(httpMock, {
      charges: [makeCharge({ amountCents: 5000, status: 'PAID' })],
      ledger: { balanceCents: 5000, entries: [originalEntry] }
    });
    expect(pageText(fixture)).toContain('+R$ 50,00');

    findButton(fixture, 'Estornar').click();
    fixture.detectChanges();
    const noteInput = (fixture.nativeElement as HTMLElement).querySelector<HTMLInputElement>('#reverse-note');
    expect(noteInput).not.toBeNull();
    if (noteInput) {
      noteInput.value = 'Pix pago em duplicidade';
      noteInput.dispatchEvent(new Event('input', { bubbles: true }));
    }
    findButton(fixture, 'Confirmar estorno').click();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/charges/charge-1/reverse'));
    expect(post.request.body).toEqual({ note: 'Pix pago em duplicidade' });
    post.flush(makeCharge({ amountCents: 5000, status: 'VOID' }));

    const reversalEntry = makeEntry({
      id: 'entry-rev',
      kind: 'reversal',
      signedAmountCents: -5000,
      note: 'Pix pago em duplicidade',
      createdAt: '2026-12-27T00:00:00Z'
    });
    await flushReloads(
      httpMock,
      fixture,
      'game-1',
      { balanceCents: 0, entries: [reversalEntry, originalEntry] },
      [makeCharge({ amountCents: 5000, status: 'VOID' })]
    );

    const text = pageText(fixture);
    expect(text).toContain('+R$ 50,00');
    expect(text).toContain('-R$ 50,00');
    expect(text).toContain('Estornada');
    expect(text).toContain('Bia Lima');
    expect(allButtons(fixture, 'Estornar')).toHaveLength(0);
    expect(allButtons(fixture, 'Dar baixa Pix')).toHaveLength(0);
  });

  for (const status of [403, 500]) {
    it(`erro ${status} na baixa exibe role="alert" e mantém status PENDING do servidor`, async () => {
      const fixture = await mountCaixa(httpMock, { charges: [makeCharge({ status: 'PENDING' })] });
      findButton(fixture, 'Dar baixa Pix').click();
      fixture.detectChanges();
      findButton(fixture, 'Confirmar baixa').click();

      const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/charges/charge-1/settle'));
      post.flush({ error: { code: status === 403 ? 'FORBIDDEN' : 'INTERNAL' } }, { status, statusText: 'Error' });
      await flushReloads(httpMock, fixture, 'game-1', { balanceCents: 0, entries: [] }, [makeCharge({ status: 'PENDING' })]);

      const alert = (fixture.nativeElement as HTMLElement).querySelector('[role="alert"]');
      expect(alert?.textContent?.trim().length).toBeGreaterThan(0);
      expect(pageText(fixture)).toContain('Pendente');
      expect(pageText(fixture)).not.toContain('Paga');
    });
  }

  it('409 ALREADY_REVERSED no estorno exibe mensagem clara e estado real do servidor', async () => {
    const fixture = await mountCaixa(httpMock, {
      charges: [makeCharge({ status: 'PAID' })],
      ledger: { balanceCents: 2223, entries: [makeEntry()] }
    });
    findButton(fixture, 'Estornar').click();
    fixture.detectChanges();
    findButton(fixture, 'Confirmar estorno').click();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/charges/charge-1/reverse'));
    expect(post.request.body).toEqual({});
    post.flush({ error: { code: 'ALREADY_REVERSED' } }, { status: 409, statusText: 'Conflict' });
    await flushReloads(
      httpMock,
      fixture,
      'game-1',
      { balanceCents: 0, entries: [makeEntry(), makeEntry({ id: 'rev-1', kind: 'reversal', signedAmountCents: -2223 })] },
      [makeCharge({ status: 'VOID' })]
    );

    const alert = (fixture.nativeElement as HTMLElement).querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('já foi estornada');
    expect(pageText(fixture)).toContain('Estornada');
  });
});
