import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { signal, computed } from '@angular/core';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TeamContext } from '../../../core/team/team-context';
import { Team } from '../../../core/team/team.model';
import { TeamConfigPanel } from './team-config';

function makeTeam(overrides: Partial<Team> = {}): Team {
  return {
    id: 'team-1',
    name: 'Racha Teste',
    kind: 'racha_ancora',
    weekday: 'quinta-feira',
    startTime: '20:00',
    venueName: 'Arena',
    rentAmountCents: 30000,
    welcomeText: '',
    inviteCode: 'ABC123',
    role: 'presidente',
    createdBy: 'user-1',
    createdAt: '2026-01-01T00:00:00Z',
    paymentFrequency: 'mensal',
    paymentDueDay: 10,
    valorAvulsoCents: 5000,
    modality: 'society',
    weekdays: ['quinta-feira'],
    memberMonthlyFeeCents: 15000,
    expectedMembers: 20,
    ...overrides
  };
}

interface SetupResult {
  fixture: ComponentFixture<TeamConfigPanel>;
  httpMock: HttpTestingController;
  root: HTMLElement;
  loadTeams: ReturnType<typeof vi.fn>;
  addTeam: ReturnType<typeof vi.fn>;
  activeTeamSignal: ReturnType<typeof signal<Team | null>>;
  openModal: () => Promise<void>;
}

async function setup(initialTeam: Team | null): Promise<SetupResult> {
  const activeTeamSignal = signal<Team | null>(initialTeam);
  const activeRole = computed(() => activeTeamSignal()?.role ?? null);
  const activeTeamId = signal<string | null>(initialTeam?.id ?? null);
  const loadTeams = vi.fn().mockResolvedValue(undefined);
  const addTeam = vi.fn((team: Team) => {
    activeTeamSignal.set(team);
    activeTeamId.set(team.id);
  });

  TestBed.configureTestingModule({
    imports: [TeamConfigPanel],
    providers: [
      provideHttpClient(),
      provideHttpClientTesting(),
      {
        provide: TeamContext,
        useValue: { activeTeam: activeTeamSignal, activeRole, activeTeamId, loadTeams, addTeam }
      }
    ]
  });

  const fixture = TestBed.createComponent(TeamConfigPanel);
  fixture.detectChanges();
  await fixture.whenStable();
  const httpMock = TestBed.inject(HttpTestingController);
  const root = fixture.nativeElement as HTMLElement;

  return {
    fixture,
    httpMock,
    root,
    loadTeams,
    addTeam,
    activeTeamSignal,
    openModal: async () => {
      root.querySelector<HTMLButtonElement>('.edit-config-btn')!.click();
      fixture.detectChanges();
      await fixture.whenStable();
    }
  };
}

function setInputValue(el: HTMLInputElement, value: string): void {
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

function setSelectValue(el: HTMLSelectElement, value: string): void {
  el.value = value;
  el.dispatchEvent(new Event('change', { bubbles: true }));
}

function submitForm(form: HTMLFormElement): void {
  form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
}

function buttonByText(root: HTMLElement, selector: string, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll<HTMLButtonElement>(selector)).find(
    (b) => b.textContent?.trim() === text
  );
}

