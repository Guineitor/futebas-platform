# Futebas — Kit de Squad Agêntico (Go 1.27+ Backend + Angular 22 Frontend)

Stack fixa decidida pelo fundador: **Frontend Angular 22** (`src/`, agente `frontend-angular`) e **Backend Go 1.27+** (`server/`, especialista `go-developer`). Não existe agente de backend TypeScript neste kit.

## Conteúdo e instalação no seu PC

O zip contém:
- `.kimi-code/agents/`: `po`, `tech-lead`, `frontend-angular`, `go-developer`, `qa-reviewer`, `research-marketing` (6 papéis).
- `prompts/`: prompts prontos dos Portões 1 e 2 e template de issue.
- `config/config-snippet.toml`, `hooks/futebas-block-bash.mjs`, `scripts/run-session.sh` e este guia.
*(Estes mesmos arquivos `.kimi-code/agents/` também já foram colocados dentro do projeto Futebas aqui na plataforma.)*

### Instalação limpa (IMPORTANTE se você já extraiu versão anterior do kit)

Versões antigas do kit continham `.kimi-code/agents/backend-payments.md` (backend TypeScript). Extrair um zip novo **não apaga** arquivos antigos. Remova-o explicitamente:

1. Extraia este zip na raiz do repositório Futebas.
2. Apague o agente antigo de backend TS se existir:
   ```bash
   rm -f .kimi-code/agents/backend-payments.md
   ls .kimi-code/agents/   # deve listar só: frontend-angular, go-developer, po, qa-reviewer, research-marketing, tech-lead
   ```
3. Preparação do Git e pastas:
   - Garanta `git status` funcionando e `main` limpa (commite o baseline).
   - Verifique que `.gitignore` contém `.squad-logs/` e `.kimi-code/local.toml` (já está no `.gitignore` atualizado do projeto).
   - Copie o cronograma atualizado (revisão Go 1.27+) para `docs/Cronograma-Futebas-14-dias.md`:
     `mkdir -p docs && cp /caminho/Cronograma-Futebas-14-dias.md docs/`
4. Modelos e subagentes:
   - No CLI, `/model` → confirme que **K3.2 Flash** está disponível (se não aparecer: `/logout` e `/login`).
   - `/secondary-model` → selecione **K3.2 Flash** para todos os subagentes delegados (evita herdar K3.1 Pro caro e evita editar alias no TOML).
5. (Opcional, 5 min) Proteção extra:
   - Copie `hooks/futebas-block-bash.mjs` para `~/.kimi-code/hooks/futebas-block-bash.mjs`.
   - Veja `config/config-snippet.toml` para mesclar regras deny e hook em `~/.kimi-code/config.toml` (faça backup do seu config antes).

## Pré-requisito de máquina para o backend Go

