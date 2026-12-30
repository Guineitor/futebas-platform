# Issue P3-09 — Cadastro por e-mail ignora o campo `name` e grava o prefixo do e-mail como nome do usuário

- **ID:** `P3-09`
- **Status:** Aberta (reproduzida em HTTP direto, proxy Angular e navegador)
- **Severidade:** P3
- **Agente responsável:** `go-developer`
- **Origem:** Smoke HTTP e E2E Chromium do harness (`AUTH_REGISTER_NAME` + check E2E C2 de nome exibido) em 2026-12-30.

## Descrição

A tela de login/cadastro Angular coleta o nome da pessoa e envia `{email, password, name}` em `POST /auth/email/register` (`app/src/app/core/auth/auth.service.ts:37-39`, `app/src/app/features/login/login.ts`). Porém o handler Go decodifica apenas `email` e `password` (`gateway/internal/auth/handler.go:132-135`) e o serviço grava `name = strings.Split(email, "@")[0]` (`gateway/internal/auth/service.go:217`). O OpenAPI `CreateRegister` (`docs/arch/openapi-slice1.yaml:40-43`) lista apenas `email, password` — divergência de contrato entre tela e backend. O nome errado se propaga para listas de membros, rateio mensal, RSVP e tarefas.

## Passos de reprodução

1. Na UI de cadastro, preencher Nome = `"Guilherme Teste"`, e-mail e senha válidos e submeter.
2. Ou chamar `POST /auth/email/register` com `{"email":"qa.teste@example.com","password":"SenhaForte123!","name":"Guilherme Teste"}`.

## Comportamento atual

HTTP 200 com `user.name = "qa.teste"` (prefixo do e-mail). Na Home Racha, linha do presidente aparece como `qa.teste ...` em vez de `Guilherme Teste` (confirmado em browser headless com screenshot).

## Comportamento esperado

`POST /auth/email/register` aceita e persiste `name` (trimado, tamanho mínimo 1–2 e máximo razoável ex.: 80 chars, com fallback para prefixo do e-mail apenas se omitido/vazio para compatibilidade com OpenAPI/clientes antigos) e OpenAPI `CreateRegister` documenta `name` opcional com sua validação.

## Critério de aceite sugerido

- Registro com `name: "Guilherme Teste"` persiste e retorna `user.name == "Guilherme Teste"` e `GET /auth/me` / `GET /api/teams/{id}/members` retornam o mesmo nome.
- Registro sem `name` (compatibilidade) continua funcionando com fallback definido.
- OpenAPI `CreateRegister` inclui `name` (`maxLength: 80`) e testes Go + smoke real verificam o campo.

## Prompt para o agente

Ajustar decode de `name` em `gateway/internal/auth/handler.go` (registro por e-mail), repassar e validar no `service.go` (trim, exigir não-vazio se fornecido ou aplicar fallback, limite de tamanho consistente com coluna `users.name` — verificar `migrations/001_init.sql`) e atualizar `CreateRegister` em `docs/arch/openapi-slice1.yaml`. Manter compatibilidade com chamadas sem `name` e não alterar auth Google/Apple. Rodar `go vet ./...`, `go test -p 1 ./... -count=1` com Postgres e smoke HTTP real validando `user.name`.

---

## Execução aprovada (PO 2026-12-30)

Esta issue é o registro de evidência/origem. **Não executar o prompt antigo acima**: a correção e as decisões de produto finais estão especificadas nos arquivos executáveis (com Escopo, Arquivos permitidos, Critérios de Aceite e Prompt do agente):

- `docs/arch/issues/corr3-go-registro-campo-name.md`
