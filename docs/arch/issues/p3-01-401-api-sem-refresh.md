# Issue P3-01 — 401 em `/api/**` cai em erro genérico sem tentar refresh de token

> **Formato:** issue individual de bug/melhoria de severidade P3 criada a partir de achados reais de pareceres `qa-reviewer` de sessões anteriores, validada contra `main` (`87c14c6`) em 2026-12-29. Sem `.github/ISSUE_TEMPLATE` no projeto e sem GitHub CLI instalado — arquivo individual no padrão de `docs/arch/issues/`.
> **Status de execução:** Correção incluída integralmente no escopo de FUT-23 (C2 frontend). Não executar em paralelo nem repetir em worktree separada depois que FUT-23 mergear.

- **ID:** `P3-01`
- **Severidade:** P3 (não bloqueia merge — edge case de UX de sessão; impacto real já endereçado pela evolução de auth do C2)
- **Agente responsável:** `frontend-angular`
- **Absorvida por:** FUT-23 (esta correção JÁ está nos critérios/escopo daquela história no BACKLOG — ver `docs/mvp/BACKLOG.md`)
- **Origem (evidência em log):** Parecer de `qa-reviewer` (`agent-0`) na revisão da FUT-02, sessão Kimi `session_cbe1da84-3869-4132-8471-5326b02372df` em `2026-12-28 10:25:27` (logs `agents/agent-0/wire.jsonl`, `agents/main/tasks/agent-g1fy6gp4/output.log`). Texto original do parecer: `[P3] 401 sem refresh em /api — app/src/app/core/team/team-api.service.ts:22-25: token expirado gera 401 e cai direto na mensagem de erro genérica sem tentar auth.refresh(). Correção: capturar 401 no serviço, chamar this.auth.refresh() e repetir a requisição uma vez.`

## Descrição

As chamadas HTTP de domínio para `/api/**` recebem 401 quando o access token JWT expira, mas o `authInterceptor` atual só trata URLs `/auth/` não-públicas (`isProtectedAuthRoute`), retornando `next(req)` direto para `/api/...`. Os services anexam o Bearer manualmente lido de `getAccessToken()` e não tratam 401. Com isso o usuário permanece no shell autenticado vendo mensagem genérica de erro de carregamento em vez de ter o token renovado automaticamente.

## Passos de reprodução

1. Autenticar no app (ou configurar tokens de teste com `accessToken` expirado/inválido e `refreshToken` válido em `STORAGE_KEYS.authTokens`).
2. Abrir uma tela que chama `/api/...` (ex.: Home → aba Racha, que chama `GET /api/teams` e `GET /api/teams/{id}/...`).
3. Observar a sequência de requisições HTTP: ocorre `GET /api/...` com Bearer expirado → API responde `401 UNAUTHORIZED` (`"Sessão inválida ou expirada."`).
4. Verificar se o cliente chama `POST /auth/refresh`: hoje NÃO chama — a feature mostra seu estado de erro genérico (`Não foi possível carregar...`) mesmo tendo refresh token válido.

## Comportamento atual (verificado no código)

`app/src/app/core/auth/auth.interceptor.ts:18-21` define `isProtectedAuthRoute = path.startsWith('/auth/') && ...` e faz `if (!isProtectedAuthRoute) return next(req);`. `app/src/app/core/team/team-api.service.ts:22-25` só monta `Authorization: Bearer ${auth.getAccessToken()}` manualmente sem tratar 401.

## Comportamento esperado

Requisições `/api/**` passam pelo tratamento centralizado do interceptor: anexam/atualizam `Authorization: Bearer`, e em `401` (não repetida ainda) acionam `AuthService.refresh()` single-flight e repetem a requisição original 1 vez com o novo token. Só limpam a sessão e voltam ao `<app-login/>` (com aviso de sessão expirada, conforme C2) se o refresh falhar ou a repetição continuar 401.

## Critérios de aceite da correção

- `GET`/`POST` para `/api/...` passam pelo interceptor com Bearer atualizado e `401` dispara 1 refresh compartilhado + 1 retry com novo header (teste com `HttpTestingController` comprovando ausência do 401 final e presença de `POST /auth/refresh`).
- Falha no `POST /auth/refresh` (`401`) limpa a sessão local e não repete a request original em loop; comportamento do botão de logout voluntário preservado.
- Testes em `app/src/app/core/auth/**` passam com `cd app && npm run test:run` e `cd app && npm run build`.

