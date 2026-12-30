#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT="futebas-qa-$(date +%s)-$$"
KEEP=0
STRICT=0
SKIP_BUILD=0
OUT_DIR="/tmp/futebas-it-results"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --project) PROJECT="${2:?valor para --project}"; shift 2 ;;
    --keep) KEEP=1; shift ;;
    --strict) STRICT=1; shift ;;
    --skip-build) SKIP_BUILD=1; shift ;;
    --out-dir) OUT_DIR="${2:?valor para --out-dir}"; shift 2 ;;
    -h|--help)
      echo "Uso: $0 [--project futebas-qa-xxx] [--keep] [--strict] [--skip-build] [--out-dir /tmp/futebas-it-results]"
      exit 0 ;;
    *) echo "Argumento desconhecido: $1" >&2; exit 2 ;;
  esac
done

if [[ "$PROJECT" != futebas-qa-* ]]; then
  echo "ERRO: --project deve comecar com 'futebas-qa-' (recebido: '$PROJECT'). Recusado por seguranca." >&2
  exit 2
fi
if [[ "$OUT_DIR" != /tmp/futebas-* ]]; then
  echo "ERRO: --out-dir deve ficar em /tmp/futebas-* (recebido: '$OUT_DIR')." >&2
  exit 2
fi

RUN_ID="$(date +%Y%m%d-%H%M%S)-$$"
RUN_DIR="$OUT_DIR/runs/$RUN_ID"
OVERRIDE="$(mktemp /tmp/futebas-qa-override-XXXXXX.yml)"
mkdir -p "$RUN_DIR" "$OUT_DIR"

cat > "$OVERRIDE" <<'YAML'
services:
  postgres:
    ports: !override ["127.0.0.1::5432"]
  gateway:
    ports: !override ["127.0.0.1::8080"]
  angular:
    ports: !override ["127.0.0.1::4200"]
YAML

INFRA_ERRORS=()
UPGRADE_CONTAINER=""
START_TS="$(date +%s)"

dc() {
  docker compose -p "$PROJECT" -f "$ROOT/docker-compose.yml" -f "$OVERRIDE" "$@"
}

cleanup() {
  local rc=$?
  set +e
  trap - EXIT
  if [[ -n "$UPGRADE_CONTAINER" && "$UPGRADE_CONTAINER" == futebas-qa-* ]]; then
    docker rm -f "$UPGRADE_CONTAINER" >/dev/null 2>&1 || true
  fi
  if [[ "$PROJECT" != futebas-qa-* ]]; then
    echo "SEGURANCA: cleanup abortado para projeto invalido '$PROJECT'." >&2
    exit 99
  fi
  if [[ "$KEEP" -eq 0 ]]; then
    echo "[cleanup] docker compose -p $PROJECT ... down -v (exclusivamente projeto futebas-qa-*)"
    if [[ "$rc" -ne 0 || "${#INFRA_ERRORS[@]}" -gt 0 ]]; then
      dc logs --tail=100 > "$RUN_DIR/compose-on-failure-logs.txt" 2>&1 || true
      dc logs --tail=100 >&2 || true
    fi
    dc down -v --remove-orphans > "$RUN_DIR/compose-down.log" 2>&1 || dc down -v --remove-orphans >&2 || true
  else
    dc ps > "$RUN_DIR/compose-keep-ps.txt" 2>&1 || true
    echo "[--keep] Stack $PROJECT preservada intencionalmente."
  fi
  rm -f "$OVERRIDE"
  exit "$rc"
}
trap cleanup EXIT

# Garante que arquivos de resultado desta execucao nao misturem relatorio anterior.
rm -f "$OUT_DIR/smoke_gateway_direct.json" "$OUT_DIR/smoke_angular_proxy.json" \
      "$OUT_DIR/migration_upgrade.json" "$OUT_DIR/go_test.json" "$OUT_DIR/e2e_browser.json" \
      "$OUT_DIR/go_test.log" "$OUT_DIR/results.json" "$OUT_DIR/summary.md"

printf 'Projeto QA: %s\nOverride: %s\nOutDir: %s\n' "$PROJECT" "$OVERRIDE" "$OUT_DIR"
dc config > "$RUN_DIR/compose-config-resolved.yml"
docker compose -p "$PROJECT" -f "$ROOT/docker-compose.yml" -f "$OVERRIDE" config --quiet

# Confere volumes para garantir que sao do projeto QA (nunca pgdata do usuario).
docker volume ls --format '{{.Name}}' --filter "name=${PROJECT}_" > "$RUN_DIR/volumes-before-up.txt" || true

if [[ "$SKIP_BUILD" -eq 1 ]]; then
  echo "[build] --skip-build informado: subindo com --build apenas se imagem ausente."
  dc up -d --build --force-recreate
else
  echo "[build] Build fresco do gateway..."
  dc build gateway 2>&1 | tee "$RUN_DIR/docker-build-gateway.log"
  echo "[up] Subida forcando recriacao completa (sem reutilizar containers antigos)..."
  dc up -d --force-recreate 2>&1 | tee "$RUN_DIR/docker-up.log"
