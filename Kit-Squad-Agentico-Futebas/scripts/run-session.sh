#!/usr/bin/env bash
# Wrapper para sessões não-interativas (kimi -p) com limite de tempo, num worktree/diretório JÁ existente.
# Uso: ./scripts/run-session.sh <nome-do-agente> <arquivo-prompt.md> [minutos_maximos] [diretorio_trabalho]
# Ex.: ./scripts/run-session.sh qa-reviewer /caminho/prompt-qa.md 20 /caminho/do/worktree-da-issue
set -euo pipefail

AGENT="${1:?Informe o nome do agente (ex.: qa-reviewer)}"
PROMPT_FILE="${2:?Informe o caminho do arquivo de prompt .md}"
MAX_MIN="${3:-25}"
WORKDIR="${4:-$PWD}"

if [[ ! -f "$PROMPT_FILE" ]]; then
  echo "Erro: arquivo de prompt não encontrado: $PROMPT_FILE" >&2
  exit 1
fi
PROMPT_FILE="$(cd "$(dirname "$PROMPT_FILE")" && pwd)/$(basename "$PROMPT_FILE")"

if [[ ! -d "$WORKDIR" ]]; then
  echo "Erro: diretório de trabalho não encontrado: $WORKDIR" >&2
  exit 1
fi
WORKDIR="$(cd "$WORKDIR" && pwd)"

# ATENÇÃO: kimi -p usa permissão 'auto' internamente. Rode só em worktree isolada,
# com limite de tempo via timeout/gtimeout e SEM chaves reais exportadas no ambiente.
TIMEOUT_BIN=""
if command -v timeout >/dev/null 2>&1; then
  TIMEOUT_BIN="timeout"
elif command -v gtimeout >/dev/null 2>&1; then
  TIMEOUT_BIN="gtimeout"
fi

mkdir -p "$WORKDIR/.squad-logs"
LOG_FILE="$WORKDIR/.squad-logs/squad-${AGENT}-$(date +%s).log"

echo "Iniciando ${AGENT} em ${WORKDIR} (limite: ${MAX_MIN} min). Log: ${LOG_FILE}"

if [[ -n "$TIMEOUT_BIN" ]]; then
  if (cd "$WORKDIR" && "$TIMEOUT_BIN" "${MAX_MIN}m" kimi -p --agent "$AGENT" --file "$PROMPT_FILE") > "$LOG_FILE" 2>&1; then
    EXIT_CODE=0
  else
    EXIT_CODE=$?
  fi
else
  echo "Aviso: nem 'timeout' nem 'gtimeout' encontrado. Rode sem limite de SO apenas por sua conta e risco." >&2
  if (cd "$WORKDIR" && kimi -p --agent "$AGENT" --file "$PROMPT_FILE") > "$LOG_FILE" 2>&1; then
    EXIT_CODE=0
  else
    EXIT_CODE=$?
  fi
fi

echo "Fim com código ${EXIT_CODE} (124 = tempo esgotado)."
echo "Revise com: git -C '$WORKDIR' status e git -C '$WORKDIR' diff antes de qualquer merge."
exit "$EXIT_CODE"
