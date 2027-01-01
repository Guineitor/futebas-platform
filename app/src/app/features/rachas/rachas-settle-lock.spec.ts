import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { Role, Team } from '../../core/team/team.model';
import { Rachas } from './rachas';
import { MonthlyFeesSummaryResponse, MonthlyFeeSummaryItem } from './summary/summary.model';

function makeTeam(): Team & { paymentFrequency: 'mensal' } {
  return {
    id: 'team-a',
    name: 'Racha Âncora',
    kind: 'racha_ancora',
    weekday: 'sábado',
    startTime: '20:00',
    venueName: 'Arena Central',
    rentAmountCents: 20000,
    welcomeText: '',
    inviteCode: 'ANCHOR9',
    role: 'tesoureira',
    createdBy: 'user-1',
    createdAt: '2026-12-01T12:00:00Z',
    paymentFrequency: 'mensal'
  };
}

function fee(userId: string, name: string, status: 'PENDING' | 'PAID'): MonthlyFeeSummaryItem {
  return {
    userId,
    name,
    role: 'membro' as Role,
    amountCents: 10000,
    status,
    paidAt: status === 'PAID' ? '2027-01-08T10:00:00Z' : null
  };
}

function monthlyResponse(fees: MonthlyFeeSummaryItem[]): MonthlyFeesSummaryResponse {
  const paidCents = fees.filter((f) => f.status === 'PAID').reduce((sum, f) => sum + f.amountCents, 0);
  return {
    month: '2027-01',
    paymentFrequency: 'mensal',
    dueDay: 10,
    dueDate: '2027-01-10',
    monthlyTargetCents: fees.length * 10000,
    baseAmountCents: 10000,
    paidCents,
    remainingCents: fees.length * 10000 - paidCents,
    fees
  };
}

