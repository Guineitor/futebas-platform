import { computed, inject, signal, Service } from '@angular/core';
import { BrowserStorage } from '../../core/storage/browser-storage';
import { STORAGE_KEYS } from '../../core/constants/storage-keys';
import { ToastService } from '../../core/ui/toast.service';
import { DEFAULT_POSTS } from './social.data';
import type { PostFilter, SocialDraft, SocialPost } from './social.model';

@Service()
export class SocialStore {
  private readonly storage = inject(BrowserStorage);
  private readonly toast = inject(ToastService);
  private readonly postsState = signal<SocialPost[]>(
    this.storage.read(STORAGE_KEYS.posts, [...DEFAULT_POSTS]).map(post => ({ ...post }))
  );
  private readonly filterState = signal<PostFilter>('all');

  readonly posts = this.postsState.asReadonly();
  readonly postFilter = this.filterState.asReadonly();
  readonly filteredPosts = computed(() => {
    const filter = this.filterState();
    return filter === 'all' ? this.posts() : this.posts().filter(post => post.status === filter);
  });

  savePost(draft: SocialDraft, status: 'draft' | 'published', editingId: string | null): void {
    const current = this.posts();
    const next = editingId
      ? current.map(post => post.id === editingId ? {
          ...post,
          title: draft.title.trim(),
          caption: draft.caption.trim(),
          topic: draft.topic,
          channel: draft.channel,
          status,
          scheduledAt: draft.scheduledAt
        } : post)
      : [{
          id: `post-${Date.now()}`,
          title: draft.title.trim(),
          caption: draft.caption.trim(),
          topic: draft.topic,
          channel: draft.channel,
          status,
          scheduledAt: draft.scheduledAt,
          createdAt: new Date().toLocaleDateString('pt-BR')
        }, ...current];

    this.commitPosts(next);
    this.toast.show(
      status === 'published'
        ? 'Publicado no mural local do Futebas. Nenhuma rede externa foi acessada.'
        : 'Rascunho salvo neste navegador.'
    );
  }

  setFilter(filter: PostFilter): void { this.filterState.set(filter); }

  deletePost(id: string): void {
    this.commitPosts(this.posts().filter(post => post.id !== id));
    this.toast.show('Item removido do mural local.');
  }

  async sharePost(post: SocialPost): Promise<void> {
    if (navigator.share) {
      try {
        await navigator.share({ title: post.title, text: post.caption });
        return;
      } catch (error) {
        if ((error as DOMException)?.name === 'AbortError') return;
      }
    }
    try {
      await navigator.clipboard.writeText(`${post.title}\n\n${post.caption}`);
      this.toast.show('Texto copiado para compartilhar na sua rede.');
    } catch {
      this.toast.show('Não foi possível copiar automaticamente.');
    }
  }

  private commitPosts(next: SocialPost[]): void {
    this.postsState.set(next);
    this.storage.write(STORAGE_KEYS.posts, next);
  }
}
