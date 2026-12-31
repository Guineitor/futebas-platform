import { Component, computed, inject, resource } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { TeamContext } from '../../../core/team/team-context';
import { FinanceLogsApiService } from './finance-logs-api.service';
import { FinanceLogEntry, FinanceLogsResponse } from './finance-logs.model';

const brlFormatter = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' });
const dateTimeFormatter = new Intl.DateTimeFormat('pt-BR', {
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  timeZone: 'America/Bahia'
});

const FIELD_LABELS: Record<string, string> = {
  memberMonthlyFeeCents: 'Mensalidade por mensalista',
  rentAmountCents: 'Valor da quadra',
  valorAvulsoCents: 'Valor de avulso',
  expectedMembers: 'Expectativa de mensalistas',
  paymentDueDay: 'Dia de vencimento',
  weekdays: 'Dias da semana',
  modality: 'Modalidade',
  paymentFrequency: 'Tipo de racha'
};

const ACTION_LABELS: Record<string, string> = {
  'fee.settle': 'Baixa de mensalidade',
  'fee.settle_external': 'Baixa de mensalidade (externo)',
  'fee.reverse': 'Estorno de mensalidade',
  'fee.reverse_external': 'Estorno de mensalidade (externo)',
  'venue.settle': 'Baixa da mensalidade da quadra',
  'venue.reverse': 'Estorno da mensalidade da quadra',
  'team.switch_created': 'Criação de racha derivado por mudança de tipo',
  'team.locked_by_switch': 'Racha antigo encerrado (somente leitura) por mudança de tipo'
};

const MODALITY_LABELS: Record<string, string> = {
  society: 'Society',
  futsal: 'Futsal',
  varzea: 'Várzea',
  outros: 'Outros'
};

export function fieldLabel(field: string): string {
  return FIELD_LABELS[field] ?? field;
}

export function formatValue(field: string, value: string | null): string {
  if (value === null || value === undefined || value === '') {
    return '—';
  }
  if (field.endsWith('Cents')) {
    const cents = Number(value);
    return Number.isFinite(cents) ? brlFormatter.format(cents / 100).replace(/\u00A0/g, ' ') : value;

  }
  if (field === 'modality') {
    return MODALITY_LABELS[value] ?? value;
  }
  if (field === 'paymentFrequency') {
    return value === 'mensal' ? 'Mensal' : value === 'diaria' ? 'Diária' : value;
  }
  return value;
}

export function describeAction(log: FinanceLogEntry): string {
  if (log.action === 'team.update_config') {
    return `Alterou ${fieldLabel(log.field)} de ${formatValue(log.field, log.oldValue)} para ${formatValue(log.field, log.newValue)}`;
  }
  return ACTION_LABELS[log.action] ?? `Registro: ${log.action} (${log.field})`;
}

export function formatLogDate(createdAt: string): string {
  const date = new Date(createdAt);
  if (Number.isNaN(date.getTime())) {
    return createdAt;
  }
  return dateTimeFormatter.format(date).replace(', ', ' ');
}

@Component({
  selector: 'app-finance-logs',
  templateUrl: './finance-logs.html',
  styleUrl: './finance-logs.css'
})
export class FinanceLogsSection {
  private readonly teamContext = inject(TeamContext);
  private readonly api = inject(FinanceLogsApiService);

  readonly fieldLabel = fieldLabel;
  readonly formatValue = formatValue;
  readonly describeAction = describeAction;
  readonly formatLogDate = formatLogDate;

  readonly resource = resource<FinanceLogsResponse, string | null>({
    params: () => this.teamContext.activeTeamId(),
    loader: ({ params }) =>
      params ? firstValueFrom(this.api.listFinanceLogs(params)) : Promise.resolve({ logs: [] })
  });

  readonly logs = computed(() => this.resource.value()?.logs ?? []);
}
