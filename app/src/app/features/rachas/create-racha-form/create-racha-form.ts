import { HttpErrorResponse } from '@angular/common/http';
import { Component, computed, inject, output, signal } from '@angular/core';
import { FormField, form, maxLength, minLength, required, submit, validate } from '@angular/forms/signals';
import { LucidePlus, LucideX } from '@lucide/angular';
import { firstValueFrom } from 'rxjs';
import { TeamApiService } from '../../../core/team/team-api.service';
import { TeamContext } from '../../../core/team/team-context';
import { CreateTeamRequest, Modality, PaymentFrequency, ScheduleSlot, Team, TeamKind } from '../../../core/team/team.model';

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
  scheduleSlots: ScheduleSlot[];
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
  weekdays: [],
  scheduleSlots: [{ weekday: '', startTime: '20:00' }]
};

function freshInitialModel(): CreateRachaFormModel {
  return {
    ...INITIAL_CREATE_MODEL,
    weekdays: [...INITIAL_CREATE_MODEL.weekdays],
    scheduleSlots: INITIAL_CREATE_MODEL.scheduleSlots.map((s) => ({ ...s }))
  };
}

export const WEEKDAY_OPTIONS = [
  { value: 'segunda-feira', label: 'Segunda-feira', slug: 'segunda' },
  { value: 'terça-feira', label: 'Terça-feira', slug: 'terca' },
  { value: 'quarta-feira', label: 'Quarta-feira', slug: 'quarta' },
  { value: 'quinta-feira', label: 'Quinta-feira', slug: 'quinta' },
  { value: 'sexta-feira', label: 'Sexta-feira', slug: 'sexta' },
  { value: 'sábado', label: 'Sábado', slug: 'sabado' },
  { value: 'domingo', label: 'Domingo', slug: 'domingo' }
] as const;

const CANONICAL_WEEKDAYS: readonly string[] = WEEKDAY_OPTIONS.map((option) => option.value);
const TIME_HHMM_PATTERN = /^([01]\d|2[0-3]):[0-5]\d$/;

export interface CreateSchedulePayload {
  scheduleSlots: ScheduleSlot[];
  weekdays: string[];
  weekday: string;
  startTime: string;
}

export function scheduleSlotsError(slots: readonly ScheduleSlot[]): string | null {
  if (slots.length === 0) return 'Escolha pelo menos 1 dia da semana.';
  if (slots.length > 7) return 'Escolha no máximo 7 dias da semana.';
  if (slots.some((slot) => !CANONICAL_WEEKDAYS.includes(slot.weekday.trim()))) {
    return 'Escolha um dia da semana válido para cada horário.';
  }
  const weekdays = slots.map((slot) => slot.weekday.trim());
  if (new Set(weekdays).size !== weekdays.length) {
    return 'Escolha dias da semana diferentes para cada horário.';
  }
  if (slots.some((slot) => !TIME_HHMM_PATTERN.test(slot.startTime.trim()))) {
    return 'Informe um horário válido (HH:MM) para cada dia.';
  }
  return null;
}

export function isValidScheduleSlots(slots: readonly ScheduleSlot[]): boolean {
  return scheduleSlotsError(slots) === null;
}

export function buildCreateSchedulePayload(slots: readonly ScheduleSlot[]): CreateSchedulePayload {
  const scheduleSlots = slots.map((slot) => ({
    weekday: slot.weekday.trim(),
    startTime: slot.startTime.trim()
  }));
  return {
    scheduleSlots,
    weekdays: scheduleSlots.map((slot) => slot.weekday),
    weekday: scheduleSlots[0]?.weekday ?? '',
    startTime: scheduleSlots[0]?.startTime ?? ''
  };
}

function slotTargetValue(event: Event): string {
  const target = event.target;
  return target instanceof HTMLInputElement || target instanceof HTMLSelectElement ? target.value : '';
}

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
  imports: [FormField, LucidePlus, LucideX],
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

  protected readonly slotsTouchedState = signal(false);
  protected readonly slotsTouched = this.slotsTouchedState.asReadonly();
  protected readonly submitAttempted = signal(false);

  protected readonly createModel = signal<CreateRachaFormModel>(freshInitialModel());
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
  protected readonly scheduleSlotsList = computed(() => this.createModel().scheduleSlots);
  protected readonly currentScheduleSlotsError = computed(() => scheduleSlotsError(this.scheduleSlotsList()));

  protected readonly firstDuePreview = computed(() => {
    const raw = this.createForm.paymentDueDay().value().trim();
    const parsed = Number(raw);
    const day = /^\d{1,2}$/.test(raw) && parsed >= 1 && parsed <= 31 ? parsed : 10;
    return formatIsoDateBr(firstDueDateIso(day, new Date()));
  });

  protected markSlotsTouched(): void {
    this.slotsTouchedState.set(true);
  }

  protected addScheduleSlot(): void {
    this.createModel.update((current) => {
      if (current.scheduleSlots.length >= 7) return current;
      const used = new Set(current.scheduleSlots.map((slot) => slot.weekday));
      const nextWeekday = CANONICAL_WEEKDAYS.find((day) => !used.has(day)) ?? '';
      return {
        ...current,
        scheduleSlots: [...current.scheduleSlots, { weekday: nextWeekday, startTime: '20:00' }]
      };
    });
  }

  protected removeScheduleSlot(index: number): void {
    this.createModel.update((current) => {
      if (current.scheduleSlots.length <= 1) return current;
      return {
        ...current,
        scheduleSlots: current.scheduleSlots.filter((_, i) => i !== index)
      };
    });
  }

  protected setScheduleSlotWeekday(index: number, weekday: string): void {
    this.createModel.update((current) => ({
      ...current,
      scheduleSlots: current.scheduleSlots.map((slot, i) => (i === index ? { ...slot, weekday } : slot))
    }));
    this.slotsTouchedState.set(true);
  }

  protected setScheduleSlotTime(index: number, startTime: string): void {
    this.createModel.update((current) => ({
      ...current,
      scheduleSlots: current.scheduleSlots.map((slot, i) => (i === index ? { ...slot, startTime } : slot))
    }));
    this.slotsTouchedState.set(true);
  }

  protected onSlotWeekdayChange(index: number, event: Event): void {
    this.setScheduleSlotWeekday(index, slotTargetValue(event));
  }

  protected onSlotTimeChange(index: number, event: Event): void {
    this.setScheduleSlotTime(index, slotTargetValue(event));
  }

  protected onCreateSubmit(event: Event): void {
    event.preventDefault();
    this.submitAttempted.set(true);
    this.createError.set('');
    void submit(this.createForm, {
      action: async (field) => {
        const value = field().value();
        const isMensal = value.paymentFrequency === 'mensal';
        if (isMensal && !isValidScheduleSlots(value.scheduleSlots)) return undefined;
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
            const schedule = buildCreateSchedulePayload(value.scheduleSlots);
            body.scheduleSlots = schedule.scheduleSlots;
            body.weekdays = schedule.weekdays;
            body.weekday = schedule.weekday;
            body.startTime = schedule.startTime;
            body.memberMonthlyFeeCents = parseRentAmountToCents(value.memberMonthlyFee) ?? 0;
            body.expectedMembers = Number(value.expectedMembers.trim());
          }
          const team = await firstValueFrom(this.api.createTeam(body));
          this.teamContext.addTeam(team);
          this.createModel.set(freshInitialModel());
          this.slotsTouchedState.set(false);
          this.submitAttempted.set(false);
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
