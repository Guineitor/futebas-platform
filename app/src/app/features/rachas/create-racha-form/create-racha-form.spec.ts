import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../../core/auth/auth.service';
import { TeamContext } from '../../../core/team/team-context';
import { Team } from '../../../core/team/team.model';
import { CreateRachaForm, parseRentAmountToCents } from './create-racha-form';

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-1',
    name: 'Racha das Quintas',
    kind: 'racha_ancora',
    weekday: '',
    startTime: '',
    venueName: '',
    rentAmountCents: 20050,
    welcomeText: '',
    inviteCode: 'ABC123',
    role: 'presidente',
    createdBy: 'u1',
    createdAt: '2026-01-01T00:00:00Z',
    ...overrides
  };
}

describe('CreateRachaForm', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<CreateRachaForm>;
  let addTeamSpy: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    localStorage.clear();
    addTeamSpy = vi.fn();
    TestBed.configureTestingModule({
      imports: [CreateRachaForm],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } },
        { provide: TeamContext, useValue: { addTeam: addTeamSpy } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(CreateRachaForm);
    fixture.detectChanges();
  });

  afterEach(() => {
    httpMock.verify();
    localStorage.clear();
  });

  function root(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  async function typeInto(selector: string, value: string): Promise<void> {
    const input = root().querySelector<HTMLInputElement>(selector);
    if (!input) throw new Error(`Campo não encontrado: ${selector}`);
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function selectOption(selector: string, value: string): Promise<void> {
    const select = root().querySelector<HTMLSelectElement>(selector);
    if (!select) throw new Error(`Select não encontrado: ${selector}`);
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
    select.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function clickSubmit(): Promise<void> {
    root().querySelector<HTMLButtonElement>('button[type="submit"]')?.click();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('renderiza periodicidade padrão diaria com 2 opções e sem campo de vencimento', () => {
    const select = root().querySelector<HTMLSelectElement>('#team-payment-frequency');
    expect(select).toBeTruthy();
    expect(select?.value).toBe('diaria');
    const options = Array.from(select?.querySelectorAll('option') ?? []);
    expect(options.map((o) => o.textContent?.trim())).toEqual(['Por pelada (diária)', 'Mensal']);
    expect(options.map((o) => o.value)).toEqual(['diaria', 'mensal']);
    expect(root().querySelector('#team-payment-due-day')).toBeNull();
  });

  it('submete em diaria com paymentFrequency diaria, paymentDueDay null, reseta e chama addTeam', async () => {
    const createdSpy = vi.fn();
    fixture.componentInstance.created.subscribe(createdSpy);

    await typeInto('#team-name', 'Racha das Quintas');
    await typeInto('#team-rent', '200,50');
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({
      name: 'Racha das Quintas',
      rentAmountCents: 20050,
      paymentFrequency: 'diaria',
      paymentDueDay: null
    });

    const team = makeTeam({ paymentFrequency: 'diaria', paymentDueDay: null });
    post.flush(team, { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(createdSpy).toHaveBeenCalledWith(team);
    expect(addTeamSpy).toHaveBeenCalledWith(team);
    expect(root().querySelector<HTMLSelectElement>('#team-payment-frequency')?.value).toBe('diaria');
    expect(root().querySelector<HTMLInputElement>('#team-name')?.value).toBe('');
  });

  it('mostra vencimento no mensal, bloqueia dias inválidos sem POST e envia 10 como number', async () => {
    await typeInto('#team-name', 'Racha Mensal');
    await typeInto('#team-rent', '200,50');
    await selectOption('#team-payment-frequency', 'mensal');

    expect(root().querySelector('#team-payment-due-day')).toBeTruthy();

    for (const invalidDay of ['', '0', '29', '1,5', 'abc']) {
      await typeInto('#team-payment-due-day', invalidDay);
      await clickSubmit();
      expect(httpMock.match(() => true)).toHaveLength(0);
      expect(root().textContent).toContain('Informe um dia de vencimento entre 1 e 28.');
    }

    await typeInto('#team-payment-due-day', '10');
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({
      paymentFrequency: 'mensal',
      paymentDueDay: 10,
      rentAmountCents: 20050
    });
    post.flush(makeTeam({ paymentFrequency: 'mensal', paymentDueDay: 10 }), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(root().querySelector('#team-payment-due-day')).toBeNull();
    expect(root().querySelector<HTMLSelectElement>('#team-payment-frequency')?.value).toBe('diaria');
  });

  it('preserva ids antigos, parseRentAmountToCents e campos funcionais', async () => {
    for (const id of [
      '#team-name',
      '#team-kind',
      '#team-weekday',
      '#team-start-time',
      '#team-venue',
      '#team-rent',
      '#team-welcome'
    ]) {
      expect(root().querySelector(id)).toBeTruthy();
    }
    expect(parseRentAmountToCents('200,50')).toBe(20050);

    await typeInto('#team-name', 'Racha Tradicional');
    await typeInto('#team-rent', '200,50');
    await clickSubmit();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({ name: 'Racha Tradicional', rentAmountCents: 20050 });
    post.flush(makeTeam(), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
  });

  it('exibe role=alert em erro 400 e mantém o modelo digitado', async () => {
    await typeInto('#team-name', 'Racha com Erro');
    await typeInto('#team-rent', '150,00');
    await selectOption('#team-payment-frequency', 'mensal');
    await typeInto('#team-payment-due-day', '15');
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    post.flush(
      { error: { code: 'invalid', message: 'Dia de vencimento rejeitado.' } },
      { status: 400, statusText: 'Bad Request' }
    );
    await fixture.whenStable();
    fixture.detectChanges();

    expect(root().querySelector('p[role="alert"]')?.textContent).toContain('Dia de vencimento rejeitado.');
    expect(root().querySelector<HTMLInputElement>('#team-name')?.value).toBe('Racha com Erro');
    expect(root().querySelector<HTMLSelectElement>('#team-payment-frequency')?.value).toBe('mensal');
    expect(root().querySelector<HTMLInputElement>('#team-payment-due-day')?.value).toBe('15');
  });

  it('exibe valorAvulso com default 0,00, label associada e atributos corretos', () => {
    const input = root().querySelector<HTMLInputElement>('#team-avulso-amount');
    const label = root().querySelector<HTMLLabelElement>('label[for="team-avulso-amount"]');
    expect(label?.textContent).toContain('Valor de avulso (R$)');
    expect(input?.value).toBe('0,00');
    expect(input?.getAttribute('type')).toBe('text');
    expect(input?.getAttribute('inputmode')).toBe('decimal');
    expect(input?.getAttribute('placeholder')).toBe('0,00');
    expect(input?.hasAttribute('maxlength')).toBe(false);
  });

  it('envia valorAvulsoCents 0 por padrão e reseta para 0,00 após 201', async () => {
    const createdSpy = vi.fn();
    fixture.componentInstance.created.subscribe(createdSpy);
    await typeInto('#team-avulso-amount', '15,00');
    await typeInto('#team-avulso-amount', '0,00');
    await typeInto('#team-name', 'Racha Avulso Default');

    await clickSubmit();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({ valorAvulsoCents: 0, paymentFrequency: 'diaria' });
    const team = makeTeam({ valorAvulsoCents: 0 });
    post.flush(team, { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(createdSpy).toHaveBeenCalledWith(team);
    expect(root().querySelector<HTMLInputElement>('#team-avulso-amount')?.value).toBe('0,00');
  });

  it('envia valorAvulsoCents 0 quando não mexe no campo em periodicidade mensal', async () => {
    await typeInto('#team-name', 'Racha Mensal Default');
    await selectOption('#team-payment-frequency', 'mensal');
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({ valorAvulsoCents: 0, paymentFrequency: 'mensal', paymentDueDay: 10 });
    post.flush(makeTeam(), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    expect(root().querySelector<HTMLInputElement>('#team-avulso-amount')?.value).toBe('0,00');
  });

  it.each([
    ['25,50', 2550],
    ['1.250,00', 125000],
    ['20.000', 2000000]
  ])('converte valorAvulso %s em %i centavos usando parseRentAmountToCents', async (inputValue, expectedCents) => {
    await typeInto('#team-name', 'Racha Avulso Custom');
    await typeInto('#team-avulso-amount', inputValue);
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({ valorAvulsoCents: expectedCents });
    post.flush(makeTeam({ valorAvulsoCents: expectedCents }), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(root().querySelector<HTMLInputElement>('#team-avulso-amount')?.value).toBe('0,00');
  });

  it.each(['abc', '-5,00'])('bloqueia valorAvulso inválido %s sem POST e mostra erro só após touched/submit', async (invalid) => {
    const errorMsg = 'Informe um valor de avulso válido (R$ 0,00 ou mais).';
    await typeInto('#team-name', 'Racha Valida Avulso');
    await typeInto('#team-avulso-amount', invalid);
    expect(root().textContent).not.toContain(errorMsg);

    root().querySelector<HTMLInputElement>('#team-avulso-amount')?.dispatchEvent(new Event('blur', { bubbles: true }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(root().textContent).toContain(errorMsg);

    await clickSubmit();
    expect(httpMock.match(() => true)).toHaveLength(0);
  });

  it('mostra erro de valorAvulso e bloqueia POST ao submeter inválido ainda untouched', async () => {
    const errorMsg = 'Informe um valor de avulso válido (R$ 0,00 ou mais).';
    await typeInto('#team-name', 'Racha Submit Avulso');
    await typeInto('#team-avulso-amount', 'abc');
    await clickSubmit();
    expect(httpMock.match(() => true)).toHaveLength(0);
    expect(root().textContent).toContain(errorMsg);
  });

  it('P3-04: não mostra erro de paymentDueDay ao digitar 29 sem blur, mas mostra após blur', async () => {
    const errorMsg = 'Informe um dia de vencimento entre 1 e 28.';
    await selectOption('#team-payment-frequency', 'mensal');
    await typeInto('#team-payment-due-day', '29');
    expect(root().textContent).not.toContain(errorMsg);

    root().querySelector<HTMLInputElement>('#team-payment-due-day')?.dispatchEvent(new Event('blur', { bubbles: true }));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(root().textContent).toContain(errorMsg);
  });

  it('P3-04: não mostra erro ao limpar vencimento sem blur, mas submit inválido marca touched e bloqueia POST', async () => {
    const errorMsg = 'Informe um dia de vencimento entre 1 e 28.';
    await typeInto('#team-name', 'Racha P3-04 Submit');
    await selectOption('#team-payment-frequency', 'mensal');
    await typeInto('#team-payment-due-day', '');
    expect(root().textContent).not.toContain(errorMsg);

    await clickSubmit();
    expect(httpMock.match(() => true)).toHaveLength(0);
    expect(root().textContent).toContain(errorMsg);
  });
});
