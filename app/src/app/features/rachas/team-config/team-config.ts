import { HttpErrorResponse } from '@angular/common/http';
import { computed, inject, output, signal, Component } from '@angular/core';
import { FormField, form, submit, validate } from '@angular/forms/signals';
import { LucidePlus, LucideX } from '@lucide/angular';
import { firstValueFrom } from 'rxjs';
import { TeamApiService } from '../../../core/team/team-api.service';
import { TeamContext } from '../../../core/team/team-context';
import {
  Modality,
  PaymentFrequency,
  SwitchFrequencyRequest,
  UpdateTeamConfigRequest
} from '../../../core/team/team.model';
import type { ScheduleSlot, Team } from '../../../core/team/team.model';
import { parseRentAmountToCents } from '../create-racha-form/create-racha-form';

interface EditConfigModel {
  memberMonthlyFee: string;
  rentAmount: string;
  valorAvulso: string;
  expectedMembers: string;
  paymentDueDay: string;
  weekdays: string[];
  scheduleSlots: ScheduleSlot[];
  modality: Modality;
  applyToCurrentMonth: boolean;
}

interface SwitchConfigModel {
  targetFrequency: PaymentFrequency;
  rentAmount: string;
  memberMonthlyFee: string;
  expectedMembers: string;
  paymentDueDay: string;
  weekdays: string[];
  modality: Modality;
}

const WEEKDAY_OPTIONS = [
  { value: 'segunda-feira', label: 'Segunda-feira' },
  { value: 'terça-feira', label: 'Terça-feira' },
  { value: 'quarta-feira', label: 'Quarta-feira' },
  { value: 'quinta-feira', label: 'Quinta-feira' },
  { value: 'sexta-feira', label: 'Sexta-feira' },
  { value: 'sábado', label: 'Sábado' },
  { value: 'domingo', label: 'Domingo' }
];

const MODALITY_OPTIONS: { value: Modality; label: string }[] = [
  { value: 'society', label: 'Society' },
  { value: 'futsal', label: 'Futsal' },
  { value: 'varzea', label: 'Várzea' },
  { value: 'outros', label: 'Outros' }
];

function formatBrlInput(cents: number | null | undefined): string {
  if (cents === null || cents === undefined) return '';
  return (cents / 100).toFixed(2).replace('.', ',');
}

function isPositiveMoney(value: string): boolean {
  const cents = parseRentAmountToCents(value);
  return cents !== null && cents > 0;
}

function isNonNegativeMoney(value: string): boolean {
  return parseRentAmountToCents(value) !== null;
}

function isIntInRange(value: string, min: number, max: number): boolean {
  const raw = value.trim();
  return /^\d+$/.test(raw) && Number(raw) >= min && Number(raw) <= max;
}

function teamFrequency(paymentFrequency: PaymentFrequency | undefined): PaymentFrequency {
  return paymentFrequency === 'diaria' ? 'diaria' : 'mensal';
}

const CANONICAL_WEEKDAYS = new Set(WEEKDAY_OPTIONS.map((d) => d.value));
const TIME_HHMM = /^([01]\d|2[0-3]):[0-5]\d$/;

export function initialScheduleSlots(team: Team): ScheduleSlot[] {
  const startTime = team.startTime || '20:00';
  if (Array.isArray(team.scheduleSlots) && team.scheduleSlots.length > 0) {
    return team.scheduleSlots.map((s) => ({ weekday: s.weekday, startTime: s.startTime }));
  }
  const days = team.weekdays?.length
    ? team.weekdays
    : team.weekday
      ? [team.weekday]
      : [];
  if (days.length === 0) return [{ weekday: '', startTime }];
  return days.map((weekday) => ({ weekday, startTime }));
}

export function validateScheduleSlots(slots: ScheduleSlot[]): string | null {
  if (slots.length < 1 || slots.length > 7) {
    return 'Informe de 1 a 7 dias da semana.';
  }
  const seen = new Set<string>();
  for (const slot of slots) {
    if (!slot.weekday || !CANONICAL_WEEKDAYS.has(slot.weekday)) {
      return 'Selecione um dia da semana válido em todas as linhas.';
    }
    if (seen.has(slot.weekday)) {
      return 'Não repita o mesmo dia da semana.';
    }
    seen.add(slot.weekday);
  }
  for (const slot of slots) {
    if (!TIME_HHMM.test(slot.startTime)) {
      return 'Informe um horário válido (HH:MM).';
    }
  }
  return null;
}

