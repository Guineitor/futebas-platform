import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, output, signal } from '@angular/core';
import { FormField, form, maxLength, minLength, required, submit, validate } from '@angular/forms/signals';
import { firstValueFrom } from 'rxjs';
import { TeamApiService } from '../../../core/team/team-api.service';
import { TeamContext } from '../../../core/team/team-context';
import { CreateTeamRequest, Modality, PaymentFrequency, Team, TeamKind } from '../../../core/team/team.model';

export interface CreateRachaFormModel {
  name: string;
  kind: TeamKind;
  weekday: string;
  startTime: string;
  venueName: string;
  rentAmount: string;
  valorAvulso: string;
  welcomeText: string;
  paymentFrequency: PaymentFrequency;
  paymentDueDay: string;
  modality: Modality;
  memberMonthlyFee: string;
  expectedMembers: string;
  weekdays: string[];
}

export const INITIAL_CREATE_MODEL: CreateRachaFormModel = {
  name: '',
  kind: 'racha_ancora',
  weekday: '',
  startTime: '',
  venueName: '',
  rentAmount: '0,00',
  valorAvulso: '0,00',
  welcomeText: '',
  paymentFrequency: 'mensal',
  paymentDueDay: '10',
  modality: 'society',
  memberMonthlyFee: '0,00',
  expectedMembers: '10',
  weekdays: []
};

export const WEEKDAY_OPTIONS = [
  { value: 'segunda-feira', label: 'Segunda-feira', slug: 'segunda' },
  { value: 'terça-feira', label: 'Terça-feira', slug: 'terca' },
  { value: 'quarta-feira', label: 'Quarta-feira', slug: 'quarta' },
  { value: 'quinta-feira', label: 'Quinta-feira', slug: 'quinta' },
  { value: 'sexta-feira', label: 'Sexta-feira', slug: 'sexta' },
  { value: 'sábado', label: 'Sábado', slug: 'sabado' },
  { value: 'domingo', label: 'Domingo', slug: 'domingo' }
] as const;

function toLocalIso(year: number, month: number, day: number): string {
  const mm = String(month + 1).padStart(2, '0');
  const dd = String(day).padStart(2, '0');
  return `${year}-${mm}-${dd}`;
}

export function firstDueDateIso(paymentDueDay: number, today: Date): string {
  const y = today.getFullYear();
  const m = today.getMonth();
  const todayDay = today.getDate();
  const lastDayOf = (year: number, month: number): number => new Date(year, month + 1, 0).getDate();

  const dayClamped = Math.min(paymentDueDay, lastDayOf(y, m));
  if (todayDay <= dayClamped) {
    return toLocalIso(y, m, dayClamped);
  }

  const nextMonthIndex = m + 1;
  const ny = nextMonthIndex > 11 ? y + 1 : y;
  const nm = nextMonthIndex > 11 ? 0 : nextMonthIndex;
  const nextDay = Math.min(paymentDueDay, lastDayOf(ny, nm));
  return toLocalIso(ny, nm, nextDay);
}

