# Issue P1-01 — Não existe UI para o presidente promover `tesoureira` (baixas bloqueadas em banco limpo)

- **ID:** `P1-01`
- **Status:** Aberta (bloqueia fluxo financeiro em instalação/DB novo)
- **Severidade:** P1
- **Agente responsável:** `frontend-angular`
- **Origem:** Teste de integração real (harness `scripts/qa-integration.sh` + smoke HTTP + E2E Chromium) em 2026-12-30 — `UI_ROLE_MANAGEMENT_GAP` e E2E "Ausência de UI para o presidente definir tesoureira".

## Descrição

O criador de um racha entra como `presidente` (`gateway/internal/team/service.go`) e quem entra por convite entra como `membro`. O backend exige `role == 'tesoureira'` para dar baixa em mensalidades (`gateway/internal/fees/service.go`) e para gerar/baixar/estornar cobranças no Caixa (`gateway/internal/ledger/service.go`) — `presidente` recebe `403 FORBIDDEN_ROLE` (confirmado em HTTP real). Embora existam `PATCH /api/teams/{teamId}/members/{userId}/role` (funcionando: 200 para presidente, 403 para membro) e `TeamApiService.updateMemberRole` (`app/src/app/core/team/team-api.service.ts:52`), **nenhum componente chama esse método**. Numa base limpa (como após `docker compose down -v`), o racha fica sem tesoureira e sem como criar uma pela UI. A lote de escopo FUT-11..36 nunca definiu tela de gestão de papéis.

## Passos de reprodução

1. Em banco limpo, cadastrar usuário A pela UI e criar um racha mensal (A vira `presidente`).
2. Cadastrar usuário B e entrar no racha via `inviteCode` (B vira `membro`).
3. Como A, procurar na Home Racha ou Detalhe do racha qualquer seletor/botão de papel: não existe.
4. A tenta dar baixa de mensalidade: botão "Dar baixa" não aparece (`canSettleMonthly` exige `tesoureira`). Em Caixa, A não vê "Gerar rateio"/"Dar baixa" (`caixa.ts` exige `activeRole() === 'tesoureira'`).

## Comportamento atual

Ausência de controle de papel na UI; único contorno é chamar `PATCH .../members/{userId}/role` manualmente via curl/SQL. E2E precisou promover tesoureira via API por fora da UI para conseguir testar os demais fluxos financeiros.

## Comportamento esperado

`presidente` consegue promover/rebaixar um membro do racha para `tesoureira` (e `membro`) diretamente na lista de membros da Home Racha ou no Detalhe do racha, usando `TeamApiService.updateMemberRole`, com feedback visual de papel e refresh da lista. Regra mínima: não permitir remover/rebaixar o único `presidente` sem confirmação explícita de transferência (manter regra do backend).

## Critério de aceite sugerido

- Na lista de membros, `presidente` vê controle de papel (select ou menu com `presidente`, `tesoureira`, `membro`) e consegue promover membro a `tesoureira`; `membro` e `tesoureira` não veem esse controle de promoção (ou veem desabilitado conforme regra do backend — backend já restringe a `presidente`).
- Após promover, `GET /api/teams/{id}/members` reflete o novo papel sem reload manual da página.
- Spec Angular cobre chamada HTTP `PATCH` correta, RBAC visual e refresh; E2E/harness consegue promover tesoureira sem chamada HTTP manual externa.

## Prompt para o agente

Implementar UI de gestão de papel em `app/` para `presidente` promover/rebaixar membros usando `TeamApiService.updateMemberRole` (`team-api.service.ts:52`) na lista de membros de `rachas` ou em `racha-detail` (escolher ponto onde a lista já renderiza `role`, evitando duplicar buscas). Seguir `app/AGENTS.md` (Angular 22 zoneless, Signals, `FormField` se select com form — atenção NG8022 sem `name` manual). Adicionar testes `.spec.ts` com `HttpTestingController` para PATCH `{role}` 200 e 403 e visibilidade por papel. Rodar `cd app && npm run test:run && npm run build` e `./scripts/qa-integration.sh --project futebas-qa-p1-01` para validar contra gateway real.

---

## Execução aprovada (PO 2026-12-30)

Esta issue é o registro de evidência/origem. **Não executar o prompt antigo acima**: a correção e as decisões de produto finais estão especificadas nos arquivos executáveis (com Escopo, Arquivos permitidos, Critérios de Aceite e Prompt do agente):

- `docs/arch/issues/corr1-fe-ui-promover-tesoureira.md`
- `docs/arch/issues/corr1-go-caixa-rbac-e-saldo-ledger.md`