- Arquivos permitidos: `app/src/app/core/auth/auth.interceptor.ts`, `app/src/app/core/auth/auth.service.ts` (se necessário para limpeza/signal de sessão expirada), specs dentro de `app/src/app/core/auth/`
- Comando de teste: `cd app && npm run test:run && cd app && npm run build`

## Prompt para o agente de IA

> **AVISO DE NÃO DUPLICIDADE:** esta P3 já é executada dentro de **FUT-23**. Para aplicar a correção oficial, use o prompt da própria FUT-23 (`fut-23-interceptor-api-expiracao`). O prompt abaixo serve SOMENTE se você quiser executar esta P3 **isoladamente ANTES de abrir FUT-23** (worktree própria da `main` anterior a FUT-23, nunca em paralelo com ela); se FUT-23 já estiver mergeada, não gere diff artificial — apenas valide com os testes e reporte já corrigida.

```text
Use em sessão NOVA: kimi -w p3-01-401-api-refresh --agent frontend-angular
Modelo: K3.2 Flash, /effort high. Não chame subagentes. Proibido git push, merge ou commit em main.
Ambiente: Node 22.22.3+ (nvm use); crie symlink app/node_modules apontando para o node_modules do repo principal antes de rodar npm.
Implemente SOMENTE a correção P3-01 abaixo.
Leia apenas: `app/src/app/core/auth/auth.interceptor.ts`, `app/src/app/core/auth/auth.service.ts` (se necessário para limpeza/signal de sessão expirada), specs dentro de `app/src/app/core/auth/` (e testes do mesmo diretório), docs/mvp/BACKLOG.md (regras do Lote 5) e, para Angular, app/AGENTS.md. Não varra o repositório nem edite OpenAPI/gateway se for frontend (ou app/ se for backend).
Agente/papel: frontend-angular
Título: 401 em `/api/**` cai em erro genérico sem tentar refresh de token
Severidade: P3
Escopo desta correção: Corrigir especificamente o tratamento de `/api/` no `authInterceptor` (anexar Bearer quando existir token, tratar 401 com refresh single-flight + 1 retry usando contexto `RETRIED` e `setHeaders` sobrescrevendo Bearer manual antigo). Se `AuthService.refresh()` já limpa tokens ao falhar, garantir que a falha se propaga sem loop; se executar isolada fora do C2, NÃO implementar banner visual de login (isso é da FUT-23) — apenas limpar sessão como `refresh()` já faz e deixar o gate `<app-login/>` aparecer. Cobrir com specs em `core/auth/`.
Comportamento esperado: Requisições `/api/**` passam pelo tratamento centralizado do interceptor: anexam/atualizam `Authorization: Bearer`, e em `401` (não repetida ainda) acionam `AuthService.refresh()` single-flight e repetem a requisição original 1 vez com o novo token. Só limpam a sessão e voltam ao `<app-login/>` (com aviso de sessão expirada, conforme C2) se o refresh falhar ou a repetição continuar 401.
Critérios de aceite: `GET`/`POST` para `/api/...` passam pelo interceptor com Bearer atualizado e `401` dispara 1 refresh compartilhado + 1 retry com novo header (teste com `HttpTestingController` comprovando ausência do 401 final e presença de `POST /auth/refresh`). | Falha no `POST /auth/refresh` (`401`) limpa a sessão local e não repete a request original em loop; comportamento do botão de logout voluntário preservado. | Testes em `app/src/app/core/auth/**` passam com `cd app && npm run test:run` e `cd app && npm run build`.
Regras invioláveis: Angular 22 zoneless, padrão 2025, Signal Forms sem name/maxlength manual com [formField], zero any/ngModel/emoji/provideRouter, ícones Lucide literais, touch targets ≥44px, Vitest com provideHttpClientTesting e httpMock.verify().
Comando de aceite: cd app && npm run test:run && cd app && npm run build
Proibido editar arquivos fora da lista "Arquivos permitidos" — se precisar, pare e reporte bloqueio. Rode testes focados durante desenvolvimento e UMA vez o comando completo de aceite no fim, reportando resultado real em handoff ≤15 linhas (Status / Entregue testado / Não verificado / Arquivos / Testes e resultado / Bloqueio).
```
