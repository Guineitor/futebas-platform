import { computed, provideZonelessChangeDetection, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TeamContext } from '../../core/team/team-context';
import { PaymentFrequency, Team } from '../../core/team/team.model';
import { AuthService } from '../../core/auth/auth.service';
import { Caixa } from './caixa';
import { LedgerEntryKind, LedgerResponse } from './caixa.model';
import { el, makeEntry, makeGame, pageText } from './caixa-test-utils';
import { FinanceLogEntry } from './finance-logs/finance-logs.model';

function makeLog(overrides: Partial<FinanceLogEntry> = {}): FinanceLogEntry {
  return {
    id: 'log-1',
    actorUserId: 'user-ana',
    actorUsername: 'Ana',
    action: 'team.update_config',
    field: 'memberMonthlyFeeCents',
    oldValue: '10000',
    newValue: '12000',
    referenceMonth: null,
    appliedCurrentCompetence: false,
    note: null,
    createdAt: '2026-12-20T12:00:00Z',
    ...overrides
  };
}

describe('Caixa — integração do log de auditoria e novos kinds do extrato', () => {
  let httpMock: HttpTestingController;
  let activeTeamId: ReturnType<typeof signal<string | null>>;
  let activeRole: ReturnType<typeof signal<string | null>>;
  let paymentFrequency: ReturnType<typeof signal<PaymentFrequency>>;

  beforeEach(() => {
    activeTeamId = signal<string | null>('team-1');
    activeRole = signal<string | null>('tesoureira');
    paymentFrequency = signal<PaymentFrequency>('diaria');
    const activeTeam = computed<Team | null>(() =>
      activeTeamId()
        ? {
            id: 'team-1',
            name: 'Racha Teste',
            kind: 'racha_ancora',
            weekday: 'sabado',
            startTime: '20:00',
            venueName: 'Arena Central',
            rentAmountCents: 20000,
            welcomeText: '',
            inviteCode: 'ABC123',
            role: (activeRole() as Team['role']) ?? 'membro',
            createdBy: 'user-1',
            createdAt: '2026-01-01T00:00:00Z',
            paymentFrequency: paymentFrequency()
          }
        : null
    );
    TestBed.configureTestingModule({
      imports: [Caixa],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: TeamContext, useValue: { activeTeamId, activeRole, activeTeam } },
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/finance-logs'))
      .forEach((req) => req.flush({ logs: [] }));
    httpMock.verify();
  });

  async function mountWithLedger(
    ledger: LedgerResponse,
    logs: FinanceLogEntry[] = []
  ) {
    const fixture = TestBed.createComponent(Caixa);
    fixture.detectChanges();
    httpMock.expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/ledger').flush(ledger);
    httpMock
      .expectOne((r) => r.method === 'GET' && r.url === '/api/teams/team-1/games')
      .flush({ games: [makeGame()] });
    await new Promise((resolve) => setTimeout(resolve, 0));
    httpMock
      .expectOne((r) => r.method === 'GET' && r.url.endsWith('/games/game-1/charges'))
      .flush({ gameId: 'game-1', rentAmountCents: 20000, charges: [] });
    const logReqs = httpMock.match((r) => r.method === 'GET' && r.url.endsWith('/finance-logs'));
    expect(logReqs).toHaveLength(1);
    logReqs[0].flush({ logs });
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture;
  }

  for (const frequency of ['mensal', 'diaria'] as const) {
    it(`racha ${frequency} monta app-finance-logs ao final, carrega /finance-logs e exibe log sem botões`, async () => {
      paymentFrequency.set(frequency);
      const logs = [
        makeLog({ id: 'log-1' }),
        makeLog({
          id: 'log-2',
          action: 'fee.settle',
          field: 'fee',
          oldValue: null,
          newValue: '15000'
        })
      ];
      const fixture = await mountWithLedger({ balanceCents: 0, entries: [] }, logs);

      const section = el<HTMLElement>(fixture, 'app-finance-logs');
      expect(section).not.toBeNull();
      expect(pageText(fixture)).toContain('Alterou Mensalidade por mensalista');
      expect(section.querySelectorAll('button')).toHaveLength(0);
      expect(section.querySelectorAll('a')).toHaveLength(0);

      const text = pageText(fixture);
      expect(text).toContain('Histórico de alterações financeiras');
      expect(text).toContain('Alterou Mensalidade por mensalista de R$ 100,00 para R$ 120,00');
      expect(text).toContain('Baixa de mensalidade');
      expect(text).toContain('por Ana');
    });
  }

  it('app-finance-logs aparece mesmo sem jogos nem cobranças', async () => {
    const fixture = TestBed.createComponent(Caixa);
    fixture.detectChanges();
    httpMock.expectOne((r) => r.url.endsWith('/ledger')).flush({ balanceCents: 0, entries: [] });
    httpMock.expectOne((r) => r.url.includes('/games')).flush({ games: [] });
    await new Promise((resolve) => setTimeout(resolve, 0));
    httpMock.expectOne((r) => r.url.endsWith('/finance-logs')).flush({ logs: [makeLog()] });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(el(fixture, 'app-finance-logs').textContent).toContain('Ana');
  });

  it('kindLabel retorna exatamente os 7 rótulos esperados', () => {
    const fixture = TestBed.createComponent(Caixa);
    const expected: Record<LedgerEntryKind, string> = {
      charge_payment: 'Pagamento Pix',
      reversal: 'Estorno',
      monthly_fee_payment: 'Mensalidade recebida',
      avulso_payment: 'Avulso recebido',
      venue_payment: 'Mensalidade da quadra',
      transfer_in: 'Saldo recebido do racha anterior',
      transfer_out: 'Saldo transferido para novo racha'
    };
    for (const [kind, label] of Object.entries(expected) as [LedgerEntryKind, string][]) {
      expect(fixture.componentInstance.kindLabel(kind)).toBe(label);
    }
  });

  it('extrato exibe labels e sinais conforme signedAmountCents para novos kinds e estornos', async () => {
    const fixture = await mountWithLedger({
      balanceCents: 12345,
      entries: [
        makeEntry({ id: 'e-venue', kind: 'venue_payment', signedAmountCents: -80000 }),
        makeEntry({ id: 'e-tin', kind: 'transfer_in', signedAmountCents: 50000 }),
        makeEntry({ id: 'e-tout', kind: 'transfer_out', signedAmountCents: -50000 }),
        makeEntry({ id: 'e-fee', kind: 'monthly_fee_payment', signedAmountCents: 15000 }),
        makeEntry({ id: 'e-rev-pos', kind: 'reversal', signedAmountCents: 80000 }),
        makeEntry({ id: 'e-rev-neg', kind: 'reversal', signedAmountCents: -15000 })
      ]
    });

    expect(el(fixture, '.balance-value').textContent).toContain('R$ 123,45');

    const items = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('.ledger-item'));
    expect(items).toHaveLength(6);

    const expectedRows = [
      { label: 'Mensalidade da quadra', value: '-R$ 800,00', negative: true },
      { label: 'Saldo recebido do racha anterior', value: '+R$ 500,00', negative: false },
      { label: 'Saldo transferido para novo racha', value: '-R$ 500,00', negative: true },
      { label: 'Mensalidade recebida', value: '+R$ 150,00', negative: false },
      { label: 'Estorno', value: '+R$ 800,00', negative: false },
      { label: 'Estorno', value: '-R$ 150,00', negative: true }
    ];

    expectedRows.forEach((row, index) => {
      const item = items[index];
      expect(item.querySelector('.ledger-kind')?.textContent?.trim()).toBe(row.label);
      const amount = item.querySelector<HTMLElement>('.ledger-amount');
      expect(amount?.textContent?.trim()).toBe(row.value);
      expect(amount?.classList.contains('negative')).toBe(row.negative);
    });
  });
});