- **Go 1.27+** instalado (baixe o último patch 1.27.x em https://go.dev/dl/). Verifique: `go version` → precisa retornar `go1.27...`. Se sua máquina estiver sem Go ou com Go antigo, instale ANTES de rodar as issues de backend (o `go-developer` é instruído a parar e pedir instalação em vez de alterar Go do sistema sozinho).
- **Docker** (para Postgres de teste local isolado sem bagunçar o Postgres da máquina) ou Postgres local disponível.

## Sequência obrigatória (não pule portões)

### Portão 1 — PO Agêntico (45–60 min seus)
- Rode `kimi --plan` em sessão nova. Modelo K3.2 Flash `high` (ou K3.1 Pro `high` só aqui).
- Cole `prompts/01-po-sessao.md`. Ele já fixa backend Go 1.27+ em `server/` e o recorte Racha Âncora + baixa manual Pix.
- Aprove, grave `docs/mvp/PRD-MVP.md` e `docs/mvp/BACKLOG.md`, commite na `main` local e feche a sessão.

### Portão 2 — Tech Lead Agêntico (45–60 min seus)
- Abra sessão NOVA: `kimi`, `/model` = K3.1 Pro, `/effort` = `high` (única sessão onde recomendo fortemente Pro).
- Cole `prompts/02-techlead-sessao.md` (já é 100% Go — ele não pergunta mais TS vs Go).
- Ele checa `go version` e grava `ADR-001-mvp-go.md` (máx. 2 páginas, ≤9 tabelas na migration 1), `docs/arch/openapi-slice1.yaml` e `PLANO-LOTE1.md` (podendo deixar a migration SQL pronta).
- Revise e aprove: pacotes Go/dependências mínimas do `go.mod`, tabelas do Slice 1 e contrato OpenAPI. Commite em `main` local e feche a sessão.

### Portão 3 — Liberar os times (lotes de 20–40 min por issue)
- No máximo **2 sessões de escrita ao mesmo tempo** no começo, cada uma numa worktree e com `--agent` correto:
  ```bash
  # Backend Go (só toca em server/)
  kimi -w fut-01-server-setup --agent go-developer
  # Frontend Angular (só toca em src/, após contrato OpenAPI gravado)
  kimi -w fut-03-tela-jogo --agent frontend-angular
  ```
- Em cada sessão: `/model` = K3.2 Flash, `/effort` = `high` (ou `low` apenas para UI/texto mecânico em sessão separada — **nunca troque effort no meio da conversa**, porque invalida o cache de contexto e aumenta tokens).
- Cole o prompt da issue usando `prompts/issue-template.md`.
- Revisão antes de merge: peça ao `qa-reviewer` (na sessão principal ou `kimi -p --agent qa-reviewer ...`) para revisar o diff da worktree. Ele não tem Write/Edit e checa segurança de caixa/RBAC em Go e regras do Angular 22. Você só mescla na `main` o que tiver `PARECER: APROVADO` e testes verdes — 2 a 3 vezes ao dia.

## Economia de tokens (regras que mais fazem diferença)

- **Sessões separadas para LOW e HIGH:** trocar modelo ou effort no meio da conversa invalida cache. Sessão LOW para textos/tarefas mecânicas; sessão HIGH para lógica Go de ledger/RBAC e Angular com Signal Forms.
- **Saída curta obrigatória:** todos os agentes deste kit terminam com relatório de no máximo 15 linhas (sem colar código já salvo e sem narrar passo a passo) e só leem os arquivos citados na issue.
- **Testes reais além do compilador:** exija `go vet`/`go test` com Postgres real e `npm run test:run`, e para integrações full-stack exija o portão em container com imagem reconstruída via `./scripts/qa-integration.sh` (detalhes em `docs/arch/QA-INTEGRACAO.md`). `httptest` e mocks Vitest isolados não substituem smoke HTTP/CORS no container.
- **Escalonamento:** máximo 2 tentativas do Flash no mesmo erro; se continuar falhando, abra sessão curta nova com K3.1 Pro HIGH apenas com o diff + log do erro.

## Programar tempo de trabalho (autonomia segura)

- **Modo interativo (recomendado para código):** worktrees com `kimi -w nome --agent ...` e aprovações ligadas. Nunca `--yolo` na sua pasta principal.
- **Modo não-interativo (`kimi -p`):** no Kimi Code CLI, `-p` usa permissão `auto` internamente (não pede aprovação para ferramentas comuns). Use SOMENTE com worktree isolada (`-w` — que o próprio `-p` aceita), tempo máximo do SO e sem chaves reais exportadas no ambiente.
  - Script pronto: `chmod +x scripts/run-session.sh && ./scripts/run-session.sh qa-reviewer prompts/qa-tarefa.md 20` (no macOS instale `brew install coreutils` para ter `timeout`/`gtimeout`).
  - Agende no `cron` apenas jobs de teste/relatório/rascunho. Nunca agende merge em `main`, deploy, publicação (`kimix website publish`), envio de mensagens ou cobrança Stripe real.
