import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthService } from '../../../core/auth/auth.service';
import { ExternalMemberModal } from './external-member-modal';

describe('ExternalMemberModal', () => {
  let fixture: ComponentFixture<ExternalMemberModal>;
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [ExternalMemberModal],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'test-token' } },
      ],
    });

    httpMock = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(ExternalMemberModal);
    fixture.componentRef.setInput('teamId', 'team-1');
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function openModal(): Promise<void> {
    fixture.componentRef.setInput('open', true);
    await fixture.whenStable();
    fixture.detectChanges();
  }

  function setNickname(value: string): void {
    const input = fixture.nativeElement.querySelector('#external-member-nickname') as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
  }

  async function submitForm(): Promise<void> {
    const formEl = fixture.nativeElement.querySelector('form') as HTMLFormElement;
    formEl.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    await fixture.whenStable();
    fixture.detectChanges();
  }

  function pressEscape(): void {
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
  }

  it('não renderiza dialog fechado e renderiza título e input rotulado ao abrir', async () => {
    await fixture.whenStable();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).toBeNull();

    const trigger = document.createElement('button');
    document.body.appendChild(trigger);
    trigger.focus();

    await openModal();

    const dialog = fixture.nativeElement.querySelector('[role="dialog"]') as HTMLElement;
    expect(dialog).not.toBeNull();
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    expect(dialog.querySelector('h2')?.textContent).toContain('Adicionar membro externo');
    const label = fixture.nativeElement.querySelector('label[for="external-member-nickname"]');
    expect(label?.textContent).toContain('Nome ou apelido da pessoa sem conta');
    expect(document.activeElement?.id).toBe('external-member-nickname');

    pressEscape();
    fixture.componentRef.setInput('open', false);
    fixture.detectChanges();
    expect(document.activeElement).toBe(trigger);
    trigger.remove();
  });

  it('bloqueia POST e exibe erro de validação para nickname com 1 ou mais de 80 caracteres', async () => {
    await openModal();

    setNickname('A');
    await submitForm();

    httpMock.expectNone('/api/teams/team-1/externals');
    expect(fixture.nativeElement.querySelector('.field-error')?.textContent).toContain(
      'Informe um nome ou apelido de 2 a 80 caracteres.',
    );
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();

    setNickname('A'.repeat(81));
    await submitForm();

    httpMock.expectNone('/api/teams/team-1/externals');
    expect(fixture.nativeElement.querySelector('.field-error')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
  });

  it('envia nickname com trim no POST, emite saved com Bearer e não emite closed automaticamente', async () => {
    await openModal();

    const savedSpy = vi.fn();
    const closedSpy = vi.fn();
    fixture.componentInstance.saved.subscribe(savedSpy);
    fixture.componentInstance.closed.subscribe(closedSpy);

    setNickname(' Bia Silva ');
    await submitForm();

    const req = httpMock.expectOne('/api/teams/team-1/externals');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ nickname: 'Bia Silva' });
    expect(req.request.headers.get('Authorization')).toBe('Bearer test-token');
    expect(fixture.componentInstance.submitting()).toBe(true);

    const item = { id: 'e1', nickname: 'Bia Silva', active: true };
    req.flush(item);
    await fixture.whenStable();
    fixture.detectChanges();

    expect(savedSpy).toHaveBeenCalledTimes(1);
    expect(savedSpy).toHaveBeenCalledWith(item);
    expect(closedSpy).not.toHaveBeenCalled();
    expect(fixture.componentInstance.submitting()).toBe(false);
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
  });

  it('exibe mensagem do backend em role=alert em erro 422 e mantém o modal aberto', async () => {
    await openModal();

    setNickname('Bia Silva');
    await submitForm();

    const req = httpMock.expectOne('/api/teams/team-1/externals');
    req.flush(
      { error: { code: 'VALIDATION_ERROR', message: 'Nome já cadastrado' } },
      { status: 422, statusText: 'Unprocessable Entity' },
    );
    await fixture.whenStable();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('[role="alert"]')?.textContent).toContain(
      'Nome já cadastrado',
    );
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();
    expect(fixture.componentInstance.submitting()).toBe(false);
  });

  it('emite closed ao clicar em Cancelar ou Esc, mas bloqueia Esc durante submit pendente', async () => {
    await openModal();
    const closedSpy = vi.fn();
    fixture.componentInstance.closed.subscribe(closedSpy);

    const cancelButton = Array.from(
      fixture.nativeElement.querySelectorAll('button') as NodeListOf<HTMLButtonElement>,
    ).find((btn) => btn.textContent?.trim() === 'Cancelar');
    cancelButton?.click();
    fixture.detectChanges();
    expect(closedSpy).toHaveBeenCalledTimes(1);

    await openModal();
    pressEscape();
    expect(closedSpy).toHaveBeenCalledTimes(2);

    await openModal();
    setNickname('Bia Silva');
    await submitForm();

    const req = httpMock.expectOne('/api/teams/team-1/externals');
    pressEscape();
    expect(closedSpy).toHaveBeenCalledTimes(2);
    expect(fixture.nativeElement.querySelector('[role="dialog"]')).not.toBeNull();

    req.flush({ id: 'e2', nickname: 'Bia Silva', active: true });
    await fixture.whenStable();
  });
});
