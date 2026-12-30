# Issue P2-03 — Excluir e recriar externo com mesmo nickname deixa presença futura `declined` (entra no rateio mas não no RSVP)

- **ID:** `P2-03`
- **Status:** Aberta (reproduzida em SQL e HTTP real)
- **Severidade:** P2
- **Agente responsável:** `go-developer`
- **Origem:** Smoke HTTP real do harness (`EXTERNAL_RECREATE_RSVP_STAYS_DECLINED`) em 2026-12-30.

## Descrição

Ao remover externo, `DeleteExternal` marca seus RSVPs futuros como `declined` mantendo `external_participant_id = ext_old` (`gateway/internal/team/externals_repo.go:146-150`). Ao recriar externo com o mesmo nickname (`ext_new`), `EnsureExternalRSVP` (`externals_repo.go:16-51`) tenta dois `UPDATE`s que filtram `(external_participant_id IS NULL OR external_participant_id = $1)` — não batem na linha órfã vinculada a `ext_old` — e depois faz `INSERT ... ON CONFLICT DO NOTHING` que colide no índice único `(game_id, lower(guest_name))` de `002_mvp_slice.sql:47-48` e é engolido silenciosamente. Resultado: o externo novo está `active=true` e conta no divisor do rateio mensal (A1) e no divisor do diário estimado, mas não está confirmado nos jogos. Em `diaria`, `ensure-next` nem chega a rodar a reconciliação de `booking` (`schedule_service.go:22-24` retorna cedo).

## Passos de reprodução

1. Criar racha mensal, gerar próximos jogos (`ensure-next`) e criar externo "Zé".
2. Verificar que linha em `game_rsvps` fica `confirmed` e vinculada a `ext_old`.
3. `DELETE /api/teams/{teamId}/externals/{ext_old}` → 204 (linha vira `declined` com `external_participant_id=ext_old`).
4. `POST /api/teams/{teamId}/externals` `{nickname: "Zé"}` → 201 com novo `ext_new`.
5. Conferir `GET .../games/{gameId}` (`confirmed`) e SQL em `game_rsvps`.

## Comportamento atual

Evidência real: após recriar com 201, `game_rsvps` continua `status='declined'` e `external_participant_id` igual ao ID antigo; `inConfirmedAfterRecreate: false` e `newExtHasConfirmedRsvp: false`.

## Comportamento esperado

Ao criar externo ativo com nickname de linha `declined` pré-existente naquele jogo futuro, o sistema deve re-vincular/adotar a linha para o novo `external_participant_id` (respeitando regra de convidado ad-hoc de mesmo nome: definir precedência explícita) e marcar `status='confirmed'` em presenças futuras automáticas do externo — de forma consistente em mensal e diário, sem duplicar linha em `game_rsvps`.

## Critério de aceite sugerido

- SQL de re-link em `EnsureExternalRSVP` trata linhas com mesmo `(game_id, lower(guest_name))` vinculadas a externo removido (`external_participant_id` de externo inativo) ou libera/atualiza a linha para o novo externo sem estourar o índice único `game_rsvps_game_guest_lower_idx`.
- Teste SQL cobrindo remover → recriar mesmo nickname (e também nickname com caixa diferente) garantindo 1 linha por jogo, `confirmed`, `external_participant_id` do novo externo, e sem efeito retroativo em jogos passados.
- Teste específico também para `diaria` (onde `ensure-next` não executa `EnsureGames`).
- `go test -p 1 ./... -count=1` com `TEST_DATABASE_URL` verde.

## Prompt para o agente

Corrigir `EnsureExternalRSVP` e helpers SQL em `gateway/internal/team/externals_repo.go` para tratar colisão de nickname com linha antiga `declined` de externo removido, garantindo re-vínculo idempotente ao novo `external_participant_id` dentro da transação de `CreateExternal`. Verificar também interação com `booking/schedule_repo.go` (`ensureExternalRSVPsTx`) para mensal e diaria e não sobrescrever convidada avulsa de pessoa real sem regra clara (documentar precedência no código/teste). Criar testes SQL reais e rodar `cd gateway && go vet ./... && TEST_DATABASE_URL=... go test -p 1 ./... -count=1`.

---

## Execução aprovada (PO 2026-12-30)

Esta issue é o registro de evidência/origem. **Não executar o prompt antigo acima**: a correção e as decisões de produto finais estão especificadas nos arquivos executáveis (com Escopo, Arquivos permitidos, Critérios de Aceite e Prompt do agente):

- `docs/arch/issues/corr2-go-externos-delete-e-recreate-rsvp.md`
