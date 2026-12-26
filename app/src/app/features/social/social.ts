import { Component, inject, signal } from '@angular/core';
import { LucideArrowRight, LucideExternalLink, LucideShare2, LucideShieldCheck, LucideSparkles, LucideTrash } from '@lucide/angular';
import { form, FormField, minLength, required, submit } from '@angular/forms/signals';
import { ToastService } from '../../core/ui/toast.service';
import { SocialStore } from './social.store';
import { buildCaptionSuggestion } from './social.data';
import { INITIAL_SOCIAL_DRAFT, type SocialDraft, type SocialPost } from './social.model';

@Component({
  selector: 'app-social',
  imports: [
    FormField,
    LucideArrowRight,
    LucideExternalLink,
    LucideShare2,
    LucideShieldCheck,
    LucideSparkles,
    LucideTrash
  ],
  templateUrl: './social.html',
  styles: ':host { display: block; }',
})
export class Social {

  protected readonly store = inject(SocialStore);
  private readonly toast = inject(ToastService);
  protected readonly draftModel = signal<SocialDraft>({ ...INITIAL_SOCIAL_DRAFT });
  protected readonly editingPostId = signal<string | null>(null);
  protected readonly postError = signal('');
  private readonly captionVariant = signal(0);

  protected readonly draftForm = form(this.draftModel, (path) => {
    required(path.title, { message: 'Dê um título para a pauta.' });
    minLength(path.title, 3, { message: 'O título precisa ter pelo menos 3 caracteres.' });
    minLength(path.caption, 15, { message: 'A legenda precisa ter pelo menos 15 caracteres.' });
  });

  protected suggestCaption(): void {
    const suggestion = buildCaptionSuggestion(this.draftModel().topic, this.captionVariant());
    this.captionVariant.update(v => v + 1);
    this.draftModel.update(current => ({ ...current, caption: suggestion }));
    this.postError.set('');
    this.toast.show('Sugestão local aplicada. Revise o texto antes de publicar.');
  }

  protected onSubmit(event: Event): void {
    event.preventDefault();
    void this.persist('published');
  }

  protected savePost(status: 'draft' | 'published'): void {
    void this.persist(status);
  }

  private async persist(status: 'draft' | 'published'): Promise<void> {
    await submit(this.draftForm, {
      onInvalid: () => {
        this.postError.set('Dê um título (mín. 3 caracteres) e uma legenda com pelo menos 15 caracteres.');
      },
      action: async (field) => {
        this.store.savePost(field().value(), status, this.editingPostId());
        this.editingPostId.set(null);
        this.postError.set('');
        this.draftModel.set({ ...INITIAL_SOCIAL_DRAFT });
        return undefined;
      }
    });
  }

  protected resetEditor(): void {
    this.editingPostId.set(null);
    this.postError.set('');
    this.draftModel.set({ ...INITIAL_SOCIAL_DRAFT });
  }

  protected posterTheme(): string {
    const map: Record<string, string> = {
      'Futebol feminino': 'mint',
      'Copa 2027': 'yellow',
      'Gestão do time': 'pink',
      'Bastidores': 'coral'
    };
    return map[this.draftModel().topic] || 'mint';
  }

  protected editPost(post: SocialPost): void {
    this.draftModel.set({
      title: post.title,
      caption: post.caption,
      topic: post.topic,
      channel: post.channel,
      scheduledAt: post.scheduledAt
    });
    this.editingPostId.set(post.id);
    this.postError.set('');
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }

  protected async sharePost(post: SocialPost): Promise<void> {
    await this.store.sharePost(post);
  }
}
