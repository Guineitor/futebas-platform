# Relatório de Integração Full-Stack — Futebas QA

- Projeto Compose isolado: `futebas-qa-1798629791-174076`
- Execução (runId): `20261230-082311-174076`
- Duração total do harness: **191.0s**
- URLs QA (efêmeras): gateway `http://127.0.0.1:32791`, Angular `http://127.0.0.1:32792` (o stack do usuário nas portas padrão não foi tocado)
- Resultado de infraestrutura: **OK**
- Totais consolidados: **104 passed**, **12 bug_reproduced**, **0 failed**, **0 failed_infra**, **0 skipped** (total 116).
- Política de exit code: 0 quando stack subiu, todas as suítes rodaram e relatórios foram gravados (bugs não abortam); `--strict` retorna 1 se houver bugs.

## Resumo por suíte

| Suíte | Status | Passed | Bug reproduzido | Failed | Failed infra | Total |
|---|---|---:|---:|---:|---:|---:|
| smoke_gateway_direct | passed | 36 | 4 | 0 | 0 | 40 |
| smoke_angular_proxy | passed | 36 | 4 | 0 | 0 | 40 |
| migration_upgrade | passed | 3 | 0 | 0 | 0 | 3 |
| go_test | passed | 2 | 0 | 0 | 0 | 2 |
| e2e_browser | passed | 27 | 4 | 0 | 0 | 31 |

## Go tests com Postgres QA (`futebas_gotest_qa`)

- Comando: `go test -p 1 ./... -count=1 -v` (exit code `0`, duração 28.04s).
- Linhas `--- PASS`: 102 | `--- FAIL`: 0 | `--- SKIP`: 0.
- Prova de SQL não pulado: **True** (11 testes SQL representativos exigidos; ausentes: `[]`; pulados: `[]`).
- Pacotes `ok`: 10.

## Upgrade de schema pré-004 → 004

- Banco descartável `futebas_upgrade_test_1798629864_ca36c3` com SQL 001–003 real + dados legados; processo gateway separado subiu e reaplicou 004 no restart. Status: `passed` ({"total": 3, "passed": 3, "failed": 0}).

## Telemetria de browser (E2E)

- console.error inesperados: 0 (401 intencionais capturados separadamente: 4) | pageerror: 0 | HTTP >= 400 inesperados: 0 (401 esperados no teste de interceptor: 4).
- Script externo do Google Identity Services isolado com stub local no-op; testes de e-mail usam UI real. GSI fora de escopo.
- Para testar fluxos de tesoureira, uma 2ª conta foi promovida via `PATCH /api/teams/{id}/members/{userId}/role` pela API porque nenhum componente Angular chama `updateMemberRole` (contorno explícito, também reproduzido como lacuna de UI).

## Questões de escopo / decisões documentadas observadas (passaram conforme spec, mas exigem atenção de produto)

- **A1_MID_MONTH_SUM_DIVERGENCE_DOCUMENTED**: {"baseAfterAdd": 13333, "newExternalAmount": 13333, "oldRowsPreserved": true, "sumAfterAdd": 93333, "targetAfterAdd": 80000, "sumAfterRemove": 80000, "targetAfterRemove": 80000, "remainingCentsAfterAdd": 32000, "divergenceObserved": true} — A divergência de soma é consequência da decisão A3 (FUT-24): remainingCents usa meta - paidCents, não soma de PENDING. Marcado scope_question para revisão de produto.
- **A4_PAYMENT_TASK_UPSERT_OVERWRITES**: {"secondHttp": 200, "rowsForTargetAfterSecond": 1, "taskKeyNow": "outros", "noteNow": "Comprar água", "firstId": "6e78ef02-8426-4ff8-971a-322184edac86", "secondId": "41c531d0-6a22-4bb2-8566-5558d0ded05e"} — Confirma comportamento de upsert: sobrescreve histórico anterior sem estorno/alvo financeiro.
- **B2_ENSURE_NEXT_RENT_IS_MONTHLY_AMOUNT**: {"gameRentAmounts": [80000, 80000, 80000], "teamMonthlyRentCents": 80000} — Risco semântico documentado: Caixa/GenerateCharges usa rentAmountCents do jogo, então charge de jogo ensure-next cobra 80000 de cada vez se usado no Caixa legado.
- **B2_B3_CONFIRM_DATE_RBAC_AND_MONTHLY_ALLOWED**: {"presMonthly": 200, "member": 403, "memberCode": "FORBIDDEN_ROLE", "past": 400} — 
- **B5_AVULSO_DAILY_REJECTED_422**: {"createHttp": 422, "code": "AVULSO_ONLY_MONTHLY", "getListHttp": 200} — 

