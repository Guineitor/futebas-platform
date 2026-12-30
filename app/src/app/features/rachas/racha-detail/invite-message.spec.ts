import { describe, expect, it } from 'vitest';
import { buildExternalInviteMessage, buildInviteWhatsappUrl } from './invite-message';

describe('invite-message', () => {
  it('monta a mensagem exata sem barra duplicada e com nome trimado', () => {
    expect(
      buildExternalInviteMessage({
        teamName: 'Meu Racha',
        inviteCode: 'ABC123',
        baseUrl: 'http://localhost:4200/',
      }),
    ).toBe(
      'Olá! Você foi convidado(a) para o racha Meu Racha no Futebas. Acesse http://localhost:4200 e entre com o código do racha: ABC123',
    );
    expect(
      buildExternalInviteMessage({
        teamName: '  Meu Racha  ',
        inviteCode: 'ABC123',
        baseUrl: 'http://localhost:4200',
      }),
    ).toContain('para o racha Meu Racha no Futebas');
  });

  it('monta URL wa.me sem telefone com a mensagem codificada', () => {
    const message = 'Convite com acento & código: ABC123';
    const url = buildInviteWhatsappUrl(message);
    expect(url).toBe('https://wa.me/?text=' + encodeURIComponent(message));
    expect(url).not.toMatch(/wa\.me\/\d/);
  });
});
