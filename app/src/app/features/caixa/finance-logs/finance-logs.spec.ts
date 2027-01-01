import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { TeamContext } from '../../../core/team/team-context';
import { AuthService } from '../../../core/auth/auth.service';
import { FinanceLogsSection, describeAction, formatValue } from './finance-logs';
import { FinanceLogEntry } from './finance-logs.model';

function makeLog(partial: Partial<FinanceLogEntry> & { id: string }): FinanceLogEntry {
  return {
    actorUserId: 'u1',
    actorUsername: 'Ana',
    action: 'team.update_config',
    field: 'memberMonthlyFeeCents',
    oldValue: '10000',
    newValue: '12000',
    referenceMonth: null,
    appliedCurrentCompetence: false,
    note: null,
    createdAt: '2027-01-10T15:30:00Z',
    ...partial
  };
}

describe('FinanceLogsSection', () => {
  let httpMock: HttpTestingController;
  let activeTeamId: ReturnType<typeof signal<string | null>>;

  beforeEach(() => {
    activeTeamId = signal<string | null>('team-1');
    TestBed.configureTestingModule({
      imports: [FinanceLogsSection],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: TeamContext, useValue: { activeTeamId } },
        { provide: AuthService, useValue: { getAccessToken: () => 'token-fut47' } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function renderAndFlush(logs: FinanceLogEntry[]) {
    const fixture = TestBed.createComponent(FinanceLogsSection);
    fixture.detectChanges();
    TestBed.tick();

    const req = httpMock.expectOne('/api/teams/team-1/finance-logs');
    expect(req.request.method).toBe('GET');
    expect(req.request.headers.get('Authorization')).toBe('Bearer token-fut47');
    req.flush({ logs });
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture;
  }

  function expectReadOnly(root: HTMLElement): void {
    expect(
      root.querySelectorAll(
        'section button, section a, section input, section select, section textarea, button, a'
      ).length
    ).toBe(0);
  }

  it('renderiza alterações em BRL, autoras, badge de competência e nota', async () => {
    const fixture = await renderAndFlush([
      makeLog({
        id: 'l1',
        actorUsername: 'Ana',
        appliedCurrentCompetence: true,
        referenceMonth: '2027-01'
      }),
      makeLog({
        id: 'l2',
        action: 'fee.settle',
        field: 'monthlyFeePayment',
        oldValue: 'PENDING',
        newValue: 'PAID',
        actorUsername: 'Bia',
        note: 'Baixa mensalidade de Joana'
      })
    ]);

    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('Histórico de alterações financeiras');
    expect(text).toContain('R$ 100,00');
    expect(text).toContain('R$ 120,00');
    expect(text).toContain('Alterou Mensalidade por mensalista de R$ 100,00 para R$ 120,00');
    expect(text).toContain('por Ana');
    expect(text).toContain('por Bia');
    expect(text).toContain('Baixa de mensalidade');
    expect(text).toContain('Aplicado à competência atual (2027-01)');
    expect(text).toContain('Baixa mensalidade de Joana');
    expect(text).toContain('10/01/2027 12:30');
    expectReadOnly(fixture.nativeElement as HTMLElement);
  });

  it('exibe estado vazio sem elementos interativos', async () => {
    const fixture = await renderAndFlush([]);
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('.logs-empty')?.textContent).toContain(
      'Nenhuma alteração registrada até o momento.'
    );
    expectReadOnly(el);
  });

  it('exibe alerta de erro 500 sem botão de tentar novamente', async () => {
    const fixture = TestBed.createComponent(FinanceLogsSection);
    fixture.detectChanges();
    TestBed.tick();

    const req = httpMock.expectOne('/api/teams/team-1/finance-logs');
    req.flush({ message: 'erro' }, { status: 500, statusText: 'Internal Server Error' });
    await fixture.whenStable();
    fixture.detectChanges();

    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('[role="alert"]')?.textContent).toContain(
      'Não foi possível carregar o histórico financeiro.'
    );
    expectReadOnly(el);
  });

  it('recarrega ao trocar activeTeamId e atualiza a lista', async () => {
    const fixture = await renderAndFlush([makeLog({ id: 'l1', actorUsername: 'Ana' })]);

    activeTeamId.set('team-2');
    fixture.detectChanges();
    TestBed.tick();

    const req = httpMock.expectOne('/api/teams/team-2/finance-logs');
    req.flush({
      logs: [
        makeLog({
          id: 'l2',
          action: 'venue.settle',
          actorUsername: 'Carla',
          field: 'venueMonthlyAccount'
        })
      ]
    });
    await fixture.whenStable();
    fixture.detectChanges();

    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('por Carla');
    expect(text).toContain('Baixa da mensalidade da quadra');
    expect(text).not.toContain('por Ana');
    expectReadOnly(fixture.nativeElement as HTMLElement);
  });

  it('não faz requisição quando não há time ativo', async () => {
    activeTeamId.set(null);
    const fixture = TestBed.createComponent(FinanceLogsSection);
    fixture.detectChanges();
    TestBed.tick();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(httpMock.match(() => true)).toHaveLength(0);
    expect((fixture.nativeElement as HTMLElement).querySelector('.logs-empty')).not.toBeNull();
  });

  it('formata labels, frequência, modalidade e fallback com segurança', () => {
    expect(formatValue('modality', 'varzea')).toBe('Várzea');
    expect(formatValue('paymentFrequency', 'mensal')).toBe('Mensal');
    expect(formatValue('paymentFrequency', 'diaria')).toBe('Diária');
    expect(formatValue('rentAmountCents', null)).toBe('—');
    expect(formatValue('rentAmountCents', 'abc')).toBe('abc');
    expect(
      describeAction(makeLog({ id: 'x', action: 'custom.action', field: 'customField' }))
    ).toBe('Registro: custom.action (customField)');
    expect(
      describeAction(makeLog({ id: 'y', actorUsername: '' }))
    ).toContain('Mensalidade por mensalista');
  });
});
