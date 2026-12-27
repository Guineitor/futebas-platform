#!/usr/bin/env bash
# Wrapper seguro para sessões não-interativas (kimi -p) com limite de tempo e worktree isolada.
# Uso: ./scripts/run-session.sh <nome-do-agente> <arquivo-prompt.md> [minutos_maximos]
# Ex.: ./scripts/run-session.sh qa-reviewer prompts/qa-fila-1.md 20
set -euo pipefail

AGENT="${1:?Informe o nome do agente (ex.: qa-reviewer)}"
PROMPT_FILE="${2:?Informe o caminho do arquivo de prompt .md}"
MAX_MIN="${3:-25}"

if [[ ! -f "$PROMPT_FILE" ]]; then
  echo "Erro: arquivo de prompt não encontrado: $PROMPT_FILE" >&2
  exit 1
fi

# ATENÇÃO: kimi -p usa permissão 'auto' internamente (não pergunta antes de rodar ferramentas).
# Por isso: (1) rodamos num worktree novo isolado (-w), (2) limitamos o tempo via timeout/gtimeout do SO.
# NUNCA exporte chaves reais de Stripe/SMTP na mesma shell/cron que roda este script.

TIMEOUT_BIN=""
if command -v timeout >/dev/null 2>&1; then
  TIMEOUT_BIN="timeout"
elif command -v gtimeout >/dev/null 2>&1; then
  TIMEOUT_BIN="gtimeout"
fi

WT_NAME="squad-${AGENT}-$(date +%s)"
mkdir -p .squad-logs
LOG_FILE=".squad-logs/${WT_NAME}.log"

echo "Iniciando ${AGENT} na worktree ${WT_NAME} (limite: ${MAX_MIN} min). Log: ${LOG_FILE}"

if [[ -n "$TIMEOUT_BIN" ]]; then
  "$TIMEOUT_BIN" "${MAX_MIN}m" kimi -p --agent "$AGENT" --file "$PROMPT_FILE" -w "$WT_NAME" > "$LOG_FILE" 2>&1
else
  echo "Aviso: nem 'timeout' nem 'gtimeout' encontrado. Rode 'brew install coreutils' (macOS) ou instale coreutils (Linux)." >&2
  kimi -p --agent "$AGENT" --file "$PROMPT_FILE" -w "$WT_NAME" > "$LOG_FILE" 2>&1
fi

EXIT_CODE=$?
echo "Fim com código ${EXIT_CODE} (124 = tempo esgotado). Worktree preservada para sua revisão."
echo "Revise com: ls ~/.kimi-code/worktrees/ e git status dentro da worktree antes de qualquer merge."
exit $EXIT_CODE
