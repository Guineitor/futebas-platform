import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, output, signal } from '@angular/core';
import { FormField, form, maxLength, minLength, required, submit, validate } from '@angular/forms/signals';
import { firstValueFrom } from 'rxjs';
import { TeamApiService } from '../../../core/team/team-api.service';
import { TeamContext } from '../../../core/team/team-context';
import { CreateTeamRequest, Team, TeamKind } from '../../../core/team/team.model';

interface CreateRachaFormModel {
  name: string;
  kind: TeamKind;
  weekday: string;
  startTime: string;
  venueName: string;
  rentAmount: string;
  welcomeText: string;
}

const INITIAL_CREATE_MODEL: CreateRachaFormModel = {
  name: '',
  kind: 'racha_ancora',
  weekday: '',
  startTime: '',
  venueName: '',
  rentAmount: '0,00',
  welcomeText: ''
};

export function parseRentAmountToCents(value: string): number | null {
  const raw = value.trim();
  if (!raw) return null;
  const thousandsOnly = /^\d{1,3}(\.\d{3})+$/.test(raw);
  const normalized = raw.includes(',')
    ? raw.replace(/\./g, '').replace(',', '.')
    : thousandsOnly ? raw.replace(/\./g, '') : raw;
  const amount = Number(normalized);
  return Number.isFinite(amount) && amount >= 0 ? Math.round(amount * 100) : null;
}

function apiErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof HttpErrorResponse && typeof err.error === 'object' && err.error !== null) {
    const outer = err.error as { error?: unknown };
    if (typeof outer.error === 'object' && outer.error !== null) {
      const inner = outer.error as { message?: unknown };
      if (typeof inner.message === 'string' && inner.message.trim()) return inner.message;
    }
  }
  return fallback;
}

@Component({
  selector: 'app-create-racha-form',
  imports: [FormField],
  templateUrl: './create-racha-form.html',
  styleUrl: './create-racha-form.css'
})
export class CreateRachaForm {
  private readonly api = inject(TeamApiService);
  private readonly teamContext = inject(TeamContext);

  readonly created = output<Team>();

  protected readonly createError = signal('');
  protected readonly creating = signal(false);

  protected readonly createModel = signal<CreateRachaFormModel>({ ...INITIAL_CREATE_MODEL });
  protected readonly createForm = form(this.createModel, (path) => {
    required(path.name, { message: 'Informe o nome do racha.' });
    minLength(path.name, 2, { message: 'Use pelo menos 2 caracteres no nome.' });
    maxLength(path.name, 80, { message: 'Use no máximo 80 caracteres no nome.' });
    required(path.kind);
    maxLength(path.weekday, 20);
    maxLength(path.startTime, 10);
    maxLength(path.venueName, 120);
    maxLength(path.welcomeText, 500);
    validate(path.rentAmount, ({ value }) =>
      parseRentAmountToCents(value()) === null
        ? { kind: 'rentAmount', message: 'Informe um valor de aluguel válido (R$ 0,00 ou mais).' }
        : null
    );
  });

  protected onCreateSubmit(event: Event): void {
    event.preventDefault();
    this.createError.set('');
    void submit(this.createForm, {
      action: async (field) => {
        const value = field().value();
        const rentAmountCents = parseRentAmountToCents(value.rentAmount) ?? 0;
        this.creating.set(true);
        try {
          const body: CreateTeamRequest = {
            name: value.name.trim(),
            kind: value.kind,
            rentAmountCents,
            weekday: value.weekday.trim(),
            startTime: value.startTime.trim(),
            venueName: value.venueName.trim(),
            welcomeText: value.welcomeText.trim()
          };
          const team = await firstValueFrom(this.api.createTeam(body));
          this.teamContext.addTeam(team);
          this.createModel.set({ ...INITIAL_CREATE_MODEL });
          this.createError.set('');
          this.created.emit(team);
        } catch (err) {
          this.createError.set(apiErrorMessage(err, 'Não foi possível criar o racha. Tente novamente.'));
        } finally {
          this.creating.set(false);
        }
        return undefined;
      }
    });
  }
}
