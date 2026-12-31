import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../../core/auth/auth.service';
import { TeamContext } from '../../../core/team/team-context';
import { Team } from '../../../core/team/team.model';
import { CreateRachaForm, firstDueDateIso, formatIsoDateBr, parseRentAmountToCents } from './create-racha-form';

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

describe('firstDueDateIso', () => {
  it('retorna o próximo mês quando hoje já passou do dia X', () => {
    expect(firstDueDateIso(10, new Date(2027, 0, 11))).toBe('2027-02-10');
  });

  it('retorna hoje quando hoje É o próprio dia X', () => {
    expect(firstDueDateIso(10, new Date(2027, 0, 10))).toBe('2027-01-10');
  });

  it('usa último dia de fevereiro quando X=31 (28 ou 29 bissexto)', () => {
    expect(firstDueDateIso(31, new Date(2027, 1, 5))).toBe('2027-02-28');
    expect(firstDueDateIso(31, new Date(2028, 1, 5))).toBe('2028-02-29');
    expect(firstDueDateIso(31, new Date(2027, 1, 28))).toBe('2027-02-28');
  });

  it('faz virada de dezembro para janeiro do ano seguinte corretamente', () => {
    expect(firstDueDateIso(10, new Date(2026, 11, 15))).toBe('2027-01-10');
    expect(firstDueDateIso(31, new Date(2026, 11, 31))).toBe('2026-12-31');
    expect(firstDueDateIso(30, new Date(2026, 11, 31))).toBe('2027-01-30');
  });

  it('formata ISO em dd/MM/yyyy sem fuso UTC', () => {
    expect(formatIsoDateBr('2027-01-05')).toBe('05/01/2027');
  });
});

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

  async function clickCheckbox(selector: string): Promise<void> {
    const checkbox = root().querySelector<HTMLInputElement>(selector);
    if (!checkbox) throw new Error(`Checkbox não encontrado: ${selector}`);
    checkbox.click();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function blurField(selector: string): Promise<void> {
    root().querySelector<HTMLInputElement>(selector)?.dispatchEvent(new Event('blur', { bubbles: true }));
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function clickSubmit(): Promise<void> {
    root().querySelector<HTMLButtonElement>('button[type="submit"]')?.click();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  async function fillValidMensal(): Promise<void> {
    await typeInto('#team-name', 'Racha Mensal');
    await typeInto('#team-rent', '200,50');
    await typeInto('#team-member-monthly-fee', '50,00');
  }

  it('inicia em mensal (1ª opção), Society pré-selecionada, campos mensais visíveis e label da quadra mensal', () => {
    const select = root().querySelector<HTMLSelectElement>('#team-payment-frequency');
    expect(select?.value).toBe('mensal');
    const options = Array.from(select?.querySelectorAll('option') ?? []);
    expect(options.map((o) => o.textContent?.trim())).toEqual(['Mensal', 'Por pelada (diária)']);
    expect(options.map((o) => o.value)).toEqual(['mensal', 'diaria']);

    expect(root().querySelector('#team-payment-due-day')).toBeTruthy();
    expect(root().querySelector('#team-member-monthly-fee')).toBeTruthy();
    expect(root().querySelector('#team-expected-members')).toBeTruthy();
    expect(root().querySelector('label[for="team-rent"]')?.textContent?.trim()).toBe('Valor mensal da quadra (R$)');
  });

  it('exibe select Modalidade com 4 opções fixas, society default, labels exatos e visível nas duas periodicidades', async () => {
    const modality = root().querySelector<HTMLSelectElement>('#team-modality');
    expect(root().querySelector('label[for="team-modality"]')?.textContent?.trim()).toBe('Modalidade');
    expect(modality?.value).toBe('society');
    const options = Array.from(modality?.querySelectorAll('option') ?? []);
    expect(options.map((o) => o.value)).toEqual(['society', 'futsal', 'varzea', 'outros']);
    expect(options.map((o) => o.textContent?.trim())).toEqual(['Society', 'Futsal', 'Várzea', 'Outros']);
    expect(root().querySelector('input[id*="modality"]')).toBeNull();

    await selectOption('#team-modality', 'varzea');
    expect(root().querySelector<HTMLSelectElement>('#team-modality')?.value).toBe('varzea');

    await selectOption('#team-payment-frequency', 'diaria');
    expect(root().querySelector<HTMLSelectElement>('#team-modality')).toBeTruthy();
    expect(root().querySelector<HTMLSelectElement>('#team-modality')?.value).toBe('varzea');
  });

  it('renderiza 7 checkboxes com ids slugs, labels associados e múltipla seleção terça + quinta', async () => {
    const checkboxes = Array.from(root().querySelectorAll<HTMLInputElement>('.weekday-check input[type="checkbox"]'));
    expect(checkboxes.map((c) => c.id)).toEqual([
      'weekday-segunda',
      'weekday-terca',
      'weekday-quarta',
      'weekday-quinta',
      'weekday-sexta',
      'weekday-sabado',
      'weekday-domingo'
    ]);
    expect(checkboxes.every((c) => !c.hasAttribute('name'))).toBe(true);
    for (const id of checkboxes.map((c) => c.id)) {
      expect(root().querySelector(`label[for="${id}"]`)).toBeTruthy();
    }

    await clickCheckbox('#weekday-quinta');
    await clickCheckbox('#weekday-terca');
    expect(root().querySelector<HTMLInputElement>('#weekday-quinta')?.checked).toBe(true);
    expect(root().querySelector<HTMLInputElement>('#weekday-terca')?.checked).toBe(true);

    await typeInto('#team-name', 'Racha Terça e Quinta');
    await typeInto('#team-rent', '600,00');
    await typeInto('#team-member-monthly-fee', '80,00');
    await typeInto('#team-expected-members', '16');
    await typeInto('#team-payment-due-day', '31');
    await selectOption('#team-modality', 'futsal');
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({
      paymentFrequency: 'mensal',
      paymentDueDay: 31,
      rentAmountCents: 60000,
      memberMonthlyFeeCents: 8000,
      expectedMembers: 16,
      modality: 'futsal',
      weekdays: ['terça-feira', 'quinta-feira'],
      weekday: 'terça-feira'
    });
    post.flush(makeTeam({ paymentFrequency: 'mensal' }), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(root().querySelector<HTMLSelectElement>('#team-payment-frequency')?.value).toBe('mensal');
    expect(root().querySelector<HTMLSelectElement>('#team-modality')?.value).toBe('society');
    expect(root().querySelector<HTMLInputElement>('#weekday-terca')?.checked).toBe(false);
    expect(root().querySelector<HTMLInputElement>('#weekday-quinta')?.checked).toBe(false);
    expect(root().querySelector<HTMLInputElement>('#team-member-monthly-fee')?.value).toBe('0,00');
    expect(root().querySelector<HTMLInputElement>('#team-expected-members')?.value).toBe('10');
    expect(root().querySelector<HTMLInputElement>('#team-payment-due-day')?.value).toBe('10');
  });

  it('usa fallback do select weekday quando nenhum checkbox está marcado no mensal', async () => {
    await fillValidMensal();
    await selectOption('#team-weekday', 'sábado');
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({
      paymentFrequency: 'mensal',
      weekdays: ['sábado'],
      weekday: 'sábado'
    });
    post.flush(makeTeam(), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
  });

  it('em diaria esconde campos mensais, preserva weekday único, paymentDueDay null, modality e reseta para mensal', async () => {
    const createdSpy = vi.fn();
    fixture.componentInstance.created.subscribe(createdSpy);

    await selectOption('#team-payment-frequency', 'diaria');
    expect(root().querySelector('#team-payment-due-day')).toBeNull();
    expect(root().querySelector('#team-member-monthly-fee')).toBeNull();
    expect(root().querySelector('#team-expected-members')).toBeNull();
    expect(root().querySelector('.weekday-check')).toBeNull();
    expect(root().querySelector('label[for="team-rent"]')?.textContent?.trim()).toBe('Aluguel (R$)');
    expect(root().querySelector('#team-modality')).toBeTruthy();

    await typeInto('#team-name', 'Racha das Quintas');
    await typeInto('#team-rent', '200,50');
    await selectOption('#team-weekday', 'quinta-feira');
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    const body = post.request.body as Record<string, unknown>;
    expect(body).toMatchObject({
      name: 'Racha das Quintas',
      kind: 'racha_ancora',
      rentAmountCents: 20050,
      paymentFrequency: 'diaria',
      paymentDueDay: null,
      weekday: 'quinta-feira',
      modality: 'society'
    });
    expect('weekdays' in body).toBe(false);

    const team = makeTeam({ paymentFrequency: 'diaria', paymentDueDay: null });
    post.flush(team, { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    fixture.detectChanges();

    expect(createdSpy).toHaveBeenCalledWith(team);
    expect(addTeamSpy).toHaveBeenCalledWith(team);
    expect(root().querySelector<HTMLSelectElement>('#team-payment-frequency')?.value).toBe('mensal');
    expect(root().querySelector<HTMLSelectElement>('#team-modality')?.value).toBe('society');
    expect(root().querySelector<HTMLInputElement>('#team-name')?.value).toBe('');
  });

  it('bloqueia mensal inválido sem POST e exibe .field-error apenas após touched ou submit', async () => {
    await typeInto('#team-name', 'Validações Mensal');
    await typeInto('#team-rent', '200,00');
    await typeInto('#team-member-monthly-fee', '60,00');
    await typeInto('#team-expected-members', '10');

    // paymentDueDay fora de 1..31 ou vazio -> mostra erro após blur e bloqueia POST
    for (const invalidDay of ['32', '', '0', 'abc']) {
      await typeInto('#team-payment-due-day', invalidDay);
      await blurField('#team-payment-due-day');
      expect(root().textContent).toContain('Informe um dia de vencimento entre 1 e 31.');
      await clickSubmit();
      expect(httpMock.match(() => true)).toHaveLength(0);
    }

    await typeInto('#team-payment-due-day', '15');
    expect(root().textContent).not.toContain('Informe um dia de vencimento entre 1 e 31.');

    // memberMonthlyFee 0,00 ou abc
    expect(root().textContent).not.toContain('Informe um valor mensal por mensalista maior que zero.');
    for (const invalidFee of ['0,00', 'abc']) {
      await typeInto('#team-member-monthly-fee', invalidFee);
      await blurField('#team-member-monthly-fee');
      expect(root().textContent).toContain('Informe um valor mensal por mensalista maior que zero.');
      await clickSubmit();
      expect(httpMock.match(() => true)).toHaveLength(0);
      expect(root().textContent).toContain('Informe um valor mensal por mensalista maior que zero.');
      await typeInto('#team-member-monthly-fee', '60,00');
    }

    // expectedMembers < 1
    await typeInto('#team-expected-members', '0');
    await clickSubmit();
    expect(httpMock.match(() => true)).toHaveLength(0);
    expect(root().textContent).toContain('Informe uma expectativa de mensalistas de pelo menos 1.');
    await typeInto('#team-expected-members', '10');

    // rentAmount <= 0 no mensal
    await typeInto('#team-rent', '0,00');
    expect(root().querySelectorAll('.field-error').length).toBeGreaterThan(0);
    await clickSubmit();
    expect(httpMock.match(() => true)).toHaveLength(0);
    expect(root().textContent).toContain('Informe um valor mensal da quadra maior que zero.');
  });

  it('não mostra erro de paymentDueDay ao digitar 32 sem blur nem touched', async () => {
    const errorMsg = 'Informe um dia de vencimento entre 1 e 31.';
    await typeInto('#team-payment-due-day', '32');
    expect(root().textContent).not.toContain(errorMsg);

    await blurField('#team-payment-due-day');
    expect(root().textContent).toContain(errorMsg);
  });

  it('não mostra erro ao limpar vencimento sem blur, mas submit inválido marca touched e bloqueia POST', async () => {
    const errorMsg = 'Informe um dia de vencimento entre 1 e 31.';
    await typeInto('#team-payment-due-day', '');
    expect(root().textContent).not.toContain(errorMsg);

    await clickSubmit();
    expect(httpMock.match(() => true)).toHaveLength(0);
    expect(root().textContent).toContain(errorMsg);
  });

  it('atualiza preview de primeiro vencimento no DOM em dd/MM/yyyy ao mudar paymentDueDay', async () => {
    const preview = (): string => root().querySelector('[data-testid="first-due-preview"]')?.textContent?.trim() ?? '';
    const expectedFor = (day: number): string =>
      `Primeiro vencimento: ${formatIsoDateBr(firstDueDateIso(day, new Date()))}`;

    expect(preview()).toBe(expectedFor(10));

    await typeInto('#team-payment-due-day', '31');
    expect(preview()).toBe(expectedFor(31));

    await typeInto('#team-payment-due-day', '5');
    expect(preview()).toBe(expectedFor(5));
    expect(preview()).toMatch(/^Primeiro vencimento: \d{2}\/\d{2}\/\d{4}$/);
  });

  it('preserva ids antigos, kind original, parseRentAmountToCents e campos funcionais', async () => {
    await selectOption('#team-payment-frequency', 'diaria');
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
    expect(root().querySelector<HTMLSelectElement>('#team-kind')?.value).toBe('racha_ancora');
    expect(parseRentAmountToCents('200,50')).toBe(20050);

    await typeInto('#team-name', 'Racha Tradicional');
    await typeInto('#team-rent', '200,50');
    await clickSubmit();
    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({ name: 'Racha Tradicional', kind: 'racha_ancora', rentAmountCents: 20050 });
    post.flush(makeTeam(), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
  });

  it('exibe role=alert em erro 400 e mantém o modelo digitado', async () => {
    await fillValidMensal();
    await typeInto('#team-name', 'Racha com Erro');
    await typeInto('#team-rent', '150,00');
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

  it('envia valorAvulsoCents 0 por padrão na diaria e reseta para 0,00 após 201', async () => {
    const createdSpy = vi.fn();
    fixture.componentInstance.created.subscribe(createdSpy);
    await selectOption('#team-payment-frequency', 'diaria');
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

  it('envia valorAvulsoCents 0 no mensal junto com mensalidade e expectativa preenchidas', async () => {
    await fillValidMensal();
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    expect(post.request.body).toMatchObject({
      valorAvulsoCents: 0,
      paymentFrequency: 'mensal',
      paymentDueDay: 10,
      memberMonthlyFeeCents: 5000,
      expectedMembers: 10,
      modality: 'society'
    });
    post.flush(makeTeam(), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    expect(root().querySelector<HTMLInputElement>('#team-avulso-amount')?.value).toBe('0,00');
  });

  it.each([
    ['25,50', 2550],
    ['1.250,00', 125000],
    ['20.000', 2000000]
  ])('converte valorAvulso %s em %i centavos usando parseRentAmountToCents', async (inputValue, expectedCents) => {
    await selectOption('#team-payment-frequency', 'diaria');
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
    await selectOption('#team-payment-frequency', 'diaria');
    await typeInto('#team-name', 'Racha Valida Avulso');
    await typeInto('#team-avulso-amount', invalid);
    expect(root().textContent).not.toContain(errorMsg);

    await blurField('#team-avulso-amount');
    expect(root().textContent).toContain(errorMsg);

    await clickSubmit();
    expect(httpMock.match(() => true)).toHaveLength(0);
  });

  it('mostra erro de valorAvulso e bloqueia POST ao submeter inválido ainda untouched', async () => {
    const errorMsg = 'Informe um valor de avulso válido (R$ 0,00 ou mais).';
    await selectOption('#team-payment-frequency', 'diaria');
    await typeInto('#team-name', 'Racha Submit Avulso');
    await typeInto('#team-avulso-amount', 'abc');
    await clickSubmit();
    expect(httpMock.match(() => true)).toHaveLength(0);
    expect(root().textContent).toContain(errorMsg);
  });

  it('não envia campos exclusivos do mensal no POST da diaria', async () => {
    await selectOption('#team-payment-frequency', 'diaria');
    await typeInto('#team-name', 'Racha Só Diária');
    await clickSubmit();

    const post = httpMock.expectOne((r) => r.method === 'POST' && r.url.endsWith('/api/teams'));
    const body = post.request.body as Record<string, unknown>;
    expect('memberMonthlyFeeCents' in body).toBe(false);
    expect('expectedMembers' in body).toBe(false);
    expect('weekdays' in body).toBe(false);
    post.flush(makeTeam(), { status: 201, statusText: 'Created' });
    await fixture.whenStable();
  });
});