export function formatIsoDateBr(iso: string): string {
  const [year, month, day] = iso.split('-');
  return `${day}/${month}/${year}`;
}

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
  protected readonly weekdayOptions = WEEKDAY_OPTIONS;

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
    required(path.modality, { message: 'Informe a modalidade.' });
    validate(path.rentAmount, ({ value, valueOf }) => {
      const cents = parseRentAmountToCents(value());
      if (cents === null) {
        return { kind: 'rentAmount', message: 'Informe um valor de aluguel válido (R$ 0,00 ou mais).' };
      }
      if (valueOf(path.paymentFrequency) === 'mensal' && cents <= 0) {
        return { kind: 'rentAmountMensal', message: 'Informe um valor mensal da quadra maior que zero.' };
      }
      return null;
    });
    validate(path.valorAvulso, ({ value }) =>
      parseRentAmountToCents(value()) === null
        ? { kind: 'valorAvulso', message: 'Informe um valor de avulso válido (R$ 0,00 ou mais).' }
        : null
    );
    required(path.paymentFrequency, { message: 'Informe a periodicidade do pagamento.' });
    validate(path.paymentDueDay, ({ value, valueOf }) => {
      if (valueOf(path.paymentFrequency) !== 'mensal') return null;
      const raw = value().trim();
      const valid = /^\d{1,2}$/.test(raw) && Number(raw) >= 1 && Number(raw) <= 31;
      return valid
        ? null
        : { kind: 'paymentDueDay', message: 'Informe um dia de vencimento entre 1 e 31.' };
    });
    validate(path.memberMonthlyFee, ({ value, valueOf }) => {
      if (valueOf(path.paymentFrequency) !== 'mensal') return null;
      const cents = parseRentAmountToCents(value());
      return cents !== null && cents > 0
        ? null
        : { kind: 'memberMonthlyFee', message: 'Informe um valor mensal por mensalista maior que zero.' };
    });
    validate(path.expectedMembers, ({ value, valueOf }) => {
      if (valueOf(path.paymentFrequency) !== 'mensal') return null;
      const raw = value().trim();
      const valid = /^\d+$/.test(raw) && Number(raw) >= 1;
      return valid
        ? null
        : { kind: 'expectedMembers', message: 'Informe uma expectativa de mensalistas de pelo menos 1.' };
    });
  });

  protected readonly isMensal = computed(() => this.createForm.paymentFrequency().value() === 'mensal');

  protected readonly firstDuePreview = computed(() => {
    const raw = this.createForm.paymentDueDay().value().trim();
    const parsed = Number(raw);
    const day = /^\d{1,2}$/.test(raw) && parsed >= 1 && parsed <= 31 ? parsed : 10;
    return formatIsoDateBr(firstDueDateIso(day, new Date()));
  });

  protected isWeekdaySelected(day: string): boolean {
    return this.createModel().weekdays.includes(day);
  }

  protected toggleWeekday(day: string, event: Event): void {
    const checked = (event.target as HTMLInputElement).checked;
    this.createModel.update((current) => {
      const selected = new Set(current.weekdays);
      if (checked) selected.add(day);
      else selected.delete(day);
      const ordered = WEEKDAY_OPTIONS.map((option) => option.value).filter((value) => selected.has(value));
      return { ...current, weekdays: ordered };
    });
  }

  protected onCreateSubmit(event: Event): void {
    event.preventDefault();
    this.createError.set('');
    void submit(this.createForm, {
      action: async (field) => {
        const value = field().value();
        const isMensal = value.paymentFrequency === 'mensal';
        const rentAmountCents = parseRentAmountToCents(value.rentAmount) ?? 0;
        this.creating.set(true);
        try {
          const body: CreateTeamRequest = {
            name: value.name.trim(),
            kind: value.kind,
            rentAmountCents,
            valorAvulsoCents: parseRentAmountToCents(value.valorAvulso) ?? 0,
            weekday: value.weekday.trim(),
            startTime: value.startTime.trim(),
            venueName: value.venueName.trim(),
            welcomeText: value.welcomeText.trim(),
            paymentFrequency: value.paymentFrequency,
            paymentDueDay: isMensal ? Number(value.paymentDueDay.trim()) : null,
            modality: value.modality
          };
          if (isMensal) {
            const weekdaysFinais = value.weekdays.length > 0
              ? value.weekdays
              : (value.weekday ? [value.weekday] : []);
            body.weekdays = weekdaysFinais;
            body.weekday = weekdaysFinais[0] ?? value.weekday;
            body.memberMonthlyFeeCents = parseRentAmountToCents(value.memberMonthlyFee) ?? 0;
            body.expectedMembers = Number(value.expectedMembers.trim());
          }
          const team = await firstValueFrom(this.api.createTeam(body));
          this.teamContext.addTeam(team);
          this.createModel.set({ ...INITIAL_CREATE_MODEL, weekdays: [] });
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
