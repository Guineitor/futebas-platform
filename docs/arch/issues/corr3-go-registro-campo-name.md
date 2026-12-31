# Issue CORR3-GO — Registro por e-mail persiste e devolve `name` enviado no formulário

- **ID:** `CORR3-GO` (executa `P3-09`)
- **Status:** Concluída (mergeada na `main` em 2026-12-31)
- **Severidade:** P3
- **Agente responsável:** `go-developer`
- **Origem:** `docs/arch/issues/p3-09-registro-ignora-campo-name.md` (reproduzido em HTTP direto, proxy Angular e navegador real: UI envia `"name": "Guilherme Teste"`, backend salva prefixo do e-mail).

## História
Como pessoa se cadastrando no Futebas, quero que o nome que digitei no formulário de cadastro seja salvo e exibido no meu perfil e nas listas de membros, em vez do prefixo do meu e-mail.

## Escopo
1. `gateway/internal/auth/handler.go` (~linha 132): incluir `Name` no struct de request de registro por e-mail (`Name *string `json:"name"`` ou `string`, conforme estilo dos campos existentes — ponteiro distingue ausente de string vazia, mas `string` com `TrimSpace` também satisfaz). Passar `Name` para o service.
2. `gateway/internal/auth/service.go` (~linha 217 onde `Register`/método de registro faz `strings.Split(email, "@")[0]`): usar `strings.TrimSpace(in.Name)` quando informado e não vazio; validar comprimento entre **2 e 80 caracteres** (runas, `utf8.RuneCountInString`, coerente com validações de nome do projeto — se `team` ou outro pacote usa limites diferentes para nickname de externo, aqui é nome de usuário 2..80 conforme contrato desta issue). Nome inválido (ex.: 1 caractere ou >80 após trim) retorna erro de validação de registro (mesmo status/code que o handler já usa para validação de input de registro, ex.: 400/422 `VALIDATION_ERROR` — manter consistência interna de `auth`). Quando `name` omitido ou vazio só com espaços, manter fallback atual (`strings.Split(email, "@")[0]`) para compatibilidade com chamadas legadas que só enviam e-mail/senha.
3. Verificar se o método de `CreateUser`/insert em `users` já recebe `name` (usuários OAuth ou seed usam nome — conferir `service.go`/interface de repositório em `auth`); garantir que o `name` calculado vai para a coluna `users.name` e é o valor devolvido em `user.name` da resposta de registro (e no `GET /auth/me` subsequente se existir).
4. `docs/arch/openapi-slice1.yaml`: no schema/bloco de request do endpoint de registro por e-mail (`CreateRegister` ou `/auth/email/register`), adicionar propriedade `name` (`type: string`, `minLength: 2`, `maxLength: 80`, descrição clara: opcional, aparada (trim), fallback prefixo do e-mail quando omitida/vazia; **não** adicionar a `required` para não quebrar contrato de clientes legados — a UI já envia `name`).
5. Testes em `gateway/internal/auth/handler_test.go` (e testes SQL/service de `auth` se houver) cobrindo: registro com `"name": "  Guilherme Teste  "` salva/retorna `"Guilherme Teste"`; registro sem `name` retorna prefixo do e-mail (fallback); `name` com 1 caractere e com 81 caracteres retorna erro de validação e não cria usuário duplicado. Se houver teste SQL em `auth` sem Postgres configurado nos helpers existentes, siga o padrão de banco de teste já usado nos testes de `auth` (`TEST_DATABASE_URL`) — não invente mocks de SQL se não existirem.

## Fora de escopo
- Qualquer outra rota de auth (login, refresh, OAuth), `gateway/internal/team/**`, `app/**`, `scripts/**`.

## Arquivos permitidos (pode criar/editar SOMENTE estes)
- `gateway/internal/auth/handler.go`
- `gateway/internal/auth/service.go`
- `gateway/internal/auth/*_test.go` (apenas testes de registro/name)
- `docs/arch/openapi-slice1.yaml` (apenas request schema/propriedades do endpoint de registro por e-mail)

## Critérios de Aceite
1. `POST /api/auth/email/register` com `{"email":"...","password":"...","name":"  Guilherme Teste  "}` retorna sucesso e `user.name == "Guilherme Teste"` (trim aplicado), persistido em `users.name`. Chamada HTTP real comprovada além de testes.
2. Registro sem `name` (ou `name` vazio/espaços) continua funcionando com fallback do prefixo do e-mail; `name` com 1 char ou 81+ chars após trim retorna 400/422 de validação conforme padrão do handler e não persiste o usuário.
3. OpenAPI inclui `name` em `CreateRegister`/schema de registro com min/maxLength e descrição do fallback; YAML válido.
4. `go vet`, `go build` e `go test -p 1 ./... -count=1` passam com Postgres real e sem novos SKIP em testes SQL.

## Prompt para o agente
```text
Implemente SOMENTE a issue CORR3-GO descrita em docs/arch/issues/corr3-go-registro-campo-name.md (leia este arquivo primeiro).
Leia apenas: o arquivo da issue, gateway/go.mod, arquivos de gateway/internal/auth/ e o trecho de docs/arch/openapi-slice1.yaml do registro (grep "register" ou "CreateRegister" -n). Não varra o repo nem edite outros pacotes.

Agente/papel: go-developer. Regras: Go 1.27, sem mudar contrato de resposta fora do name já existente em user, validação de name trim 2..80 runas quando não vazio (erro de validação no mesmo padrão status/code já usado pelo handler de registro para email/senha inválidos), fallback strings.Split(email,"@")[0] quando name ausente/vazio após trim. OpenAPI: adicionar name como propriedade OPCIONAL (fora da lista required), minLength 2, maxLength 80, com descrição do trim e fallback.

Postgres de teste real (obrigatório para go test completo sem SKIP):
- docker run -d --name futebas-qa-pg-corr3go -e POSTGRES_USER=futebas -e POSTGRES_PASSWORD=futebas -e POSTGRES_DB=futebas_qa -p 127.0.0.1::5432 postgres:16-alpine (aguarde pg_isready; porta via docker port futebas-qa-pg-corr3go 5432). TEST_DATABASE_URL="postgres://futebas:futebas@127.0.0.1:<porta>/futebas_qa?sslmode=disable".
- Durante dev: cd gateway && TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -p 1 ./internal/auth/... -count=1.
- Validação HTTP real local: suba binário compilado contra esse banco descartável em porta livre (ex.: 18093) e faça curl real POST /api/auth/email/register (ou caminho real sem /api — confira main.go/rotas; usar o caminho registrado no mux com /api se for o padrão do servidor, verificar em handler/main.go) enviando name com espaços e conferindo user.name na resposta e no SELECT em users.name via psql/psql docker. Mate o processo local ao final.
- Aceite final UMA vez: cd gateway && gofmt -l internal (vazio) && go vet ./... && go build ./... && TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -p 1 ./... -count=1 (confira 0 FAIL e 0 SKIP de testes SQL). Remova container docker rm -f futebas-qa-pg-corr3go. Nunca toque em containers futebas-new-app-* nem portas 4200/8080/5432. Valide YAML do OpenAPI.
- PROIBIDO git commit/push/merge ou editar fora da lista. Deixe alterações na worktree. Responda com resumo, arquivos e resultados reais (PASS/FAIL/SKIP).
```
