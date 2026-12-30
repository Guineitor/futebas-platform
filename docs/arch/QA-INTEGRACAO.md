# Runbook — QA de integração real em Docker (Futebas)

Este runbook substitui o modelo antigo em que o `qa-reviewer` só rodava `go test` e Vitest com mocks por worktree e declarava o lote aprovado sem subir os containers novos.

## Por que a imagem precisa ser reconstruída

O `docker-compose.yml` compila o binário Go **dentro** da imagem `gateway`. Já o serviço `angular` monta `./app` do disco e roda `ng serve`.

- `docker compose up -d` (sem `--build`) ou `docker compose restart` **reutilizam a imagem antiga do gateway**. Sintoma típico: Angular novo exibindo telas novas, mas chamadas para `/api/teams/.../externals`, `/ball-holder`, `/payment-tasks`, `/games/ensure-next` e `/avulsos` voltando `404`, e migration `004` ausente em banco recém-criado.
- Para subir o ambiente local do usuário após mudar código Go: `docker compose up -d --build` (ou `docker compose build gateway && docker compose up -d --force-recreate gateway`).

## Regras de segurança (obrigatórias para QA e orquestrador)

1. Nunca rodar `docker compose down -v`, `down` ou `volume rm` no projeto padrão `futebas-new-app` do usuário.
2. Nunca parar/reiniciar containers ou processos do usuário nas portas `4200`, `8080` e `5432`.
3. QA em worktree **não** deve rodar `docker compose up` puro (as portas fixas colidem com a stack do usuário e podem subir container apontando para a worktree errada).
4. Use exclusivamente o harness isolado abaixo (ou comandos Docker com projeto explícito começando por `futebas-qa-`).

## Como rodar o harness isolado

Pré-requisitos no host: `docker` com compose v2.24+, `go` 1.27, `python3`, `node` e acesso npm. Chromium headless e `playwright-core` são localizados/instalados em `~/.cache/ms-playwright/` e `/tmp/futebas-e2e` (não altera `app/package.json`).

```bash
./scripts/qa-integration.sh --project futebas-qa-$(date +%s)
```

Flags:
- `--project NOME`: obrigatoriamente prefixo `futebas-qa-` (o script recusa outros nomes).
- `--out-dir DIR`: diretório de relatórios; deve ficar sob `/tmp/futebas-*` (default `/tmp/futebas-it-results`).
- `--keep`: não derruba a stack `futebas-qa-*` ao final (para depuração manual — lembre de derrubar só ela depois).
- `--strict`: retorna exit `1` se qualquer bug for reproduzido (útil para portão automático).
- `--skip-build`: pula rebuild da imagem **apenas** para depurar script do harness; **proibido** como evidência de QA.

### O que ele faz

1. Cria projeto Compose próprio (`futebas-qa-*`) com override temporário em `/tmp` mapeando Postgres, gateway e Angular em **portas efêmeras** (`127.0.0.1::PORTA`).
2. Roda build fresco da imagem `gateway` e `up -d --force-recreate`, esperando `GET /api/teams` → `401` e migration `004` aplicada no Postgres isolado, e Angular respondendo `200`.
3. Executa `smoke_http.py` duas vezes: direto na porta do gateway e pelo proxy do Angular (contratos, RBAC `presidente`/`tesoureira`/`membro`, CORS preflight `PATCH`/`DELETE`, auth 1h/refresh/rotação/401, A1–A4, B2/B3, B5, Caixa e Tarefas legados).
4. Executa teste de upgrade de schema (aplica migrations 001–003, insere dados pré-Lote-5 e sobe o gateway atual aplicando 004, além de restart para provar idempotência).
5. Executa `go test -p 1 ./... -count=1` contra banco descartável no Postgres do projeto QA, conferindo que testes SQL não foram pulados (`--- SKIP`).
6. Executa E2E em Chromium headless real contra o Angular isolado (`e2e_browser.mjs`), registrando screenshots e erros de console/página/HTTP.
7. Derruba com `down -v` **exclusivamente** o projeto `futebas-qa-*` (com guarda de prefixo no `trap`).

### Saídas e códigos de saída

- JSON consolidado: `<out-dir>/results.json` (`totals`, `suites`, `items` com evidência de cada check).
- Resumo legível: `<out-dir>/summary.md` e cópia por execução em `<out-dir>/runs/<runId>/`.
- Itens têm status `passed`, `bug_reproduced`, `failed` (asserção/fluxo) ou `failed_infra` (stack/conexão). Bugs são gravados e a execução continua para não perder cobertura.
- Exit `0` significa que a infraestrutura subiu e todas as suítes rodaram (leia `bug_reproduced`/`failed` no JSON!). Exit `1` com `--strict` quando há bugs; exit diferente de 0 indica falha de infraestrutura/sintaxe.

## Portões obrigatórios de QA

- **Por história** com `qa-reviewer` via `scripts/mkqa.py`:
  - `go` ou `full`: rodam `go vet`, `go build` e `go test -p 1 ./... -count=1` com Postgres real, mais `./scripts/qa-integration.sh` (portão padrão ligado para `go`/`full`).
  - `fe` puro (só CSS/texto sem HTTP): unitários + build; se tocar `app/src/app/core` HTTP, services, interceptor ou integração de componentes, passar `--integration`.
- **Pós-merge de cada lote na `main`:** rodar o harness na `main` mergeada com build fresco antes de liberar o próximo lote ou declarar o plano concluído. Não confiar só em testes isolados de branches que foram desenvolvidas separadamente.
- **Interpretação:** `PARECER: APROVADO` só vale com portão obrigatório executado e verde. Bug reproduzido que viole AC/contrato ou impeça fluxo essencial é P0/P1 (`PARECER: BLOQUEADO (P0/P1)`). Se o Docker/host impossibilitar o portão obrigatório, registrar P1 de portão não executado e bloquear em vez de aprovar no escuro.