@Component({
  selector: 'app-team-config-panel',
  imports: [FormField, LucidePlus, LucideX],
  templateUrl: './team-config.html',
  styleUrl: './team-config.css'
})
export class TeamConfigPanel {
  private readonly api = inject(TeamApiService);
  protected readonly teamContext = inject(TeamContext);

  readonly changed = output<void>();

  protected readonly activeTeam = this.teamContext.activeTeam;
  protected readonly activeRole = this.teamContext.activeRole;
  protected readonly isOpen = signal(false);
  protected readonly saving = signal(false);
  protected readonly saveError = signal('');

  protected readonly weekdayOptions = WEEKDAY_OPTIONS;
  protected readonly modalityOptions = MODALITY_OPTIONS;

  protected readonly isMensal = computed(
    () => teamFrequency(this.activeTeam()?.paymentFrequency) === 'mensal'
  );

  readonly canOpenEdit = computed(() => {
    const team = this.activeTeam();
    if (!team || team.lockedAt) return false;
    const role = this.activeRole();
    if (role === 'presidente') return true;
    if (role === 'tesoureira') return teamFrequency(team.paymentFrequency) === 'mensal';
    return false;
  });

  protected readonly showSwitchSection = computed(
    () => this.activeRole() === 'presidente' && !this.activeTeam()?.lockedAt
  );

  protected readonly editModel = signal<EditConfigModel>({
    memberMonthlyFee: '',
    rentAmount: '',
    valorAvulso: '',
    expectedMembers: '',
    paymentDueDay: '',
    weekdays: [],
    scheduleSlots: [],
    modality: 'society',
    applyToCurrentMonth: false
  });

  private readonly slotsAttempted = signal(false);
  protected readonly scheduleSlotsError = computed(() => {
    if (!this.slotsAttempted() || this.activeRole() !== 'presidente' || !this.isMensal()) return '';
    return validateScheduleSlots(this.editModel().scheduleSlots) ?? '';
  });

  protected readonly editForm = form(this.editModel, (path) => {
    validate(path.memberMonthlyFee, ({ value }) => {
      const role = this.activeRole();
      const needsFee = role === 'tesoureira' || (role === 'presidente' && this.isMensal());
      if (!needsFee) return null;
      return isPositiveMoney(value())
        ? null
        : { kind: 'memberMonthlyFee', message: 'Informe uma mensalidade maior que zero.' };
    });
    validate(path.rentAmount, ({ value }) => {
      if (this.activeRole() !== 'presidente') return null;
      return isPositiveMoney(value())
        ? null
        : { kind: 'rentAmount', message: 'Informe um valor de quadra/diária maior que zero.' };
    });
    validate(path.valorAvulso, ({ value }) => {
      if (this.activeRole() !== 'presidente') return null;
      return isNonNegativeMoney(value())
        ? null
        : { kind: 'valorAvulso', message: 'Informe um valor de avulso válido.' };
    });
    validate(path.expectedMembers, ({ value }) => {
      if (this.activeRole() !== 'presidente' || !this.isMensal()) return null;
      return isIntInRange(value(), 1, 100000)
        ? null
        : { kind: 'expectedMembers', message: 'Informe uma expectativa inteira de pelo menos 1.' };
    });
    validate(path.paymentDueDay, ({ value }) => {
      if (this.activeRole() !== 'presidente' || !this.isMensal()) return null;
      return isIntInRange(value(), 1, 31)
        ? null
        : { kind: 'paymentDueDay', message: 'Informe um dia de vencimento entre 1 e 31.' };
    });
    validate(path.scheduleSlots, ({ value }) => {
      if (this.activeRole() !== 'presidente' || !this.isMensal()) return null;
      const message = validateScheduleSlots(value());
      return message ? { kind: 'scheduleSlots', message } : null;
    });
  });

  protected readonly switchModel = signal<SwitchConfigModel>({
    targetFrequency: 'mensal',
    rentAmount: '',
    memberMonthlyFee: '',
    expectedMembers: '',
    paymentDueDay: '',
    weekdays: [],
    modality: 'society'
  });

