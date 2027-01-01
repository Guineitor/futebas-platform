import {
  AfterViewChecked,
  Component,
  DestroyRef,
  ElementRef,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
  viewChild
} from '@angular/core';
import { FormField, form, validate } from '@angular/forms/signals';
import { LucideShuffle } from '@lucide/angular';
import { Subscription, forkJoin } from 'rxjs';
import { TeamContext } from '../../../core/team/team-context';
import {
  DrawResult,
  NEXT_GROUP_LABEL,
  NEXT_GROUP_REMINDER,
  TeamSize,
  buildTeamsWhatsappMessage,
  buildTeamsWhatsappUrl,
  drawTeams,
  isTeamSize
} from './draw-teams';
import { SortearTimesApiService } from './sortear-times-api.service';

@Component({
  selector: 'app-sortear-times',
  imports: [FormField, LucideShuffle],
  templateUrl: './sortear-times.html',
  styleUrl: './sortear-times.css',
  host: {
    '(document:keydown.escape)': 'onEscape()',
    '(document:keydown)': 'onTabKeydown($event)'
  }
})
export class SortearTimes implements AfterViewChecked {
  readonly gameId = input.required<string>();
  readonly triggerLabel = input<string>('Sortear times');

  private readonly api = inject(SortearTimesApiService);
  private readonly teamContext = inject(TeamContext);
  private readonly destroyRef = inject(DestroyRef);
  private requestSub: Subscription | null = null;
  private readonly panel = viewChild<ElementRef<HTMLElement>>('panel');
  private triggerElement: HTMLElement | null = null;
  private dialogActive = false;

  readonly modalOpen = signal(false);
  readonly loading = signal(false);
  readonly loaded = signal(false);
  readonly loadError = signal('');
  readonly participants = signal<string[]>([]);
  readonly startsAt = signal('');
  readonly result = signal<DrawResult | null>(null);

  private readonly copyFeedbackState = signal('');
  private readonly copyFallbackState = signal(false);
  readonly copyFeedback = this.copyFeedbackState.asReadonly();
  readonly copyFallback = this.copyFallbackState.asReadonly();
  readonly whatsappText = computed(() => {
    const current = this.result();
    return current ? buildTeamsWhatsappMessage(current, this.startsAt()) : '';
  });

  readonly nextGroupReminder = NEXT_GROUP_REMINDER;
  readonly nextGroupLabel = NEXT_GROUP_LABEL;

  readonly sizeModel = signal<{ size: string }>({ size: '5' });
  readonly form = form(this.sizeModel, (path) => {
    validate(path.size, ({ value }) =>
      isTeamSize(Number(value()))
        ? null
        : { kind: 'teamSize', message: 'Escolha um tamanho entre 4 e 7.' }
    );
  });

  constructor() {
    effect(() => {
      this.gameId();
      if (this.modalOpen()) {
        untracked(() => this.loadParticipants());
      }
    });
    this.destroyRef.onDestroy(() => {
      this.requestSub?.unsubscribe();
      if (this.dialogActive) {
        this.dialogActive = false;
        this.restoreFocus();
      }
    });
  }

  ngAfterViewChecked(): void {
    if (this.modalOpen() && !this.dialogActive) {
      if (!this.triggerElement) {
        this.triggerElement =
          document.activeElement instanceof HTMLElement ? document.activeElement : null;
      }
      this.dialogActive = true;
      const panelEl = this.panel()?.nativeElement;
      const target = panelEl?.querySelector<HTMLElement>('button') ?? this.focusables()[0] ?? panelEl;
      target?.focus();
    } else if (!this.modalOpen() && this.dialogActive) {
      this.dialogActive = false;
      this.restoreFocus();
    }
  }

  openModal(): void {
    if (!this.modalOpen()) {
      this.triggerElement =
        document.activeElement instanceof HTMLElement ? document.activeElement : null;
      this.modalOpen.set(true);
    }
  }