describe('TeamConfigPanel', () => {
  afterEach(() => {
    TestBed.inject(HttpTestingController).verify();
    vi.restoreAllMocks();
  });

  const visibilityCases: { label: string; team: Team | null; visible: boolean }[] = [
    { label: 'sem racha', team: null, visible: false },
    { label: 'membro', team: makeTeam({ role: 'membro' }), visible: false },
    { label: 'lockedAt', team: makeTeam({ lockedAt: '2026-10-01T00:00:00Z' }), visible: false },
    {
      label: 'tesoureira diária',
      team: makeTeam({ role: 'tesoureira', paymentFrequency: 'diaria' }),
      visible: false
    },
    {
      label: 'tesoureira mensal',
      team: makeTeam({ role: 'tesoureira', paymentFrequency: 'mensal' }),
      visible: true
    },
    {
      label: 'presidente diária',
      team: makeTeam({ role: 'presidente', paymentFrequency: 'diaria' }),
      visible: true
    },
    {
      label: 'presidente mensal',
      team: makeTeam({ role: 'presidente', paymentFrequency: 'mensal' }),
      visible: true
    }
  ];

  it.each(visibilityCases)('visibilidade de Editar: $label', async ({ team, visible }) => {
    const ctx = await setup(team);
    expect(!!ctx.root.querySelector('.edit-config-btn')).toBe(visible);
    if (team?.lockedAt) {
      expect(ctx.root.querySelector('.locked-note')?.textContent).toContain('somente leitura');
    }
  });

  it('não faz nenhuma requisição HTTP ao criar nem ao abrir o modal', async () => {
    const ctx = await setup(makeTeam());
    ctx.httpMock.expectNone(() => true);
    await ctx.openModal();
    expect(ctx.root.querySelector('[role="dialog"]')).not.toBeNull();
    ctx.httpMock.expectNone(() => true);

    const dialog = ctx.root.querySelector<HTMLElement>('[role="dialog"]')!;
    dialog.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    ctx.fixture.detectChanges();
    await ctx.fixture.whenStable();
    expect(ctx.root.querySelector('[role="dialog"]')).toBeNull();

    await ctx.openModal();
    ctx.root.querySelector<HTMLButtonElement>('button[aria-label="Fechar"]')!.click();
    ctx.fixture.detectChanges();
    await ctx.fixture.whenStable();
    expect(ctx.root.querySelector('[role="dialog"]')).toBeNull();
  });

  it('tesoureira mensal vê só mensalidade e competência e salva PATCH restrito', async () => {
    const ctx = await setup(
      makeTeam({ role: 'tesoureira', memberMonthlyFeeCents: 15000 })
    );
    await ctx.openModal();

    const root = ctx.root;
    expect(root.querySelector('#team-config-member-fee')).not.toBeNull();
    expect(root.querySelector<HTMLInputElement>('#team-config-member-fee')!.value).toBe('150,00');
    expect(root.querySelector('#team-config-apply-current')).not.toBeNull();
    expect(root.querySelector('.competence-warning')?.textContent).toContain('competência atual');
    expect(root.querySelector('.competence-warning')?.textContent).toContain('caixa');
    expect(root.querySelector('#team-config-valor-avulso')).toBeNull();
    expect(root.querySelector('#team-config-expected-members')).toBeNull();
    expect(root.querySelector('#team-config-payment-due-day')).toBeNull();
    expect(root.querySelector('.slot-weekday')).toBeNull();
    expect(root.textContent).not.toContain('Dias da semana do racha');
    expect(root.textContent).not.toContain('Mudar tipo do racha');

    setInputValue(root.querySelector<HTMLInputElement>('#team-config-member-fee')!, '180,50');
    const applyCheckbox = root.querySelector<HTMLInputElement>('#team-config-apply-current')!;
    applyCheckbox.click();
    ctx.fixture.detectChanges();

    submitForm(root.querySelector<HTMLFormElement>('form.edit-form')!);
    const req = ctx.httpMock.expectOne('/api/teams/team-1');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body).toEqual({ memberMonthlyFeeCents: 18050, applyToCurrentMonth: true });
    req.flush(makeTeam({ memberMonthlyFeeCents: 18050 }));
    await ctx.fixture.whenStable();
    await ctx.fixture.whenStable();

    expect(ctx.loadTeams).toHaveBeenCalledTimes(1);
    expect(root.querySelector('[role="dialog"]')).toBeNull();
  });

  it('presidente mensal vê todos os campos e envia PATCH completo', async () => {
    const ctx = await setup(makeTeam());
    await ctx.openModal();
    const root = ctx.root;

    expect(root.querySelector('#team-config-rent')).not.toBeNull();
    expect(root.querySelector('#team-config-valor-avulso')).not.toBeNull();
    expect(root.querySelector('#team-config-modality')).not.toBeNull();
    expect(root.querySelector('#team-config-member-fee')).not.toBeNull();
    expect(root.querySelector('#team-config-expected-members')).not.toBeNull();
    expect(root.querySelector('#team-config-payment-due-day')).not.toBeNull();
    expect(root.querySelector('legend')?.textContent).toBe('Dias da semana do racha');
    expect(root.querySelectorAll('.slot-weekday').length).toBe(1);
    expect(root.textContent).toContain('Mudar tipo do racha');

    setInputValue(root.querySelector<HTMLInputElement>('#team-config-valor-avulso')!, '60,00');
    setInputValue(root.querySelector<HTMLInputElement>('#team-config-expected-members')!, '25');
    setInputValue(root.querySelector<HTMLInputElement>('#team-config-payment-due-day')!, '15');

    buttonByText(root, 'button', 'Adicionar dia da semana')!.click();
    ctx.fixture.detectChanges();
    setSelectValue(root.querySelector<HTMLSelectElement>('#cfg-slot-weekday-1')!, 'sexta-feira');
    ctx.fixture.detectChanges();

    submitForm(root.querySelector<HTMLFormElement>('form.edit-form')!);
    const req = ctx.httpMock.expectOne('/api/teams/team-1');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body.valorAvulsoCents).toBe(6000);
    expect(req.request.body.expectedMembers).toBe(25);
    expect(req.request.body.paymentDueDay).toBe(15);
    expect(req.request.body.weekdays).toEqual(['quinta-feira', 'sexta-feira']);
    expect(req.request.body.scheduleSlots).toEqual([
      { weekday: 'quinta-feira', startTime: '20:00' },
      { weekday: 'sexta-feira', startTime: '20:00' }
    ]);
    req.flush(makeTeam());
    await ctx.fixture.whenStable();
    await ctx.fixture.whenStable();

    expect(ctx.loadTeams).toHaveBeenCalledTimes(1);
    expect(root.querySelector('[role="dialog"]')).toBeNull();
  });

  it('presidente mensal edita scheduleSlots existentes e envia horários e weekdays sincronizados', async () => {
    const ctx = await setup(
      makeTeam({
        scheduleSlots: [
          { weekday: 'terça-feira', startTime: '10:00' },
          { weekday: 'quinta-feira', startTime: '22:00' }
        ],
        weekdays: ['terça-feira', 'quinta-feira']
      })
    );
    await ctx.openModal();
    const root = ctx.root;

    const weekday0 = root.querySelector<HTMLSelectElement>('#cfg-slot-weekday-0')!;
    const weekday1 = root.querySelector<HTMLSelectElement>('#cfg-slot-weekday-1')!;
    const time0 = root.querySelector<HTMLInputElement>('#cfg-slot-time-0')!;
    const time1 = root.querySelector<HTMLInputElement>('#cfg-slot-time-1')!;
    expect(weekday0.value).toBe('terça-feira');
    expect(weekday1.value).toBe('quinta-feira');
    expect(time0.value).toBe('10:00');
    expect(time1.value).toBe('22:00');
    expect(root.querySelector('label[for="cfg-slot-weekday-0"]')).not.toBeNull();
    expect(root.querySelector('label[for="cfg-slot-time-0"]')).not.toBeNull();
    expect(root.querySelector('button[aria-label="Remover dia 1"]')?.getAttribute('title')).toBe(
      'Remover dia 1'
    );

    setInputValue(time1, '21:30');
    submitForm(root.querySelector<HTMLFormElement>('form.edit-form')!);
    const req = ctx.httpMock.expectOne('/api/teams/team-1');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body.scheduleSlots).toEqual([
      { weekday: 'terça-feira', startTime: '10:00' },
      { weekday: 'quinta-feira', startTime: '21:30' }
    ]);
    expect(req.request.body.weekdays).toEqual(['terça-feira', 'quinta-feira']);
    expect(req.request.body.rentAmountCents).toBe(30000);
    expect(req.request.body.memberMonthlyFeeCents).toBe(15000);
    expect(req.request.body.modality).toBe('society');
    req.flush(makeTeam());
    await ctx.fixture.whenStable();
    await ctx.fixture.whenStable();
    expect(root.querySelector('[role="dialog"]')).toBeNull();
  });

  it('mensal legado sem scheduleSlots usa fallback de weekdays + startTime e recarrega ao reabrir', async () => {
    const ctx = await setup(
      makeTeam({ scheduleSlots: undefined, weekdays: ['sábado'], startTime: '19:30' })
    );
    await ctx.openModal();
    let root = ctx.root;
    expect(root.querySelector<HTMLSelectElement>('#cfg-slot-weekday-0')!.value).toBe('sábado');
    expect(root.querySelector<HTMLInputElement>('#cfg-slot-time-0')!.value).toBe('19:30');

    root.querySelector<HTMLButtonElement>('button[aria-label="Fechar"]')!.click();
    ctx.fixture.detectChanges();
    await ctx.fixture.whenStable();

    ctx.activeTeamSignal.set(
      makeTeam({
        id: 'team-2',
        scheduleSlots: [{ weekday: 'domingo', startTime: '09:00' }],
        startTime: '09:00'
      })
    );
    await ctx.openModal();
    root = ctx.root;
    expect(root.querySelector<HTMLSelectElement>('#cfg-slot-weekday-0')!.value).toBe('domingo');
    expect(root.querySelector<HTMLInputElement>('#cfg-slot-time-0')!.value).toBe('09:00');

    submitForm(root.querySelector<HTMLFormElement>('form.edit-form')!);
    const req = ctx.httpMock.expectOne('/api/teams/team-2');
    expect(req.request.body.scheduleSlots).toEqual([{ weekday: 'domingo', startTime: '09:00' }]);
    expect(req.request.body.weekdays).toEqual(['domingo']);
    req.flush(makeTeam({ id: 'team-2' }));
    await ctx.fixture.whenStable();
  });

  it('bloqueia PATCH quando há dias repetidos ou horário vazio e mostra erro', async () => {
    const ctx = await setup(
      makeTeam({
        scheduleSlots: [{ weekday: 'terça-feira', startTime: '10:00' }],
        weekdays: ['terça-feira']
      })
    );
    await ctx.openModal();
    const root = ctx.root;

    buttonByText(root, 'button', 'Adicionar dia da semana')!.click();
    ctx.fixture.detectChanges();
    setSelectValue(root.querySelector<HTMLSelectElement>('#cfg-slot-weekday-1')!, 'terça-feira');
    submitForm(root.querySelector<HTMLFormElement>('form.edit-form')!);
    ctx.fixture.detectChanges();
    await ctx.fixture.whenStable();

    ctx.httpMock.expectNone((r) => r.method === 'PATCH');
    expect(root.querySelector('p.field-error')?.textContent).toContain('Não repita');
    expect(root.querySelector('[role="dialog"]')).not.toBeNull();

    setSelectValue(root.querySelector<HTMLSelectElement>('#cfg-slot-weekday-1')!, 'quinta-feira');
    setInputValue(root.querySelector<HTMLInputElement>('#cfg-slot-time-0')!, '');
    submitForm(root.querySelector<HTMLFormElement>('form.edit-form')!);
    ctx.fixture.detectChanges();
    await ctx.fixture.whenStable();

    ctx.httpMock.expectNone((r) => r.method === 'PATCH');
    expect(root.querySelector('p.field-error')?.textContent).toContain('horário');
    expect(root.querySelector('[role="dialog"]')).not.toBeNull();
  });

  it('respeita limites de 1 a 7 linhas nos botões adicionar/remover', async () => {
    const ctx = await setup(makeTeam());
    await ctx.openModal();
    const root = ctx.root;
    const addBtn = () => buttonByText(root, 'button', 'Adicionar dia da semana')!;
    const removeBtn = () => root.querySelector<HTMLButtonElement>('button[aria-label="Remover dia 1"]')!;

    expect(removeBtn().disabled).toBe(true);
    for (let i = 0; i < 6; i++) addBtn().click();
    ctx.fixture.detectChanges();
    expect(root.querySelectorAll('.slot-weekday').length).toBe(7);
    expect(addBtn().disabled).toBe(true);
    addBtn().click();
    expect(root.querySelectorAll('.slot-weekday').length).toBe(7);

    root.querySelector<HTMLButtonElement>('button[aria-label="Remover dia 2"]')!.click();
    ctx.fixture.detectChanges();
    expect(root.querySelectorAll('.slot-weekday').length).toBe(6);
    expect(addBtn().disabled).toBe(false);
  });

  it('presidente em diária envia PATCH sem campos mensais', async () => {
    const ctx = await setup(makeTeam({ paymentFrequency: 'diaria' }));
    await ctx.openModal();
    expect(ctx.root.querySelector('form.edit-form')?.textContent).not.toContain(
      'Dias da semana do racha'
    );
    submitForm(ctx.root.querySelector<HTMLFormElement>('form.edit-form')!);
    const req = ctx.httpMock.expectOne('/api/teams/team-1');
    expect(Object.keys(req.request.body).sort()).toEqual(
      ['modality', 'rentAmountCents', 'valorAvulsoCents'].sort()
    );
    req.flush(makeTeam({ paymentFrequency: 'diaria' }));
    await ctx.fixture.whenStable();
  });

  it('racha derivado mostra bloqueio de mudança de tipo sem botão Derivar', async () => {
    const ctx = await setup(makeTeam({ originTeamId: 'team-origin' }));
    await ctx.openModal();
    expect(ctx.root.querySelector('.derived-block-note')?.textContent).toContain(
      'não pode gerar um novo racha derivado'
    );
    expect(buttonByText(ctx.root, 'button', 'Derivar novo racha')).toBeUndefined();
  });

  it('presidente em diária derivando para mensal valida antes de POST e seleciona novo racha no sucesso', async () => {
    const ctx = await setup(makeTeam({ paymentFrequency: 'diaria', weekdays: undefined }));
    await ctx.openModal();
    const root = ctx.root;
    const switchForm = root.querySelector<HTMLFormElement>('form.switch-form')!;

    setInputValue(root.querySelector<HTMLInputElement>('#switch-rent-amount')!, '0');
    submitForm(switchForm);
    await ctx.fixture.whenStable();
    ctx.httpMock.expectNone(() => true);
    expect(ctx.root.querySelector('[role="dialog"]')).not.toBeNull();

    root.querySelector<HTMLInputElement>('#switch-freq-diaria')!.click();
    ctx.fixture.detectChanges();
    submitForm(switchForm);
    await ctx.fixture.whenStable();
    ctx.httpMock.expectNone(() => true);
    ctx.fixture.detectChanges();
    expect(root.textContent).toContain('Escolha um tipo diferente do atual');

    root.querySelector<HTMLInputElement>('#switch-freq-mensal')!.click();
    ctx.fixture.detectChanges();
    setInputValue(root.querySelector<HTMLInputElement>('#switch-rent-amount')!, '420,00');
    setInputValue(root.querySelector<HTMLInputElement>('#switch-member-fee')!, '110,00');
    setInputValue(root.querySelector<HTMLInputElement>('#switch-expected-members')!, '30');
    setInputValue(root.querySelector<HTMLInputElement>('#switch-payment-due-day')!, '5');
    const saturday = Array.from(root.querySelectorAll<HTMLInputElement>('.switch-weekday')).find(
      (w) => w.value === 'sábado'
    )!;
    if (!saturday.checked) saturday.click();
    ctx.fixture.detectChanges();

    submitForm(switchForm);
    const req = ctx.httpMock.expectOne('/api/teams/team-1/switch-frequency');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toMatchObject({
      paymentFrequency: 'mensal',
      rentAmountCents: 42000,
      memberMonthlyFeeCents: 11000,
      expectedMembers: 30,
      paymentDueDay: 5
    });
    expect(req.request.body.weekdays).toEqual(
      expect.arrayContaining(['quinta-feira', 'sábado'])
    );
    const teamB = makeTeam({
      id: 'team-b',
      name: 'Mensal - Racha Teste',
      paymentFrequency: 'mensal',
      rentAmountCents: 42000
    });
    req.flush(teamB, { status: 201, statusText: 'Created' });
    await ctx.fixture.whenStable();
    await ctx.fixture.whenStable();
    ctx.fixture.detectChanges();

    expect(ctx.addTeam).toHaveBeenCalledWith(teamB);
    expect(ctx.loadTeams).toHaveBeenCalledTimes(1);
    expect(ctx.activeTeamSignal()).toEqual(teamB);
    expect(root.querySelector('[role="dialog"]')).toBeNull();
  });

  it('erro 403 exibe role=alert e mantém modal aberto', async () => {
    const ctx = await setup(makeTeam());
    await ctx.openModal();
    submitForm(ctx.root.querySelector<HTMLFormElement>('form.edit-form')!);
    ctx.httpMock
      .expectOne('/api/teams/team-1')
      .flush({ message: 'forbidden' }, { status: 403, statusText: 'Forbidden' });
    await ctx.fixture.whenStable();
    ctx.fixture.detectChanges();
    expect(ctx.root.querySelector('[role="alert"]')?.textContent).toContain(
      'Sem permissão para alterar este campo.'
    );
    expect(ctx.root.querySelector('[role="dialog"]')).not.toBeNull();
    expect(ctx.addTeam).not.toHaveBeenCalled();
  });

  it('erro 409 exibe role=alert e mantém modal aberto sem addTeam na derivação', async () => {
    const ctx = await setup(makeTeam());
    await ctx.openModal();
    submitForm(ctx.root.querySelector<HTMLFormElement>('form.edit-form')!);
    ctx.httpMock
      .expectOne('/api/teams/team-1')
      .flush({ code: 'TEAM_LOCKED' }, { status: 409, statusText: 'Conflict' });
    await ctx.fixture.whenStable();
    ctx.fixture.detectChanges();
    expect(ctx.root.querySelector('[role="alert"]')?.textContent).toContain(
      'Este racha está encerrado e é somente leitura.'
    );
    expect(ctx.root.querySelector('[role="dialog"]')).not.toBeNull();
    expect(ctx.addTeam).not.toHaveBeenCalled();
  });
});
