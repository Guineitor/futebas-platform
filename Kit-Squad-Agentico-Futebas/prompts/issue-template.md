# Template de Prompt para Sessão de Execução (1 issue por sessão/worktree)

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-XX-nome` (abre worktree isolada).
> Escolha `/model` = K3.2 Flash e `/effort` = `high` (padrão para código) ou `low` (só para markup/texto simples em sessão própria).
> Para rodar o papel já carregado automaticamente, abra com `kimi -w fut-XX-nome --agent go-developer` (backend) ou `kimi -w fut-XX-nome --agent frontend-angular` (frontend). Não mude modelo nem effort no meio da sessão.

Implemente SOMENTE a issue FUT-XX abaixo.

Leia apenas: `AGENTS.md`, `docs/arch/openapi-slice1.yaml` (se mexer em API), os arquivos listados em "Arquivos permitidos" e testes do mesmo diretório. Não releia o cronograma inteiro nem varra o repo.

- Agente/papel desta sessão: `<go-developer | frontend-angular>` (escolha UM de acordo com a pasta da issue)
- Título: <título>
- Escopo: <colar bullets do BACKLOG>
- Fora de escopo: <colar bullets>
- Arquivos permitidos (pode criar/editar SOMENTE estes ou dentro destas pastas): <ex.: server/internal/booking/** — proibido tocar em src/ ou arquivos de outro domínio>
- Critérios de Aceite: <colar 3–5 critérios>

Regras de execução:
1. Se precisar de alteração fora da sua lista de arquivos permitidos (ex.: contrato OpenAPI, `go.mod` com pacote não listado, frontend cruzando para `server/` ou backend cruzando para `src/`), NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Comandos de teste focados durante o desenvolvimento (`cd server && go test ./internal/<dominio>/...` para Go; `npx ng test --include='...' --watch=false` para Angular). Não repita build completo ou E2E inteiro a cada edição.
3. No fim, rode UMA vez o comando de aceite exato (`cd server && go vet ./... && go test ./...` e `go build ./...` para Go; `npm run test:run` e `npm run build` para Angular) e informe o resultado real em 1 linha. Se faltar Postgres de teste e o comando Docker não estiver autorizado na issue, declare o que ficou não verificado — nunca invente passagem.
4. Proibido `git push`, merge em main ou commit em main. Deixe as alterações na worktree para o `qa-reviewer` e o humano.
