import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { SocialStore } from './social.store';

describe('SocialStore', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({ providers: [provideZonelessChangeDetection()] });
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    localStorage.clear();
  });

  it('separa rascunhos e publicações do mural local com computed', () => {
    const store = TestBed.inject(SocialStore);
    store.setFilter('draft');
    const initialDrafts = store.filteredPosts().length;
    store.savePost({ title: 'Nova pauta', topic: 'Bastidores', channel: 'Instagram', caption: 'Texto suficientemente longo para a regra de validação.', scheduledAt: '' }, 'draft', null);
    expect(store.filteredPosts()).toHaveLength(initialDrafts + 1);

    store.setFilter('published');
    expect(store.filteredPosts().every(post => post.status === 'published')).toBe(true);
  });
});