describe('Rachas — trava de baixa durante recarga mensal (P3-05)', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Rachas>;
  const initialFees = [fee('user-ana', 'Ana', 'PENDING'), fee('user-bia', 'Bia', 'PENDING')];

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
    for (const req of httpMock.match((r) => r.method === 'GET')) {
      if (!req.cancelled) {
        req.flush(req.request.url.includes('/payment-tasks') ? { items: [] } : req.request.url.endsWith('/monthly-fees') ? monthlyResponse(initialFees) : {});
      }
    }
    httpMock.verify();
    localStorage.clear();
  });

  function host(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function settleButtons(): HTMLButtonElement[] {
    return Array.from(host().querySelectorAll<HTMLButtonElement>('app-members-table button[aria-label^="Dar baixa na mensalidade de"]'));
  }

  function anaSettleButton(): HTMLButtonElement {
    return host().querySelector<HTMLButtonElement>('button[aria-label="Dar baixa na mensalidade de Ana"]')!;
  }

  function rowByName(name: string): HTMLElement {
    const row = Array.from(host().querySelectorAll<HTMLElement>('app-members-table tr.member-row'))
      .find((item) => item.querySelector('.member-name')?.textContent?.trim() === name);
    if (!row) throw new Error(`Linha não encontrada: ${name}`);
    return row;
  }

  async function mountMonthly(): Promise<void> {
    fixture = TestBed.createComponent(Rachas);
    fixture.detectChanges();
    const taskMonths: (string | null)[] = [];
    for (let i = 0; i < 6; i++) {
      for (const req of httpMock.match((r) => r.method === 'GET')) {
        if (req.request.url.endsWith('/api/teams')) req.flush({ teams: [makeTeam()] });
        else if (req.request.url.includes('/monthly-fees')) req.flush(monthlyResponse(initialFees));
        else if (req.request.url.endsWith('/venue-accounts')) req.flush({ accounts: [], highlight: null, overdueCount: 0 });
        else if (req.request.url.endsWith('/members')) req.flush({ members: initialFees.map((f) => ({ userId: f.userId, name: f.name, role: f.role })) });
        else if (req.request.url.endsWith('/externals')) req.flush({ externals: [] });
        else if (req.request.url.includes('/payment-tasks')) {
          taskMonths.push(req.request.params.get('month'));
          req.flush({ items: [] });
        } else req.flush({});
      }
      await new Promise((resolve) => setTimeout(resolve, 0));
      fixture.detectChanges();
    }
    await fixture.whenStable();
    fixture.detectChanges();
    expect(taskMonths).toContain('2027-01');
    expect(httpMock.match((r) => r.method === 'POST' && r.url.includes('/payment-tasks'))).toHaveLength(0);
  }

  async function flushPostAndAwaitReloadGet(postStatus = 200): Promise<TestRequest | null> {
    anaSettleButton().click();
    fixture.detectChanges();
    const dialog = host().querySelector('app-settle-confirm-modal [role="dialog"]');
    expect(dialog).not.toBeNull();
    Array.from(dialog!.querySelectorAll('button')).find((b) => b.textContent?.trim() === 'Confirmar baixa')!.click();
    fixture.detectChanges();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.includes('/settle'));
    if (postStatus === 200) {
      post.flush({ userId: 'user-ana', month: '2027-01', amountCents: 10000, status: 'PAID' });
    } else {
      post.flush({ error: { message: 'Erro ao dar baixa' } }, { status: postStatus, statusText: 'Error' });
    }
    let reloadGet: TestRequest | null = null;
    for (let i = 0; i < 20; i++) {
      const found = httpMock.match((r) => r.method === 'GET' && r.url.includes('/monthly-fees'));
      if (found.length > 0) {
        reloadGet = found[0];
        break;
      }
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    fixture.detectChanges();
    return reloadGet;
  }

  it('mantém settlingUserId e o Dar baixa da linha travada até o GET de recarga concluir', async () => {
    await mountMonthly();
    const reloadGet = await flushPostAndAwaitReloadGet();

    expect(reloadGet).not.toBeNull();
    expect(fixture.componentInstance.settlingUserId()).not.toBeNull();
    expect(settleButtons()).toHaveLength(2);
    expect(anaSettleButton().disabled).toBe(true);
    expect(rowByName('Ana').textContent).toContain('Pendente');

    reloadGet?.flush(monthlyResponse([fee('user-ana', 'Ana', 'PAID'), fee('user-bia', 'Bia', 'PENDING')]));
    await new Promise((resolve) => setTimeout(resolve, 0));
    await fixture.whenStable();
    fixture.detectChanges();

    expect(fixture.componentInstance.settlingUserId()).toBeNull();
    expect(host().querySelector('app-settle-confirm-modal [role="dialog"]')).toBeNull();
    expect(rowByName('Ana').textContent).toContain('Pago');
    expect(host().querySelector('button[aria-label="Dar baixa na mensalidade de Ana"]')).toBeNull();
    expect(host().querySelector('button[aria-label="Estornar mensalidade de Ana"]')).not.toBeNull();
    const remainingButtons = settleButtons();
    expect(remainingButtons).toHaveLength(1);
    expect(remainingButtons[0].disabled).toBe(false);
  });

  it('libera a trava, mantém modal aberto e exibe role="alert" quando o GET de recarga falha', async () => {
    await mountMonthly();
    const reloadGet = await flushPostAndAwaitReloadGet();

    expect(reloadGet).not.toBeNull();
    reloadGet?.flush({ error: { message: 'Falha ao recarregar mensalidades' } }, { status: 500, statusText: 'Server Error' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(fixture.componentInstance.settlingUserId()).toBeNull();
    expect(settleButtons()).toHaveLength(2);
    expect(anaSettleButton().disabled).toBe(false);
    expect(host().querySelector('app-settle-confirm-modal [role="dialog"]')).not.toBeNull();
    expect(host().querySelector('.members-block [role="alert"]')?.textContent?.trim())
      .toBe('Falha ao recarregar mensalidades');
  });

  it('libera a trava, mantém modal aberto e exibe role="alert" em erro do POST sem recarregar o resumo', async () => {
    await mountMonthly();
    const reloadGet = await flushPostAndAwaitReloadGet(403);

    expect(reloadGet).toBeNull();
    expect(fixture.componentInstance.settlingUserId()).toBeNull();
    expect(httpMock.match((r) => r.method === 'GET' && r.url.includes('/monthly-fees'))).toHaveLength(0);
    expect(anaSettleButton().disabled).toBe(false);
    expect(host().querySelector('.members-block [role="alert"]')).not.toBeNull();
    expect(host().querySelector('app-settle-confirm-modal [role="dialog"]')).not.toBeNull();
  });
});