## Bugs reproduzidos e falhas detalhados

### [bug_reproduced] smoke_gateway_direct (gateway-direct) — AUTH_REGISTER_NAME: Registro deve preservar o nome enviado (bug backend usa prefixo do email)
- Categoria: `regressao` | História: `C2`
- Esperado: `{"name": "Guilherme Teste"}`
- Atual: `{"name": "qa.p.17986298546559f", "email": "qa.p.17986298546559f@example.com", "http": 200}`
- Evidência: `{"user": {"id": "f95e597f-30c5-4252-9c10-1e1b3c985a7c", "email": "qa.p.17986298546559f@example.com", "name": "qa.p.17986298546559f", "avatarUrl": "", "provider": "email"}, "requestName": "Guilherme Teste"}`
- Notas: gateway/internal/auth/service.go:217 define name = strings.Split(email, '@')[0], ignorando o campo name.

### [bug_reproduced] smoke_gateway_direct (gateway-direct) — UI_ROLE_MANAGEMENT_GAP: UI para presidente promover tesoureira (método HTTP existe sem chamador em componente)
- Categoria: `scope_question` | História: `A2`
- Esperado: `Algum componente Angular invocar updateMemberRole/endpoint PATCH de role para permitir promover tesoureira pela UI`
- Atual: `{"componentCallers": [], "teamApiServiceDefinition": "app/src/app/core/team/team-api.service.ts:52"}`
- Evidência: `{"grepScope": "app/src/app/**/*.ts (exceto *.spec.ts e team-api.service.ts)", "callers": []}`
- Notas: Sem tela de gestão de papéis, banco limpo não consegue tesoureira pela UI; testes de tesoureira usam PATCH via API (e E2E explicita o contorno).

### [bug_reproduced] smoke_gateway_direct (gateway-direct) — EXTERNAL_DELETE_ERASES_PAST_PENDING_FEE: Remover externo apaga mensalidade PENDING de mês passado (histórico)
- Categoria: `bug_candidato` | História: `A3/A1`
- Esperado: `Soft-delete remove PENDING futuro mas preserva PENDING de meses passados`
- Atual: `{"httpDelete": 204, "sqlPendingPastBefore": "1|12345", "sqlRowsPastAfter": "0|0", "inGetPastBefore": true, "inGetPastAfter": false}`
- Evidência: `{"sqlBefore": "1|12345", "sqlAfter": "0|0", "month": "2026-11-01", "repoCode": "externals_repo.go:152 DELETE ... WHERE team_id=$1 AND external_id=$2 AND status='PENDING' (sem filtro de reference_month); GET mês passado chama ensureMonthFees mas externo inativo não é recriado"}`
- Notas: Comentário de DeleteExternal diz 'ajusta presença e mensalidades futuras'; DELETE SQL apaga PENDING de todos os meses.

### [bug_reproduced] smoke_gateway_direct (gateway-direct) — EXTERNAL_RECREATE_RSVP_STAYS_DECLINED: Recriar externo com mesmo nickname deve confirmar presença futura (fica declined/vinculado ao antigo)
- Categoria: `bug_candidato` | História: `A3`
- Esperado: `{"httpRecreate": 201, "activeExternalConfirmedInGame": true, "newExtHasConfirmedRsvp": true}`
- Atual: `{"httpRecreate": 201, "httpDeleteOld": 204, "wasConfirmedBefore": true, "rsvpSqlAfterDelete": "declined|270f48b4-d3bb-4bec-808b-cac2c1680679", "rsvpSqlAfterRecreate": "declined|270f48b4-d3bb-4bec-808b-cac2c1680679", "inConfirmedAfterRecreate": false, "newExtHasConfirmedRsvp": false}`
- Evidência: `{"gameId": "aef77462-d00e-4794-a57f-173bc45bdd92", "oldExternalId": "270f48b4-d3bb-4bec-808b-cac2c1680679", "newExternalId": "3e18aa2a-c490-4086-9851-0abd57fe9a12", "sqlAllRows": "b8cf24a1-85e7-4e0d-9330-9827f4f1257f|declined|270f48b4-d3bb-4bec-808b-cac2c1680679"}`
- Notas: EnsureExternalRSVP do team não re-vincula linha com external_participant_id antigo; índice único por lower(guest_name) impede INSERT; só ensure-next posterior (booking) repara.

