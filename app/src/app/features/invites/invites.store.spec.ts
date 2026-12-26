import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { InvitesStore } from './invites.store';

describe('InvitesStore', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({ providers: [provideZonelessChangeDetection()] });
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    localStorage.clear();
  });

  it('mantém WhatsApp como canal inicial, normaliza DDI e oferece alternativas', () => {
    const store = TestBed.inject(InvitesStore);
    expect(store.addContact('Marina', '11999990000', '')).toBe(true);
    expect(store.preferredChannel()).toBe('whatsapp');
    expect(store.inviteUrl(store.contacts()[0])).toMatch(/^https:\/\/wa\.me\/5511999990000/);

    store.setChannel('telegram');
    expect(store.inviteUrl(store.contacts()[0])).toMatch(/^https:\/\/t\.me\/share\/url/);
  });

  it('atualiza listas imutavelmente e recalcula contagens derivadas por computed', () => {
    const store = TestBed.inject(InvitesStore);
    const before = store.contacts();
    store.addContact('Bia', '11988880000');
    store.addContact('Caio', '', 'caio@exemplo.com');
    expect(before).toHaveLength(0);
    expect(store.contacts()).toHaveLength(2);
    expect(store.selectedContactsCount()).toBe(2);

    const id = store.contacts()[0].id;
    store.toggleContact(id);
    expect(store.selectedContactsCount()).toBe(1);
    store.markInvited(id);
    store.markInvited(store.contacts()[1].id);
    expect(store.invitedCount()).toBe(2);
    expect(JSON.parse(localStorage.getItem('futebas.contacts.v1') ?? '[]')).toHaveLength(2);
  });
});
