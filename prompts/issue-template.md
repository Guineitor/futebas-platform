# Template de Prompt para Sessão de Execução (1 issue por sessão/worktree)

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-XX-nome --agent go-developer` (backend) ou `kimi -w fut-XX-nome --agent frontend-angular` (frontend). Abre worktree isolada a partir do `HEAD` commitado.
> Escolha `/model` = K3.2 Flash e `/effort` = `high` (padrão para código) ou `low` (só para markup/texto simples em sessão própria). Não mude modelo nem effort no meio da sessão. Não chame subagentes.

Implemente SOMENTE a issue FUT-XX abaixo.

Leia apenas: `docs/arch/openapi-slice1.yaml` (se mexer em API), `app/AGENTS.md` (somente se mexer em `app/`) e os arquivos listados em "Arquivos permitidos" (e testes do mesmo diretório). Não leia `AGENTS.md` da raiz (não existe), não releia o cronograma inteiro nem varra o repo.

- Agente/papel desta sessão: `<go-developer | frontend-angular>` (escolha UM de acordo com a pasta da issue)
- Título: <título>
- Escopo: <colar bullets do BACKLOG>
- Fora de escopo: <colar bullets>
- Arquivos permitidos (pode criar/editar SOMENTE estes ou dentro destas pastas): <ex.: gateway/internal/booking/** — proibido tocar em app/ ou arquivos de outro domínio; ou app/src/app/features/booking/** — proibido tocar em gateway/>
- Critérios de Aceite: <colar 3–5 critérios>

Regras de execução:
1. Se precisar de alteração fora da sua lista de arquivos permitidos (ex.: contrato OpenAPI, `gateway/go.mod` com pacote não listado, frontend cruzando para `gateway/` ou backend cruzando para `app/`), NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Backend reutiliza a auth JWT existente (`AuthMiddleware` em `gateway/internal/auth`, tokens em `gateway/internal/token`) e migrations SQL via `//go:embed`; frontend reutiliza o serviço de auth existente em `app/`. Não refaça login.
3. Comandos de teste focados durante o desenvolvimento (`cd gateway && go test ./internal/<dominio>/...` para Go; `cd app && npx ng test --include='...' --watch=false` para Angular). Não repita build completo ou E2E inteiro a cada edição.
4. No fim, rode UMA vez o comando de aceite exato (`cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` para Go; `cd app && npm run test:run` e `cd app && npm run build` para Angular) e informe o resultado real em 1 linha. Se faltar Postgres de teste e o comando Docker não estiver autorizado na issue, declare o que ficou não verificado — nunca invente passagem.
5. Proibido `git push`, merge em main ou commit em main. Deixe as alterações na worktree para o `qa-reviewer` e o humano.
