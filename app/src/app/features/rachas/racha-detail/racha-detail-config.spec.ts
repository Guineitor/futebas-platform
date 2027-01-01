import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { TeamContext } from '../../../core/team/team-context';
import type { Role, Team } from '../../../core/team/team.model';
import { RachaDetail } from './racha-detail';

const BASE_TEAM: Team = {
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
  paymentFrequency: 'diaria',
};

describe('RachaDetail — configuração e informações mensais', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<RachaDetail>;
  const activeTeam = signal<Team | null>(BASE_TEAM);
  const activeRole = signal<Role | null>('presidente');
  const activeTeamId = signal<string | null>(BASE_TEAM.id);

  beforeEach(() => {
    activeTeam.set(BASE_TEAM);
    activeRole.set('presidente');
    activeTeamId.set(BASE_TEAM.id);
    TestBed.configureTestingModule({
      imports: [RachaDetail],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: TeamContext, useValue: { activeTeam, activeRole, activeTeamId } },
      ],
    });
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function createExpanded(overrides: Partial<Team> = {}): Promise<HTMLElement> {
    const team: Team = { ...BASE_TEAM, ...overrides };
    activeTeam.set(team);
    activeTeamId.set(team.id);
    fixture = TestBed.createComponent(RachaDetail);
    fixture.componentRef.setInput('team', team);
    fixture.detectChanges();
    httpMock.expectOne(`/api/teams/${team.id}/members`).flush({ members: [] });
    httpMock.expectOne(`/api/teams/${team.id}/externals`).flush({ externals: [] });
    await fixture.whenStable();

    (fixture.nativeElement.querySelector('.detail-toggle') as HTMLButtonElement).click();
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  function configEditButton(host: HTMLElement): HTMLButtonElement | undefined {
    return Array.from(host.querySelectorAll('app-team-config-panel button')).find((button) =>
      button.textContent?.includes('Editar configurações'),
    ) as HTMLButtonElement | undefined;
  }

  it('exibe label traduzida da modalidade nos modos diário e mensal com fallback Society', async () => {
    const cases: Array<[string | undefined, string]> = [
      ['futsal', 'Futsal'],
      ['varzea', 'Várzea'],
      ['outros', 'Outros'],
      [undefined, 'Society'],
      ['desconhecida', 'Society'],
    ];
    for (const [modality, label] of cases) {
      const host = await createExpanded({ modality: modality as Team['modality'] });
      expect(host.querySelector('.detail-modality')?.textContent).toContain(label);
      fixture.destroy();
      httpMock.verify();
    }

    const monthlyHost = await createExpanded({ paymentFrequency: 'mensal', modality: 'futsal' });
    expect(monthlyHost.querySelector('.detail-modality')?.textContent).toContain('Futsal');
  });

  it('exibe expectativa, dias efetivos e mensalidade formatada no modo mensal', async () => {
    const host = await createExpanded({
      paymentFrequency: 'mensal',
      weekdays: ['terça-feira', 'quinta-feira'],
      weekday: 'sábado',
      expectedMembers: 14,
      memberMonthlyFeeCents: 12000,
    });

    expect(host.querySelector('.detail-weekdays')?.textContent).toContain(
      'Dias da semana: Terça-feira, Quinta-feira',
    );
    expect(host.querySelector('.detail-expected-members')?.textContent).toContain(
      'Expectativa de mensalistas: 14',
    );
    expect(host.querySelector('.detail-member-fee')?.textContent).toContain('R$ 120,00');
  });

  it('usa weekday como fallback e não exibe campos mensais no modo diário', async () => {
    const fallbackHost = await createExpanded({
      paymentFrequency: 'mensal',
      weekdays: [],
      weekday: 'quarta-feira',
    });
    expect(fallbackHost.querySelector('.detail-weekdays')?.textContent).toContain('Quarta-feira');
    fixture.destroy();
    httpMock.verify();

    const dailyHost = await createExpanded({
      paymentFrequency: 'diaria',
      expectedMembers: 14,
      memberMonthlyFeeCents: 12000,
    });
    expect(dailyHost.querySelector('.detail-expected-members')).toBeNull();
    expect(dailyHost.querySelector('.detail-member-fee')).toBeNull();
  });

  it('exibe aviso de racha antigo com lockedAt e esconde edição do TeamConfigPanel', async () => {
    const host = await createExpanded({ lockedAt: '2026-11-01T00:00:00Z' });

    const banner = host.querySelector('[data-testid="locked-banner"]');
    expect(banner?.textContent).toContain('Racha antigo — somente leitura.');
    expect(configEditButton(host)).toBeUndefined();
    httpMock.expectNone((req) => req.method !== 'GET');
  });

  it('renderiza botão Editar configurações para presidente sem travamento sem HTTP extra', async () => {
    const host = await createExpanded({ lockedAt: null });

    expect(host.querySelector('app-team-config-panel')).not.toBeNull();
    expect(configEditButton(host)).toBeDefined();
    expect(host.querySelector('.locked-banner')).toBeNull();
  });
});
