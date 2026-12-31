# Issue CORR3-FE — `AuthService.refresh()` só limpa sessão quando refresh é inválido (401/400), preservando em erro de rede/5xx

- **ID:** `CORR3-FE` (executa `P3-10`)
- **Status:** Concluída (mergeada na `main` em 2026-12-31)
- **Severidade:** P3 (perda de sessão válida de 7 dias em instabilidade/restart do gateway)
- **Agente responsável:** `frontend-angular`
- **Origem:** `docs/arch/issues/p3-10-refresh-limpa-sessao-em-erro-de-rede.md` — evidência **estática** por leitura (`app/src/app/core/auth/auth.service.ts:86-89` chama `clearSession()` em qualquer erro). Exige prova por teste unitário nesta correção.

## História
Como usuário logado com refresh token válido (7 dias), quero continuar com minha sessão quando o servidor reinicia ou há falha de rede momentânea, sendo deslogado apenas se a sessão/refresh token realmente estiver inválido ou expirado.

## Escopo
1. Em `app/src/app/core/auth/auth.service.ts` (método `refresh()`, ~linhas 86-89 — ler o trecho real antes de editar, pois pode ser Promise ou Observable interno):
   - No tratamento de erro do `/auth/refresh`, chamar `clearSession()` **SOMENTE** quando o erro for HTTP de sessão inválida: `err.status === 401` (ou `400` se o backend retornar 400 para refresh inválido/ausente — manter `401` e `400` conforme contrato de refresh do projeto; não limpar em `403` genérico sem código de token inválido a não ser que o backend use `403` para refresh inválido — confira `gateway/internal/auth` ou interceptor só para leitura se necessário, mas **regra principal**: limpa em `401`, nunca limpa em `status === 0`, `502`, `503`, `500` ou timeout).
   - Em falha de rede (`status === 0`), gateway indisponível (`502`/`503`/`504`) ou erro de servidor (`5xx`): **propagar/rejeitar o erro sem chamar `clearSession()`**, preservando access token e refresh token no storage. O interceptor (`auth.interceptor.ts`) já decide como tratar falha de refresh nas requisições — não alterar o comportamento de logout explícito do usuário nem o single-flight de refresh existente.
2. Manter tipos estritos e estilo do serviço (sem `any`). Se usar tratamento por `HttpErrorResponse`, importar/usar tipo já existente em `auth.service.ts`.

## Fora de escopo
- Mudar duração de tokens, rotação de refresh, interceptor (`auth.interceptor.ts` não editar), gate de login (`app.html`), qualquer backend.

## Arquivos permitidos (pode criar/editar SOMENTE estes)
- `app/src/app/core/auth/auth.service.ts`
- `app/src/app/core/auth/auth.service.spec.ts`
- `app/src/app/core/auth/auth.interceptor.spec.ts` (SOMENTE se algum spec existente de lá testasse e esperasse `clearSession()` em 5xx/status 0 do refresh — ajustar essa expectativa para a nova regra aprovada, mantendo o teste verificando que tokens NÃO são apagados)

Leitura permitida (não editar): `app/src/app/core/auth/auth.interceptor.ts`, `auth.model.ts`, e trecho de handler de refresh em `gateway/internal/auth/handler.go` apenas para confirmar status retornado quando refresh token é inválido.

## Critérios de Aceite
1. Testes com `HttpTestingController` provando: `/auth/refresh` respondendo **401** (e 400 se esse for status de refresh inválido confirmado no backend) → sessão limpa (tokens removidos de localStorage/sessionStorage conforme helper `clearSession` existente).
2. `/auth/refresh` respondendo **status 0** (simulado com `req.error(new ProgressEvent('NetworkError'))` no `HttpTestingController`), **502** e **503** → `refresh()` rejeita/falha e tokens originais **permanecem intactos** no storage (sessão NÃO limpa).
3. Single-flight de refresh simultâneo (se já testado no spec) continua funcionando; refresh válido 200 continua salvando novos tokens e `expiresIn=3600`.
4. `cd app && npm run test:run` e `cd app && npm run build` passam de verdade.

## Prompt para o agente
```text
Implemente SOMENTE a issue CORR3-FE descrita em docs/arch/issues/corr3-fe-refresh-erro-rede-5xx.md (leia este arquivo primeiro e leia app/AGENTS.md + README.md do app conforme manda app/AGENTS.md).
Leia apenas: issue, app/AGENTS.md, arquivos de app/src/app/core/auth/ (auth.service.ts, auth.service.spec.ts, auth.model.ts, auth.interceptor.ts e auth.interceptor.spec.ts só para leitura; edite apenas os permitidos listados na issue). Pode ler trecho de refresh em gateway/internal/auth/handler.go só para confirmar status de refresh inválido. Não varra o repo.

Agente/papel: frontend-angular (Angular 22 zoneless, @Service()/inject() conforme padrão já existente no auth.service.ts — não reescrever estrutura do serviço).
Regra central: no catch/onError de /auth/refresh dentro de refresh(), chamar clearSession() SOMENTE para status 401 (e 400 somente se o backend de fato retornar 400 para refresh token inválido — confira handler/service de auth; se backend usar só 401, use só 401 para não deslogar em erro de request malformado acidental). Para status 0 (network error / CORS), 500, 502, 503, 504 e timeout: NÃO chamar clearSession() e repassar a falha para quem chamou, mantendo accessToken/refreshToken intactos. Não quebrar single-flight nem rotação de token nem logout explícito do usuário.
Testes obrigatórios no auth.service.spec.ts com HttpTestingController: 401 limpa tokens; status 0 via req.error(new ProgressEvent('NetworkError')) preserva tokens; 502 preserva; 503 preserva. Ajuste teste antigo que esperava clearSession em erro genérico (troque-o para esperar clearSession apenas em 401 e adicione preservação nos demais status — não remova testes). Se auth.interceptor.spec.ts tiver caso esperando limpeza em 5xx do refresh, atualize-o dentro do permitido para esperar preservação de sessão quando a falha for 5xx/rede.

Execução: node 22 disponível, sem npm install. Focado durante dev (ex.: cd app && npx ng test --include='src/app/core/auth/*.spec.ts' --watch=false ou fallback npm run test:run). No fim UMA vez: cd app && npm run test:run && npm run build. Informe resultado real.
PROIBIDO git commit/push/merge ou editar fora da lista. Deixar alterações na worktree. Responda com arquivos alterados, regra de status confirmada no backend e resultados reais.
```
