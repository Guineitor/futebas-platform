import {
  afterNextRender,
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  inject,
  Injector,
  input,
  linkedSignal,
  output,
  signal,
  viewChild,
} from '@angular/core';
import {
  LucideCircleCheck,
  LucideEllipsisVertical,
  LucideRotateCcw,
  LucideUserPlus,
  LucideVolleyball,
  LucideX,
} from '@lucide/angular';
import { ChargeButton } from '../charge-button/charge-button';
import {
  MemberTableAction,
  MemberTableRow,
  memberTableActionsFor,
} from './members-table.model';

type MemberRole = 'presidente' | 'tesoureira' | 'membro';
type MemberTableActionId = MemberTableAction['id'];

@Component({
  selector: 'app-members-table',
  imports: [
    ChargeButton,
    LucideCircleCheck,
    LucideRotateCcw,
    LucideUserPlus,
    LucideVolleyball,
    LucideX,
    LucideEllipsisVertical,
  ],
  host: {
    '(document:keydown.escape)': 'onDocumentEscape()',
  },
  templateUrl: './members-table.html',
  styleUrl: './members-table.css',
})
export class MembersTable {
  readonly rows = input.required<readonly MemberTableRow[]>();
  readonly canManage = input<boolean>(false);
  readonly canEditBall = input<boolean>(false);
  readonly canManageExternals = input<boolean>(false);
  readonly canManageRoles = input<boolean>(false);
  readonly locked = input<boolean>(false);
  readonly busyRowKey = input<string | null>(null);
  readonly referenceDate = input<string>('');
  readonly batchSize = input<number>(10);

  readonly settleRequested = output<MemberTableRow>();
  readonly reverseRequested = output<MemberTableRow>();
  readonly toggleBallRequested = output<MemberTableRow>();
  readonly inviteExternalRequested = output<MemberTableRow>();
  readonly removeExternalRequested = output<MemberTableRow>();
  readonly roleChangeRequested = output<{ row: MemberTableRow; role: MemberRole }>();

  private readonly destroyRef = inject(DestroyRef);
  private readonly injector = inject(Injector);
  private readonly sentinel = viewChild<ElementRef<HTMLElement>>('sentinel');
  private readonly sheetPanel = viewChild<ElementRef<HTMLElement>>('sheetPanel');
  private observer: IntersectionObserver | null = null;
  private triggerElement: HTMLElement | null = null;

  private readonly visibleCountState = linkedSignal({
    source: () => [this.rows(), this.batchSize()] as const,
    computation: () => this.batchSize(),
  });

  readonly visibleRows = computed(() =>
    this.rows().slice(0, this.visibleCountState()),
  );
  readonly hasMore = computed(
    () => this.visibleRows().length < this.rows().length,
  );
  readonly openMenuRowKey = signal<string | null>(null);
  readonly openMenuRow = computed(() => {
    const key = this.openMenuRowKey();
    return key === null
      ? null
      : (this.rows().find((row) => row.rowKey === key) ?? null);
  });

  private readonly currencyFormatter = new Intl.NumberFormat('pt-BR', {
    style: 'currency',
    currency: 'BRL',
  });

  constructor() {
    effect(() => {
      const target = this.sentinel()?.nativeElement;
      const more = this.hasMore();
      this.observer?.disconnect();
      this.observer = null;
      if (target && more && typeof IntersectionObserver !== 'undefined') {
        this.observer = new IntersectionObserver((entries) => {
          if (entries.some((entry) => entry.isIntersecting)) {
            this.loadMore();
          }
        });
        this.observer.observe(target);
      }
    });
    this.destroyRef.onDestroy(() => this.observer?.disconnect());
  }

  loadMore(): void {
    if (!this.hasMore()) return;
    this.visibleCountState.update((count) =>
      Math.min(this.rows().length, count + this.batchSize()),
    );
  }

  formatAmount(amountCents: number | null | undefined): string {
    return amountCents === null || amountCents === undefined
      ? '—'
      : this.currencyFormatter.format(amountCents / 100);
  }

  statusLabel(status: string | null | undefined): string {
    switch (status) {
      case 'PAID':
        return 'Pago';
      case 'PENDING':
        return 'Pendente';
      case 'VOID':
        return 'Cancelado';
      default:
        return status ?? '—';
    }
  }

  actionsFor(row: MemberTableRow): MemberTableAction[] {
    return memberTableActionsFor(row, {
      canManage: this.canManage(),
      canEditBall: this.canEditBall(),
      canManageExternals: this.canManageExternals(),
      locked: this.locked(),
    });
  }

  desktopActionsFor(row: MemberTableRow): MemberTableAction[] {
    return this.actionsFor(row).filter((action) => action.id !== 'toggle-ball');
  }

  runAction(actionId: MemberTableActionId, row: MemberTableRow): void {
    switch (actionId) {
      case 'settle':
        this.settleRequested.emit(row);
        break;
      case 'reverse':
        this.reverseRequested.emit(row);
        break;
      case 'toggle-ball':
        this.toggleBallRequested.emit(row);
        break;
      case 'invite-external':
        this.inviteExternalRequested.emit(row);
        break;
      case 'remove-external':
        this.removeExternalRequested.emit(row);
        break;
    }
  }

  runMenuAction(actionId: MemberTableActionId, row: MemberTableRow): void {
    this.runAction(actionId, row);
    this.closeRowMenu();
  }

  onRoleSelect(row: MemberTableRow, event: Event): void {
    if (!(event.target instanceof HTMLSelectElement)) return;
    const select = event.target;
    const value = select.value;
    const valid =
      value === 'presidente' || value === 'tesoureira' || value === 'membro';
    if (valid && value !== row.roleValue) {
      this.roleChangeRequested.emit({ row, role: value });
    }
    select.value = row.roleValue ?? 'membro';
  }

  openRowMenu(row: MemberTableRow, event: Event): void {
    const currentTarget =
      event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    this.triggerElement =
      currentTarget ??
      (document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null);
    this.openMenuRowKey.set(row.rowKey);
    afterNextRender(
      () => {
        this.sheetPanel()?.nativeElement.querySelector<HTMLElement>('button')?.focus();
      },
      { injector: this.injector },
    );
  }

  closeRowMenu(): void {
    if (this.openMenuRowKey() === null) return;
    this.openMenuRowKey.set(null);
    this.triggerElement?.focus();
    this.triggerElement = null;
  }

  onDocumentEscape(): void {
    this.closeRowMenu();
  }
}