### [bug_reproduced] smoke_angular_proxy (angular-proxy) — AUTH_REGISTER_NAME: Registro deve preservar o nome enviado (bug backend usa prefixo do email)
- Categoria: `regressao` | História: `C2`
- Esperado: `{"name": "Guilherme Teste"}`
- Atual: `{"name": "qa.p.179862985803b34", "email": "qa.p.179862985803b34@example.com", "http": 200}`
- Evidência: `{"user": {"id": "64f36dd0-510c-4e01-8f0d-1a0b358f3bc5", "email": "qa.p.179862985803b34@example.com", "name": "qa.p.179862985803b34", "avatarUrl": "", "provider": "email"}, "requestName": "Guilherme Teste"}`
- Notas: gateway/internal/auth/service.go:217 define name = strings.Split(email, '@')[0], ignorando o campo name.

### [bug_reproduced] smoke_angular_proxy (angular-proxy) — UI_ROLE_MANAGEMENT_GAP: UI para presidente promover tesoureira (método HTTP existe sem chamador em componente)
- Categoria: `scope_question` | História: `A2`
- Esperado: `Algum componente Angular invocar updateMemberRole/endpoint PATCH de role para permitir promover tesoureira pela UI`
- Atual: `{"componentCallers": [], "teamApiServiceDefinition": "app/src/app/core/team/team-api.service.ts:52"}`
- Evidência: `{"grepScope": "app/src/app/**/*.ts (exceto *.spec.ts e team-api.service.ts)", "callers": []}`
- Notas: Sem tela de gestão de papéis, banco limpo não consegue tesoureira pela UI; testes de tesoureira usam PATCH via API (e E2E explicita o contorno).

### [bug_reproduced] smoke_angular_proxy (angular-proxy) — EXTERNAL_DELETE_ERASES_PAST_PENDING_FEE: Remover externo apaga mensalidade PENDING de mês passado (histórico)
- Categoria: `bug_candidato` | História: `A3/A1`
- Esperado: `Soft-delete remove PENDING futuro mas preserva PENDING de meses passados`
- Atual: `{"httpDelete": 204, "sqlPendingPastBefore": "1|12345", "sqlRowsPastAfter": "0|0", "inGetPastBefore": true, "inGetPastAfter": false}`
- Evidência: `{"sqlBefore": "1|12345", "sqlAfter": "0|0", "month": "2026-11-01", "repoCode": "externals_repo.go:152 DELETE ... WHERE team_id=$1 AND external_id=$2 AND status='PENDING' (sem filtro de reference_month); GET mês passado chama ensureMonthFees mas externo inativo não é recriado"}`
- Notas: Comentário de DeleteExternal diz 'ajusta presença e mensalidades futuras'; DELETE SQL apaga PENDING de todos os meses.

### [bug_reproduced] smoke_angular_proxy (angular-proxy) — EXTERNAL_RECREATE_RSVP_STAYS_DECLINED: Recriar externo com mesmo nickname deve confirmar presença futura (fica declined/vinculado ao antigo)
- Categoria: `bug_candidato` | História: `A3`
- Esperado: `{"httpRecreate": 201, "activeExternalConfirmedInGame": true, "newExtHasConfirmedRsvp": true}`
- Atual: `{"httpRecreate": 201, "httpDeleteOld": 204, "wasConfirmedBefore": true, "rsvpSqlAfterDelete": "declined|148f6678-ba7a-4bec-bd39-4284d31d3d1c", "rsvpSqlAfterRecreate": "declined|148f6678-ba7a-4bec-bd39-4284d31d3d1c", "inConfirmedAfterRecreate": false, "newExtHasConfirmedRsvp": false}`
- Evidência: `{"gameId": "1e9f8a9f-44d3-4e6c-9a0c-dfc151c6e52a", "oldExternalId": "148f6678-ba7a-4bec-bd39-4284d31d3d1c", "newExternalId": "985e609c-dbf0-4472-af02-31d027e38b45", "sqlAllRows": "0601be3e-091b-46d4-965f-529c013c1308|declined|148f6678-ba7a-4bec-bd39-4284d31d3d1c"}`
- Notas: EnsureExternalRSVP do team não re-vincula linha com external_participant_id antigo; índice único por lower(guest_name) impede INSERT; só ensure-next posterior (booking) repara.

