# Issue P3-10 — `AuthService.refresh()` apaga a sessão em falha transitória de rede/502 (não só em refresh inválido)

- **ID:** `P3-10`
- **Status:** Aberta (evidência estática direta em código; reprodução HTTP controlada pendente na implementação)
- **Severidade:** P3
- **Agente responsável:** `frontend-angular`
- **Origem:** Auditoria cruzada de integração em 2026-12-30 (leitura direta de código, não reproduzido no E2E desta rodada — declarado explicitamente sem alegar execução).

## Descrição

Em `app/src/app/core/auth/auth.service.ts:86-89`, o `.catch` de `refresh()` chama `this.clearSession()` incondicionalmente para qualquer rejeição do POST `/auth/refresh`. Além disso, `restoreSession()` chama `refresh()` no carregamento inicial da página. Se o gateway estiver reiniciando no Docker (502/503) ou cair a rede (status 0), um `refreshToken` de 7 dias ainda válido é apagado do storage e a usuária perde a sessão local, indo para login sem ter expirado.

## Passos de reprodução (a executar no teste da correção)

1. Autenticar e manter `accessToken` expirado (ou recarregar com `refreshToken` válido em `localStorage`).
2. Fazer `POST /auth/refresh` responder `502 Bad Gateway` (ou erro de rede status `0` via `HttpTestingController.error(...)`).
3. Observar se os tokens continuam salvos e se a usuária é deslogada.

## Comportamento atual

`clearSession()` roda em qualquer erro HTTP do refresh (`auth.service.ts:86-89`), deslogando a usuária por indisponibilidade transitória.

## Comportamento esperado

Só limpar sessão (`clearSession()` / `expireSession()`) quando o servidor rejeitar explicitamente o refresh token com `401` (ou `400` de token inválido documentado). Em erro de rede (`status === 0`) ou `5xx`, preservar tokens salvos, propagar o erro para o interceptor/tela mostrar estado de erro temporário e permitir nova tentativa de refresh sem pedir novo login.

## Critério de aceite sugerido

- Spec com `HttpTestingController` testando: (a) 401 no refresh → sessão limpa; (b) 502 no refresh → tokens preservados; (c) `HttpErrorResponse` status 0 → tokens preservados.
- Interceptor continua com refresh single-flight e 1 retry apenas quando um novo accessToken foi de fato obtido.
- `cd app && npm run test:run && npm run build` verde.

## Prompt para o agente

Alterar tratamento de erro em `app/src/app/core/auth/auth.service.ts` (`refresh`) para distinguir `HttpErrorResponse.status === 401 || status === 400` (rejeição de credencial: limpar sessão) de erros transitórios `status === 0 || status >= 500` (preservar tokens). Conferir integração com `auth.interceptor.ts` para que retry em `/api` não ocorra sem token novo e o estado de sessão não fique inconsistente. Adicionar specs dedicados em `auth.service.spec.ts` e rodar `npm run test:run` e `npm run build`.

---

## Execução aprovada (PO 2026-12-30)

Esta issue é o registro de evidência/origem. **Não executar o prompt antigo acima**: a correção e as decisões de produto finais estão especificadas nos arquivos executáveis (com Escopo, Arquivos permitidos, Critérios de Aceite e Prompt do agente):

- `docs/arch/issues/corr3-fe-refresh-erro-rede-5xx.md`
