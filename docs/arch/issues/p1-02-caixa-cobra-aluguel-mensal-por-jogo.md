# Issue P1-02 — Caixa cobra o aluguel MENSAL cheio por cada jogo gerado via `ensure-next` (cobrança em dobro no mensal)

- **ID:** `P1-02`
- **Status:** Aberta (risco financeiro direto de cobrança duplicada)
- **Severidade:** P1
- **Agente responsável:** `go-developer` (com ajuste pontual `frontend-angular` no filtro de jogos do Caixa)
- **Origem:** Sonda HTTP real em 2026-12-30 (`/tmp/caixa-sexta-probe.json`) + check `B2_ENSURE_NEXT_RENT_IS_MONTHLY_AMOUNT` do harness de integração.

## Descrição

Erro de definição de escopo somado a implementação desprotegida: no racha `mensal`, `teams.rent_amount_cents` passou a significar o **valor cheio do mês** (A1), mas `ensureGameDateTx` (`gateway/internal/booking/schedule_repo.go:80-95`) continua copiando `sched.RentAmountCents` (esse valor mensal) para `game_sessions.rent_amount_cents` de CADA jogo semanal. Além disso, a aba Caixa lista jogos com `GET /api/teams/{teamId}/games` **sem `upcoming=true`** (`app/src/app/features/caixa/caixa-api.service.ts`) e seleciona `games[0]` (`app/src/app/features/caixa/caixa.ts:217-225`), que pode ser o primeiro jogo gerado pelo `ensure-next`. Ao tesoureira clicar em "Gerar rateio" no Caixa, `GenerateCharges` divide `game_sessions.rent_amount_cents` entre os confirmados — cobrando o aluguel mensal inteiro de novo, por jogo, em cima da mensalidade já rateada.

## Passos de reprodução

1. Criar racha `mensal` com `rentAmountCents = 80000` (R$ 800,00 mensal).
2. Promover usuário B a `tesoureira` e chamar `POST /api/teams/{id}/games/ensure-next` → cada `game` vem com `rentAmountCents: 80000`.
3. Confirmar presença de 3 pessoas no jogo (`POST .../games/{gid}/rsvp` `{"status":"confirmed"}`) → 200 e `listClosed=false`.
4. Como tesoureira, chamar `POST .../games/{gid}/charges` (o mesmo botão "Gerar rateio" do Caixa).

## Comportamento atual

Retorna `200` com `chargeRentAmountCents: 80000` e cobranças individuais `[26667, 26667, 26666]` (soma R$ 800,00) para UM único jogo da semana, sem nenhum bloqueio para `paymentFrequency == 'mensal'`. Em racha mensal que já paga mensalidade, essas cobranças por jogo não deveriam ser geradas pelo valor mensal.

## Comportamento esperado

- Racha `mensal` NÃO gera cobrança por jogo a partir do valor mensal `rent_amount_cents` (ou bloqueia `GenerateCharges` para `mensal` com erro de domínio claro, ou `game_sessions` criadas pelo `ensure-next` do mensal têm aluguel por jogo próprio/zero e o Caixa direciona a mensalidade mensal para a seção correta).
- Decisão de produto a confirmar com Tech Lead/usuário: no mensal, o rateio financeiro da Home Racha é exclusivamente `monthly-fees`; então `GenerateCharges` (ledger legado) deve recusar `mensal` (`422`/`409` orientando usar mensalidade) ou exigir `rent_amount_cents` por jogo separado e nunca reutilizar o valor mensal.
- No Caixa frontend, listar apenas jogos futuros (`upcoming=true`) quando a aba for de cobrança de jogo, sem selecionar silenciosamente jogo passado mais antigo (`caixa.ts:220`).

## Critério de aceite sugerido

- Teste SQL/handler provando que para `paymentFrequency='mensal'` não é possível gerar `charges` no valor do aluguel mensal por acidente (conforme decisão tomada e registrada em OpenAPI).
- Para `diaria`, `GenerateCharges` continua dividindo `rentAmountCents` do jogo entre RSVP confirmados normalmente (testes existentes verdes).
- Caixa frontend usa `GET /games?upcoming=true` para o seletor padrão de próximo jogo (ou marca explicitamente jogos passados sem pré-selecionar o mais antigo).
- `openapi-slice1.yaml` atualizado se houver novo código de erro.

## Prompt para o agente

Corrigir a sobreposição do aluguel mensal com o rateio por jogo do Caixa sem quebrar rachas `diaria`: revisar `gateway/internal/booking/schedule_repo.go` (`EnsureGames`/`ensureGameDateTx` usando `sched.RentAmountCents`), `gateway/internal/ledger/service.go`/`repo.go` (`GenerateCharges`) e `app/src/app/features/caixa/{caixa-api.service.ts,caixa.ts}`. Antes de codar, confirmar com o humano/Tech Lead a regra escolhida: (A) `GenerateCharges` recusa racha `mensal` com erro de domínio claro + Caixa esconde orienta usar mensalidade, ou (B) separação de campo de aluguel por jogo vs valor mensal. Garantir testes Go SQL + spec Angular e rodar `./scripts/qa-integration.sh --project futebas-qa-p1-02`. Nunca apagar ledger existente; migrations não destrutivas.

---

## Execução aprovada (PO 2026-12-30)

Esta issue é o registro de evidência/origem. **Não executar o prompt antigo acima**: a correção e as decisões de produto finais estão especificadas nos arquivos executáveis (com Escopo, Arquivos permitidos, Critérios de Aceite e Prompt do agente):

- `docs/arch/issues/corr1-go-caixa-rbac-e-saldo-ledger.md`
- `docs/arch/issues/corr1-fe-caixa-filtro-e-aviso-mensal.md`