  closeModal(): void {
    this.modalOpen.set(false);
    this.requestSub?.unsubscribe();
    this.requestSub = null;
    this.loading.set(false);
    if (this.dialogActive) {
      this.dialogActive = false;
      this.restoreFocus();
    }
  }

  onEscape(): void {
    if (this.modalOpen()) {
      this.closeModal();
    }
  }

  onTabKeydown(event: Event): void {
    const keyEvent = event as KeyboardEvent;
    if (keyEvent.key !== 'Tab' || !this.modalOpen() || !this.dialogActive) return;
    const panelEl = this.panel()?.nativeElement;
    const items = this.focusables();
    if (!panelEl || items.length === 0) return;
    const active = document.activeElement;
    const first = items[0];
    const last = items[items.length - 1];
    if (keyEvent.shiftKey && (active === first || !panelEl.contains(active))) {
      keyEvent.preventDefault();
      last.focus();
    } else if (!keyEvent.shiftKey && (active === last || !panelEl.contains(active))) {
      event.preventDefault();
      first.focus();
    }
  }

  private focusables(): HTMLElement[] {
    const panelEl = this.panel()?.nativeElement;
    if (!panelEl) return [];
    const selector =
      'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';
    return Array.from(panelEl.querySelectorAll<HTMLElement>(selector)).filter(
      (el) => el.getAttribute('aria-hidden') !== 'true'
    );
  }

  private restoreFocus(): void {
    const trigger = this.triggerElement;
    this.triggerElement = null;
    if (trigger && document.contains(trigger)) trigger.focus();
  }

  loadParticipants(): void {
    this.requestSub?.unsubscribe();
    this.result.set(null);
    this.copyFeedbackState.set('');
    this.copyFallbackState.set(false);
    this.participants.set([]);
    this.loaded.set(false);
    this.loadError.set('');

    const teamId = this.teamContext.activeTeamId();
    if (!teamId) {
      this.loading.set(false);
      this.loadError.set('Nenhum racha ativo para carregar os participantes.');
      return;
    }

    const gameId = this.gameId();
    this.loading.set(true);
    this.requestSub = forkJoin({
      game: this.api.getGame(teamId, gameId),
      avulsos: this.api.listAvulsos(teamId, gameId)
    }).subscribe({
      next: ({ game, avulsos }) => {
        this.participants.set([
          ...(game.confirmed ?? []).map((person) => person.name),
          ...avulsos.map((avulso) => avulso.name)
        ]);
        this.startsAt.set(game.startsAt);
        this.loadError.set('');
        this.loaded.set(true);
        this.loading.set(false);
      },
      error: () => {
        this.participants.set([]);
        this.result.set(null);
        this.loaded.set(false);
        this.loadError.set('Não foi possível carregar os participantes. Tente novamente.');
        this.loading.set(false);
      }
    });
  }

  runDraw(): void {
    const names = this.participants();
    if (this.loading() || this.loadError() || names.length === 0 || !this.form().valid()) {
      return;
    }
    const numericSize = Number(this.sizeModel().size);
    if (!isTeamSize(numericSize)) {
      return;
    }
    const size: TeamSize = numericSize;
    this.result.set(drawTeams(names, size));
    this.copyFeedbackState.set('');
    this.copyFallbackState.set(false);
  }

  sendWhatsapp(): void {
    const current = this.result();
    if (!current || this.participants().length === 0) return;
    globalThis.open(buildTeamsWhatsappUrl(buildTeamsWhatsappMessage(current, this.startsAt())), '_blank', 'noopener');
  }

  async copyText(): Promise<void> {
    const current = this.result();
    if (!current || this.participants().length === 0) return;
    const text = buildTeamsWhatsappMessage(current, this.startsAt());
    this.copyFeedbackState.set('');
    this.copyFallbackState.set(false);
    try {
      if (!globalThis.navigator.clipboard?.writeText) {
        throw new Error('Clipboard indisponível');
      }
      await globalThis.navigator.clipboard.writeText(text);
      this.copyFeedbackState.set('Texto copiado');
    } catch {
      this.copyFallbackState.set(true);
    }
  }
}
