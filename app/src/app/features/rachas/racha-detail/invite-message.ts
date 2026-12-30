export function buildExternalInviteMessage(params: {
  teamName: string;
  inviteCode: string;
  baseUrl: string;
}): string {
  return (
    'Olá! Você foi convidado(a) para o racha ' +
    params.teamName.trim() +
    ' no Futebas. Acesse ' +
    params.baseUrl.replace(/\/$/, '') +
    ' e entre com o código do racha: ' +
    params.inviteCode
  );
}

export function buildInviteWhatsappUrl(message: string): string {
  return 'https://wa.me/?text=' + encodeURIComponent(message);
}
