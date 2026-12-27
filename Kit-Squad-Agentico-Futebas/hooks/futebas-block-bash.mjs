// Camada extra de segurança — NÃO é infalível (hooks do CLI são fail-open).
let input = '';
process.stdin.on('data', (c) => { input += c; });
process.stdin.on('end', () => {
  try {
    const payload = JSON.parse(input || '{}');
    const cmd = payload.tool_input?.command ?? '';
    const blocked = [
      /rm\s+-rf/i,
      /git\s+push/i,
      /npm\s+publish/i,
      /stripe\s+.*(sk_live|rk_live)/i,
      /mkfs\.|dd\s+if=/i
    ];
    if (blocked.some((re) => re.test(cmd))) {
      console.error('Comando bloqueado pela política local do squad Futebas.');
      process.exit(2);
    }
  } catch {
    // Falha ao ler evento: deixa seguir para avaliação normal de permissões.
  }
  process.exit(0);
});