### [bug_reproduced] e2e_browser — C2: Nome do presidente exibido no app após registro como "Guilherme Teste"
- Categoria: `e2e` | História: `C2`
- Esperado: `Guilherme Teste`
- Atual: `{"displayedName": "guilherme.e2e.179862990443131", "rowText": "guilherme.e2e.179862990443131 R$ 800,00 Presidente Pendente Pagar com tarefa", "expectedName": "Guilherme Teste"}`
- Evidência: `{"apiUserName": "guilherme.e2e.179862990443131", "emailPrefix": "guilherme.e2e.179862990443131", "teamInputName": "Guilherme Teste", "templateEvidence": "users.name vem de strings.Split(email,\"@\")[0] no register"}`
- Screenshot: `/tmp/futebas-it-results/e2e-artifacts-20261230-082311-174076/05-C2-Nome_do_presidente_exibido_no_app_ap_s_registro_como__Guilherme_Teste_.png`

### [bug_reproduced] e2e_browser — A2: Ausência de UI para o presidente definir tesoureira (contorno via API necessário)
- Categoria: `e2e` | História: `A2`
- Esperado: `Controle de papel de membro acessível na UI`
- Atual: `{"roleManagementButtonsVisible": [], "visibleButtonSample": ["Racha Mensal UI 443131", "Racha", "Jogos", "Caixa", "Tarefas", "Detalhe do racha", "Salvar bola", "", "Remover", "Adicionar pessoa sem conta", "", "", "", "Pagar com tarefa", "", "", "Pagar com tarefa", "", "", "Pagar com tarefa"], "promoteViaApiHttp": 200, "treasurerPromotedRole": "tesoureira"}`
- Evidência: `{"staticEvidence": "TeamApiService.updateMemberRole em team-api.service.ts:52 sem chamadas em componentes; rachas.html/racha-detail.html não têm seletor de papel", "workaroundUsed": "PATCH /members/{userId}/role via API (sem tela para isso); confirmado em 2ª conta logada pela UI."}`
- Screenshot: `/tmp/futebas-it-results/e2e-artifacts-20261230-082311-174076/13-A2-Aus_ncia_de_UI_para_o_presidente_definir_tesoureira__contorno_via_API_necess_.png`

### [bug_reproduced] e2e_browser — A4: Esc imediatamente após abrir TaskPaymentModal (P3-08, sem clicar dentro) deveria fechar
- Categoria: `e2e` | História: `A4`
- Esperado: `{"modalClosedByImmediateEscape": true, "focusInsideDialogOnOpen": true}`
- Atual: `{"modalClosedByImmediateEscape": false, "focusInsideDialogOnOpen": false, "activeElement": {"tag": "BUTTON", "ariaLabel": "Pagar com tarefa: qa.ui.membro2.1798629915548.6137", "className": "page-btn pay-task-btn", "insideDialog": false}}`
- Evidência: `{"codeCause": "keydown.escape escutado apenas no div.modal-panel (task-payment-modal.html:8); sem foco inicial, activeElement continua no botão acionador fora do painel"}`
- Screenshot: `/tmp/futebas-it-results/e2e-artifacts-20261230-082311-174076/20-A4-Esc_imediatamente_ap_s_abrir_TaskPaymentModal__P3-08__sem_clicar_dentro__deve.png`

### [bug_reproduced] e2e_browser — B2/B3: Daily card i=0 projeção e cards[1] jogo persistido: RSVP não aparece no jogo persistido (reprodução determinística)
- Categoria: `e2e` | História: `B2/B3`
- Esperado: `{"persistedCardHasAttendButton": true, "cardsOrderExpected": ["projecao", "persistido"]}`
- Atual: `{"cardsCount": 2, "cardTexts": ["03/01/2027, 20:00 Quadra Intermediaria Previsão A confirmar pela gestão Confirmar data", "04/01/2027, 20:00 Quadra Intermediaria 0 confirmadas"], "attendButtonsPerCard": [0, 0], "persistedManualGameId": "324a19c5-9add-4671-9166-4c429cfb31d6"}`
- Evidência: `{"scenario": "manual startsAt = proj1 + 24h (entre proj1 e proj2)", "proj1": "2027-01-03T23:00:00.000Z", "proj2": "2027-01-10T23:00:00.000Z", "manualStartsAt": "2027-01-04T23:00:00.000Z", "codeCause": "proximos-jogos.html:46 trata !card.isPersisted primeiro (sem RSVP) e `:else if (i === 0)` só mostra RSVP quando i==0; quando projeção cai em i=0, jogo persistido em cards[1] fica sem RSVP"}`
- Screenshot: `/tmp/futebas-it-results/e2e-artifacts-20261230-082311-174076/28-B2_B3-Daily_card_i_0_proje__o_e_cards_1__jogo_persistido__RSVP_n_o_aparece_no_jo.png`