  protected readonly switchForm = form(this.switchModel, (path) => {
    validate(path.targetFrequency, ({ value }) => {
      const team = this.activeTeam();
      if (!team) return null;
      return value() === teamFrequency(team.paymentFrequency)
        ? { kind: 'sameFrequency', message: 'Escolha um tipo diferente do atual' }
        : null;
    });
    validate(path.rentAmount, ({ value, valueOf }) => {
      if (valueOf(path.targetFrequency) !== 'mensal') return null;
      return isPositiveMoney(value())
        ? null
        : { kind: 'rentAmount', message: 'Informe o valor da quadra mensal maior que zero.' };
    });
    validate(path.memberMonthlyFee, ({ value, valueOf }) => {
      if (valueOf(path.targetFrequency) !== 'mensal') return null;
      return isPositiveMoney(value())
        ? null
        : { kind: 'memberMonthlyFee', message: 'Informe uma mensalidade maior que zero.' };
    });
    validate(path.expectedMembers, ({ value, valueOf }) => {
      if (valueOf(path.targetFrequency) !== 'mensal') return null;
      return isIntInRange(value(), 1, 100000)
        ? null
        : { kind: 'expectedMembers', message: 'Informe uma expectativa de pelo menos 1.' };
    });
    validate(path.paymentDueDay, ({ value, valueOf }) => {
      if (valueOf(path.targetFrequency) !== 'mensal') return null;
      return isIntInRange(value(), 1, 31)
        ? null
        : { kind: 'paymentDueDay', message: 'Informe um vencimento entre 1 e 31.' };
    });
    validate(path.weekdays, ({ value, valueOf }) => {
      if (valueOf(path.targetFrequency) !== 'mensal') return null;
      return value().length >= 1
        ? null
        : { kind: 'weekdays', message: 'Selecione pelo menos um dia da semana.' };
    });
  });

  openModal(): void {
    const team = this.activeTeam();
    if (!this.canOpenEdit() || !team) return;
    const currentFreq = teamFrequency(team.paymentFrequency);
    const weekdays = team.weekdays?.length
      ? [...team.weekdays]
      : team.weekday
        ? [team.weekday]
        : [];

    this.editModel.set({
      memberMonthlyFee: formatBrlInput(team.memberMonthlyFeeCents),
      rentAmount: formatBrlInput(team.rentAmountCents),
      valorAvulso: formatBrlInput(team.valorAvulsoCents ?? 0),
      expectedMembers: team.expectedMembers != null ? String(team.expectedMembers) : '',
      paymentDueDay: team.paymentDueDay != null ? String(team.paymentDueDay) : '',
      weekdays,
      scheduleSlots: initialScheduleSlots(team),
      modality: team.modality ?? 'society',
      applyToCurrentMonth: false
    });

    this.switchModel.set({
      targetFrequency: currentFreq === 'mensal' ? 'diaria' : 'mensal',
      rentAmount: formatBrlInput(team.rentAmountCents),
      memberMonthlyFee: formatBrlInput(team.memberMonthlyFeeCents),
      expectedMembers: team.expectedMembers != null ? String(team.expectedMembers) : '',
      paymentDueDay: team.paymentDueDay != null ? String(team.paymentDueDay) : '',
      weekdays: [...weekdays],
      modality: team.modality ?? 'society'
    });

    this.slotsAttempted.set(false);
    this.saveError.set('');
    this.isOpen.set(true);
  }

  closeModal(): void {
    if (this.saving()) return;
    this.isOpen.set(false);
    this.saveError.set('');
  }

  protected onSlotWeekdayChange(index: number, event: Event): void {
    const weekday = (event.target as HTMLSelectElement).value;
    this.updateSlot(index, { weekday });
  }

  protected onSlotStartTimeChange(index: number, event: Event): void {
    const startTime = (event.target as HTMLInputElement).value;
    this.updateSlot(index, { startTime });
  }

  protected addScheduleSlot(): void {
    this.editModel.update((m) => {
      if (m.scheduleSlots.length >= 7) return m;
      const last = m.scheduleSlots[m.scheduleSlots.length - 1];
      const startTime = last?.startTime || this.activeTeam()?.startTime || '20:00';
      return { ...m, scheduleSlots: [...m.scheduleSlots, { weekday: '', startTime }] };
    });
  }

  protected removeScheduleSlot(index: number): void {
    this.editModel.update((m) => {
      if (m.scheduleSlots.length <= 1) return m;
      const scheduleSlots = m.scheduleSlots.filter((_, i) => i !== index);
      return { ...m, scheduleSlots, weekdays: scheduleSlots.map((s) => s.weekday) };
    });
  }

  private updateSlot(index: number, patch: Partial<ScheduleSlot>): void {
    this.editModel.update((m) => {
      const scheduleSlots = m.scheduleSlots.map((s, i) =>
        i === index ? { ...s, ...patch } : s
      );
      return { ...m, scheduleSlots, weekdays: scheduleSlots.map((s) => s.weekday) };
    });
  }

  protected toggleSwitchWeekday(day: string, event: Event): void {
    const checked = (event.target as HTMLInputElement).checked;
    this.switchModel.update((m) => ({
      ...m,
      weekdays: checked
        ? Array.from(new Set([...m.weekdays, day]))
        : m.weekdays.filter((d) => d !== day)
    }));
  }

