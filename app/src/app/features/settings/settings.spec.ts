import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../core/auth/auth.service';
import { TeamContext } from '../../core/team/team-context';
import { Team } from '../../core/team/team.model';
import { Settings } from './settings';

const CREATED_TEAM: Team = {
  id: 'team-nova',
  name: 'Racha Nova',
  kind: 'racha_ancora',
  weekday: 'terça-feira',
  startTime: '20:00',
  venueName: 'Arena B',
  rentAmountCents: 15000,
  welcomeText: '',
  inviteCode: 'NOVA99',
  role: 'presidente',
  createdBy: 'u1',
  createdAt: '2026-01-01T00:00:00Z'
};

describe('Settings', () => {
  let httpMock: HttpTestingController;
  let fixture: ComponentFixture<Settings>;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      imports: [Settings],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(Settings);
    fixture.detectChanges();
  });

  afterEach(() => {
    httpMock.verify();
    localStorage.clear();
  });

  function root(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function buttonByText(text: string): HTMLButtonElement {
    const btn = Array.from(root().querySelectorAll('button')).find((b) => b.textContent?.includes(text));
    if (!btn) throw new Error(`Botão não encontrado: ${text}`);
    return btn;
  }

  async function typeInto(selector: string, value: string): Promise<void> {
    const input = root().querySelector<HTMLInputElement>(selector);
    if (!input) throw new Error(`Input não encontrado: ${selector}`);
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await fixture.whenStable();
  }

  it('emite logoutRequested pelo botão Sair posicionado ao final do conteúdo', () => {
    const emitted = vi.fn();
    fixture.componentInstance.logoutRequested.subscribe(emitted);

    const buttons = Array.from(root().querySelectorAll<HTMLButtonElement>('.settings-page button'));
    const lastAction = buttons[buttons.length - 1];
    expect(lastAction.textContent?.trim()).toBe('Sair');

    lastAction.click();
    expect(emitted).toHaveBeenCalledTimes(1);
  });

  it('Criar novo racha abre e fecha o formulário e emite rachaCreated após POST 201', async () => {
    const emitted = vi.fn();
    fixture.componentInstance.rachaCreated.subscribe(emitted);

    const toggle = buttonByText('Criar novo racha');
    expect(root().querySelector('#team-name')).toBeNull();
    expect(toggle.getAttribute('aria-expanded')).toBe('false');

    toggle.click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(root().querySelector('#team-name')).toBeTruthy();
    expect(toggle.getAttribute('aria-expanded')).toBe('true');

    toggle.click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(root().querySelector('#team-name')).toBeNull();

    buttonByText('Criar novo racha').click();
    await fixture.whenStable();
    fixture.detectChanges();

    await typeInto('#team-name', 'Racha Nova');
    const weekdaySlot = root().querySelector<HTMLSelectElement>('#schedule-weekday-0');
    if (!weekdaySlot) throw new Error('Select não encontrado: #schedule-weekday-0');
    weekdaySlot.value = 'terça-feira';
    weekdaySlot.dispatchEvent(new Event('change', { bubbles: true }));
    await fixture.whenStable();
    await typeInto('#team-rent', '150,00');
    await typeInto('#team-member-monthly-fee', '160,00');

    root().querySelector<HTMLButtonElement>('app-create-racha-form button[type="submit"]')?.click();
    await fixture.whenStable();

    const post = httpMock.expectOne((r) => r.url === '/api/teams' && r.method === 'POST');
    expect(post.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    expect(post.request.body).toMatchObject({ name: 'Racha Nova', rentAmountCents: 15000 });
    post.flush(CREATED_TEAM, { status: 201, statusText: 'Created' });

    await fixture.whenStable();
    fixture.detectChanges();

    expect(emitted).toHaveBeenCalledTimes(1);
    expect(emitted).toHaveBeenCalledWith(CREATED_TEAM);
    expect(root().querySelector('#team-name')).toBeNull();
    expect(TestBed.inject(TeamContext).activeTeamId()).toBe('team-nova');
  });
});
