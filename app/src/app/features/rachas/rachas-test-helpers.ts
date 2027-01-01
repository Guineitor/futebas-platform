import { HttpTestingController } from '@angular/common/http/testing';
import { MonthlyFeesSummaryResponse } from './summary/summary.model';

export interface MonthlyHttpMockOptions {
  monthly: MonthlyFeesSummaryResponse;
  members?: unknown[];
  externals?: unknown[];
}

/** Responde os GETs auxiliares do resumo mensal (monthly-fees, members, externals e venue-accounts). */
export function flushMonthlyAuxGets(
  httpMock: HttpTestingController,
  options: MonthlyHttpMockOptions
): void {
  for (const req of httpMock.match((r) => r.method === 'GET')) {
    const url = req.request.url;
    if (url.endsWith('/monthly-fees')) req.flush(options.monthly);
    else if (url.endsWith('/members')) req.flush({ members: options.members ?? [] });
    else if (url.endsWith('/externals')) req.flush({ externals: options.externals ?? [] });
    else if (url.endsWith('/venue-accounts')) req.flush({ accounts: [], highlight: null, overdueCount: 0 });
  }
}

export function tableRows(host: HTMLElement): HTMLElement[] {
  return Array.from(host.querySelectorAll<HTMLElement>('app-members-table tr.member-row'));
}

export function tableRowByName(host: HTMLElement, name: string): HTMLElement {
  const found = tableRows(host).find(
    (tr) => tr.querySelector('.member-name')?.textContent?.trim() === name
  );
  if (!found) throw new Error(`Linha da tabela não encontrada: ${name}`);
  return found;
}

export function buttonByAriaLabel(host: ParentNode, label: string): HTMLButtonElement {
  const found = host.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`);
  if (!found) throw new Error(`Botão por aria-label não encontrado: ${label}`);
  return found;
}