  protected onEditSubmit(event: Event): void {
    event.preventDefault();
    if (this.saving()) return;
    this.saveError.set('');
    this.slotsAttempted.set(true);
    void submit(this.editForm, {
      action: async (field) => {
        const team = this.activeTeam();
        const role = this.activeRole();
        if (!team || !role) return undefined;
        const frequency = teamFrequency(team.paymentFrequency);
        if (
          role === 'presidente' &&
          frequency === 'mensal' &&
          validateScheduleSlots(field().value().scheduleSlots)
        ) {
          return undefined;
        }
        this.saving.set(true);
        try {
          const v = field().value();
          const body = this.buildUpdateBody(v, role, teamFrequency(team.paymentFrequency));
          await firstValueFrom(this.api.updateTeamConfig(team.id, body));
          await this.teamContext.loadTeams();
          this.isOpen.set(false);
          this.changed.emit();
        } catch (err) {
          this.saveError.set(this.errorMessage(err));
        } finally {
          this.saving.set(false);
        }
        return undefined;
      }
    });
  }

  protected onSwitchSubmit(event: Event): void {
    event.preventDefault();
    if (this.saving()) return;
    this.saveError.set('');
    void submit(this.switchForm, {
      action: async (field) => {
        const team = this.activeTeam();
        if (!team) return undefined;
        this.saving.set(true);
        try {
          const v = field().value();
          const body: SwitchFrequencyRequest =
            v.targetFrequency === 'mensal'
              ? {
                  paymentFrequency: 'mensal',
                  rentAmountCents: parseRentAmountToCents(v.rentAmount) ?? 0,
                  memberMonthlyFeeCents: parseRentAmountToCents(v.memberMonthlyFee) ?? 0,
                  expectedMembers: Number(v.expectedMembers.trim()),
                  paymentDueDay: Number(v.paymentDueDay.trim()),
                  weekdays: [...v.weekdays],
                  modality: v.modality
                }
              : {
                  paymentFrequency: 'diaria',
                  modality: v.modality
                };
          const newTeam = await firstValueFrom(this.api.switchTeamFrequency(team.id, body));
          this.teamContext.addTeam(newTeam);
          await this.teamContext.loadTeams();
          this.isOpen.set(false);
          this.changed.emit();
        } catch (err) {
          this.saveError.set(this.errorMessage(err));
        } finally {
          this.saving.set(false);
        }
        return undefined;
      }
    });
  }

  private buildUpdateBody(
    v: EditConfigModel,
    role: 'presidente' | 'tesoureira' | 'membro',
    frequency: PaymentFrequency
  ): UpdateTeamConfigRequest {
    if (role === 'tesoureira') {
      return {
        memberMonthlyFeeCents: parseRentAmountToCents(v.memberMonthlyFee) ?? 0,
        applyToCurrentMonth: v.applyToCurrentMonth
      };
    }
    const rentAmountCents = parseRentAmountToCents(v.rentAmount) ?? 0;
    const valorAvulsoCents = parseRentAmountToCents(v.valorAvulso) ?? 0;
    if (frequency === 'diaria') {
      return { rentAmountCents, valorAvulsoCents, modality: v.modality };
    }
    const slots = v.scheduleSlots.map((s) => ({ weekday: s.weekday, startTime: s.startTime }));
    const wdays = slots.map((s) => s.weekday);
    const body: UpdateTeamConfigRequest = {
      memberMonthlyFeeCents: parseRentAmountToCents(v.memberMonthlyFee) ?? 0,
      rentAmountCents,
      valorAvulsoCents,
      expectedMembers: Number(v.expectedMembers.trim()),
      paymentDueDay: Number(v.paymentDueDay.trim()),
      weekdays: wdays,
      modality: v.modality,
      applyToCurrentMonth: v.applyToCurrentMonth,
      scheduleSlots: slots
    };
    return body;
  }

  private errorMessage(err: unknown): string {
    if (err instanceof HttpErrorResponse) {
      if (err.status === 403) return 'Sem permissão para alterar este campo.';
      const code =
        typeof err.error === 'object' && err.error !== null
          ? ((err.error as { code?: unknown; error?: { code?: unknown } }).code ??
            (err.error as { error?: { code?: unknown } }).error?.code)
          : undefined;
      if (err.status === 409 || code === 'TEAM_LOCKED') {
        return 'Este racha está encerrado e é somente leitura.';
      }
    }
    return 'Não foi possível salvar as alterações. Tente novamente.';
  }
}