fi

PG_CID="$(dc ps -q postgres)"
if [[ -z "$PG_CID" ]]; then
  dc logs --tail=100 >&2 || true
  echo "ERRO: container postgres QA nao encontrado." >&2
  exit 3
fi
PG_PROJECT_LABEL="$(docker inspect -f '{{ index .Config.Labels "com.docker.compose.project" }}' "$PG_CID")"
if [[ "$PG_PROJECT_LABEL" != "$PROJECT" || "$PG_PROJECT_LABEL" != futebas-qa-* ]]; then
  echo "ERRO: label de projeto do postgres nao confere ($PG_PROJECT_LABEL != $PROJECT). Abortado." >&2
  exit 3
fi

echo "[ports] Publicacoes efemeras:"
PG_HOST_PORT="$(dc port postgres 5432 | head -n1 | awk -F: '{print $NF}')"
GW_HOST_PORT="$(dc port gateway 8080 | head -n1 | awk -F: '{print $NF}')"
NG_HOST_PORT="$(dc port angular 4200 | head -n1 | awk -F: '{print $NF}')"
echo "postgres=$PG_HOST_PORT gateway=$GW_HOST_PORT angular=$NG_HOST_PORT" | tee "$RUN_DIR/ports.txt"
[[ "$PG_HOST_PORT" =~ ^[0-9]+$ && "$GW_HOST_PORT" =~ ^[0-9]+$ && "$NG_HOST_PORT" =~ ^[0-9]+$ ]]

echo "[readiness] Aguardando Postgres..."
for _ in $(seq 1 60); do
  if docker exec "$PG_CID" pg_isready -U futebas -d futebas >/dev/null 2>&1; then break; fi
  sleep 2
done
docker exec "$PG_CID" pg_isready -U futebas -d futebas

echo "[readiness] Aguardando gateway (401 em /api/teams) + migration 004..."
GW_READY=0
for i in $(seq 1 90); do
  CODE="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${GW_HOST_PORT}/api/teams" || true)"
  SQL_STATE="$(docker exec -i "$PG_CID" psql -U futebas -d futebas -tAc "SELECT CASE WHEN to_regclass('public.team_externals') IS NOT NULL AND to_regclass('public.game_avulsos') IS NOT NULL AND to_regclass('public.payment_task_settlements') IS NOT NULL AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='teams' AND column_name='valor_avulso_cents') THEN 'ok' ELSE 'missing' END" 2>/dev/null | tr -d '[:space:]' || true)"
  if [[ "$CODE" == "401" && "$SQL_STATE" == "ok" ]]; then
    GW_READY=1
    echo "[readiness] Gateway pronto (401 + tabelas/colunas migration 004) apos $((i*2))s."
    break
  fi
  if (( i % 10 == 0 )); then echo "[readiness] gateway code=$CODE sql004=$SQL_STATE (${i}x2s)"; fi
  sleep 2
done
if [[ "$GW_READY" -ne 1 ]]; then
  dc logs --tail=100 gateway postgres >&2 || true
  echo "ERRO: gateway nao ficou pronto com migration 004." >&2
  exit 4
fi

echo "[readiness] Aguardando Angular em http://127.0.0.1:${NG_HOST_PORT}/ (ate 360s)..."
NG_START="$(date +%s)"
NG_READY=0
while (( $(date +%s) - NG_START < 360 )); do
  ELAPSED=$(( $(date +%s) - NG_START ))
  CODE="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${NG_HOST_PORT}/" || true)"
  if [[ "$CODE" == "200" ]]; then
    NG_READY=1
    echo "[readiness] Angular HTTP 200 apos ${ELAPSED}s."
    break
  fi
  if (( ELAPSED % 15 < 4 )); then
    echo "[readiness] Angular ainda compilando/instalando... http=$CODE elapsed=${ELAPSED}s"
  fi
  sleep 3
done
dc logs --tail=80 angular gateway > "$RUN_DIR/angular-gateway-ready-logs.txt" 2>&1 || true
if [[ "$NG_READY" -ne 1 ]]; then
  cat "$RUN_DIR/angular-gateway-ready-logs.txt" >&2
  echo "ERRO: Angular nao respondeu 200 em 360s." >&2
  exit 5
fi

# Playwright-core isolado em /tmp (nunca altera app/package.json)
if [[ ! -f /tmp/futebas-e2e/node_modules/playwright-core/index.mjs ]]; then
  mkdir -p /tmp/futebas-e2e
  PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 npm install --prefix /tmp/futebas-e2e playwright-core --no-audit --no-fund
fi
CHROMIUM_BIN="$HOME/.cache/ms-playwright/chromium_headless_shell-1260/chrome-headless-shell-linux64/chrome-headless-shell"
if [[ ! -x "$CHROMIUM_BIN" ]]; then
  CHROMIUM_BIN="$HOME/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome"
fi
[[ -x "$CHROMIUM_BIN" ]]

GW_URL="http://127.0.0.1:${GW_HOST_PORT}"
NG_URL="http://127.0.0.1:${NG_HOST_PORT}"

echo "[suite 1/5] Smoke HTTP direto no gateway ($GW_URL)"
if ! python3 "$ROOT/scripts/qa/smoke_http.py" --base-url "$GW_URL" --label "gateway-direct" \
      --pg-container "$PG_CID" --out "$OUT_DIR/smoke_gateway_direct.json" 2>&1 | tee "$RUN_DIR/smoke-gateway-direct.log"; then
  INFRA_ERRORS+=("Smoke HTTP direto retornou codigo de falha de infraestrutura (ver smoke_gateway_direct.json).")
fi

echo "[suite 2/5] Smoke HTTP via proxy Angular ($NG_URL)"
if ! python3 "$ROOT/scripts/qa/smoke_http.py" --base-url "$NG_URL" --label "angular-proxy" \
      --pg-container "$PG_CID" --out "$OUT_DIR/smoke_angular_proxy.json" 2>&1 | tee "$RUN_DIR/smoke-angular-proxy.log"; then
  INFRA_ERRORS+=("Smoke HTTP proxy Angular retornou codigo de falha de infraestrutura (ver smoke_angular_proxy.json).")
fi

echo "[suite 3/5] Upgrade de migration 004 em banco legado pre-004"
JWT_SECRET_EFFECTIVE="$(dc exec -T gateway printenv JWT_SECRET 2>/dev/null || printf '%s' 'troque-por-uma-chave-com-pelo-menos-32-caracteres')"
GW_IMAGE_ID="$(docker inspect -f '{{.Image}}' "$(dc ps -q gateway)")"
NETWORK_NAME="$(docker inspect -f '{{range $k,$v := .NetworkSettings.Networks}}{{$k}}{{end}}' "$PG_CID" | awk '{print $1}')"
UPGRADE_CONTAINER="${PROJECT}-upg-bootstrap"
if ! python3 "$ROOT/scripts/qa/migration_upgrade.py" --root "$ROOT" --pg-container "$PG_CID" \
      --project "$PROJECT" --image "$GW_IMAGE_ID" --jwt-secret "$JWT_SECRET_EFFECTIVE" \
      --out "$OUT_DIR/migration_upgrade.json" 2>&1 | tee "$RUN_DIR/migration-upgrade.log"; then
  INFRA_ERRORS+=("Teste de upgrade de migration falhou por erro de infraestrutura/script.")
fi
UPGRADE_CONTAINER=""

echo "[suite 4/5] go test -p 1 ./... -count=1 com TEST_DATABASE_URL em DB exclusivo do Postgres QA"
if ! python3 "$ROOT/scripts/qa/run_go_tests.py" --pg-container "$PG_CID" --project "$PROJECT" \
      --pg-host-port "$PG_HOST_PORT" --gateway-dir "$ROOT/gateway" \
      --out "$OUT_DIR/go_test.json" --log-out "$OUT_DIR/go_test.log" 2>&1 | tee "$RUN_DIR/go-test.log"; then
  INFRA_ERRORS+=("Runner de go test falhou por infraestrutura (container label/DB).")
fi

echo "[suite 5/5] E2E browser headless real contra Angular ($NG_URL)"
E2E_ART_DIR="$OUT_DIR/e2e-artifacts-$RUN_ID"
if ! node "$ROOT/scripts/qa/e2e_browser.mjs" --base-url "$NG_URL" --api-base-url "$GW_URL" \
      --out "$OUT_DIR/e2e_browser.json" --artifacts-dir "$E2E_ART_DIR" \
      --executable-path "$CHROMIUM_BIN" 2>&1 | tee "$RUN_DIR/e2e-browser.log"; then
  INFRA_ERRORS+=("E2E browser abortou com erro fatal de execucao/browser (ver e2e_browser.json e log).")
fi

END_TS="$(date +%s)"
DURATION_SEC="$(python3 -c "print(round($END_TS - $START_TS, 2))")"
INFRA_ARGS=()
for err in "${INFRA_ERRORS[@]}"; do INFRA_ARGS+=(--infra-error "$err"); done

python3 "$ROOT/scripts/qa/build_report.py" --out-dir "$OUT_DIR" --run-id "$RUN_ID" --project "$PROJECT" \
  --duration-sec "$DURATION_SEC" --gateway-url "$GW_URL" --angular-url "$NG_URL" "${INFRA_ARGS[@]}" \
  | tee "$RUN_DIR/report-build.log"

BUGS="$(python3 -c "import json; d=json.load(open('$OUT_DIR/results.json')); print(d['totals'].get('bug_reproduced',0))")"
STRICT_RC=0
if [[ "$STRICT" -eq 1 && "$BUGS" -gt 0 ]]; then STRICT_RC=1; fi

echo "========================================================================"
echo "QA finalizado em ${DURATION_SEC}s. Relatorio: $OUT_DIR/summary.md e $OUT_DIR/results.json"
python3 -c "import json; d=json.load(open('$OUT_DIR/results.json')); print('Totais:', d['totals'], 'infraFailed:', d['infraFailed'])"
if [[ "${#INFRA_ERRORS[@]}" -gt 0 ]]; then exit 1; fi
exit "$STRICT_RC"
