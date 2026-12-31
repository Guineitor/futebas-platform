# Relatório — Integração real em Docker, causa das falhas de teste e auditoria de QA (Lotes 1–5 / FUT-19..36 e P3)

Data: 2026-12-30. Código avaliado: branch `main` local até commit `3c38e60` (merge final do Lote 5 / P3-05).
Escopo desta execução: **diagnóstico, testes de integração reais (HTTP + navegador headless em containers rebuildados), relatórios e correção do processo de QA**. Nenhum código de produto (`gateway/` ou `app/src/`) foi alterado.

---

## 1. Resposta direta: era erro de escopo, de implementação ou de teste?

Os três, em camadas diferentes — e a falha mais visível imediatamente era de **ambiente/imagem desatualizada**, agravada por **processo de QA que não testava a aplicação rodando de verdade**:

1. **Causa imediata do app quebrado depois do `down -v` (ambiente):**
   - A imagem local `futebas-new-app-gateway:latest` tinha sido construída em **`2026-12-29T04:45:25`** — ~18 horas **antes** dos merges das histórias FUT-19..36 (29/12 22:15 a 30/12 06:50). Inspeção de strings do binário dentro dessa imagem confirmou ausência da migration `004` (`aplicar migration lote 5`) e das rotas `/ball-holder`, `/externals`, `ensure-next`, `confirm-date`, `/avulsos` e `/payment-tasks`.
   - `docker compose down -v` apagou o volume `pgdata` e `docker compose up -d` **sem `--build`** subiu essa imagem velha: aplicou apenas migrations 001–003 e não montou as rotas novas. Enquanto isso, o container `angular` monta o código **novo** do disco (`./app:/workspace`) e rodou `ng serve` com as telas novas.
   - Resultado garantido: telas chamando endpoints inexistentes (`404`), tabelas/colunas ausentes no banco zerado e fluxos novos inteiros quebrados. O próprio cabeçalho do `docker-compose.yml` já dizia `docker compose up -d --build`, mas o passo de QA/orquestração nunca garantiu esse rebuild.

2. **Falha do processo de QA (por que os 5 lotes passaram "verdes"):**
   - `.kimi-code/agents/qa-reviewer.md` exigia só `go test` e `npm run test:run` (Vitest/JSDOM com `HttpTestingController` em memória) e restringia Bash a comandos de leitura/teste unitário — não previa `docker compose build` nem HTTP contra container.
   - Cada história passou por QA **na sua worktree isolada antes do merge**, vendo só o próprio diff. Pares FE+BE desenvolvidos em branches separadas (ex.: FUT-28/34 com FUT-25; FUT-29/35 com FUT-32; FUT-30/31/36 com FUT-26/27) nunca foram exercitados juntos num servidor HTTP real.
   - O portão pós-merge em `PLANO-LOTE5.md:241` exigia só `go test`, Vitest e `npm run build`. O smoke de navegador de `PLANO-LOTE5.md:242` (§4 item 4) **ficou pendente** (`PLANO-LOTE5.md:293` já admitia pendência desde FUT-18) e foi encerrado com um script `urllib` parcial contra binário compilado em `/tmp` (porta 18080), sem container `gateway`, sem `ng serve`/proxy e sem navegador.
   - O gerador de prompts de QA ficou só em `/tmp/futebas-lote5-prompts/mkqa.py` (volátil), e as cópias de perfis/scripts em `Kit-Squad-Agentico-Futebas/` estavam desatualizadas (`src/` e `server/` inexistentes, cookie/OTP, `goose`, roles `TREASURER_ADMIN`/`MEMBER`).

3. **Erros reais no código `main` mesmo com imagem reconstruída:**
   - Quando subimos tudo com **build fresco** e volume **novo** (migrations 001→004 limpas), **104 de 116 checks passaram** — ou seja, grande parte do Lote 5 funciona sim quando o backend certo está rodando. Mas **8 bugs distintos foram reproduzidos em runtime** (7 novos + `P3-08` já conhecida), alguns com impacto financeiro direto, e várias **decisões de escopo** conflitam entre si ou com a expectativa óbvia do usuário.

---

## 2. Estado atual do ambiente local do usuário (entregue funcionando)

- Executado `docker compose build gateway && docker compose up -d --force-recreate` (sem novo `down -v`, já que o volume já estava vazio pelo comando do usuário).
- Verificado em `futebas-new-app-postgres-1`: tabelas `team_externals`, `game_avulsos`, `payment_task_settlements` e coluna `teams.valor_avulso_cents` existem (migration `004` aplicada).
- Angular servindo em `http://localhost:4200` e proxy interno encaminhando para o gateway reconstruído:
  - Smoke real via proxy `http://localhost:4200`: registro (`expiresIn=3600`), criação de racha mensal com `valorAvulsoCents=2500` (`201`), `ensure-next` (`200`, 3 jogos), criação de externo (`201`) e `GET monthly-fees` (`target=80000`, `base=40000`). Todos os registros desse smoke foram apagados depois — o banco principal segue limpo para o usuário.
- Também rodei 2 sondas HTTP pontuais via proxy principal (limpas via SQL após cada uma) que confirmaram os bugs financeiros **P1-02** e **P2-04** (evidências em `docs/arch/qa-evidence/lote5/`).

---

## 3. Evidência real da integração automatizada (build fresco + navegador real)

Harness versionado criado: `scripts/qa-integration.sh` e pacote `scripts/qa/` (`smoke_http.py`, `e2e_browser.mjs`, `migration_upgrade.py`, `run_go_tests.py`, `build_report.py`).

- **Execução final completa:** runId `20261230-082311-174076`, projeto Compose isolado `futebas-qa-1798629791-174076`, portas efêmeras próprias (nunca tocou no stack do usuário), build fresco da imagem do gateway, `up -d --force-recreate`, duração **191,0s**. Cleanup destruiu só o projeto `futebas-qa-*` (verificado: 0 containers órfãos).
- **Totais (116 checks):** **104 `passed`**, **12 `bug_reproduced`** (que correspondem a **6 bugs únicos**, pois 4 bugs de API apareceram no smoke direto e no smoke via proxy — um deles também apareceu no E2E), **0 `failed`**, **0 `failed_infra`**, **0 `skipped`**. `infraErrors = []`.
- **Go com Postgres real isolado:** `go test -p 1 ./... -count=1 -v` exit `0`, **102 linhas `--- PASS`**, **0 `--- FAIL`**, **0 `--- SKIP`** (11 testes SQL representativos verificados como não pulados), 10 pacotes `ok`.
- **Upgrade de schema pré-004 → 004:** banco com migrations 001–003 reais + dados legados subiu com gateway novo aplicando `004` e reiniciado para provar idempotência: **3/3 passaram**, usuários/time/membros/RSVP/mensalidade `PAID` preservados.
- **E2E em navegador Chromium headless real** (`chrome-headless-shell` via `playwright-core`, fora de `app/package.json`) contra Angular `ng serve` isolado: **31 checks — 27 passaram, 4 bugs reproduzidos**, **0 console.error inesperados**, **0 pageerror**, **0 HTTP >= 400 inesperados** (401 intencionais de teste de interceptor contabilizados à parte). Script externo do Google Identity Services foi isolado com stub local (OAuth real Google/Apple não testado — ver seção 7).
- **Artefatos preservados no repo:**
  - `docs/arch/qa-evidence/lote5/results.json` e `summary.md` (relatório completo dos 116 checks com payloads, SQL e evidências).
  - `docs/arch/qa-evidence/lote5/sonda-caixa-rateio-aluguel-mensal.json` (P1-02) e `sonda-ensure-next-lista-fechada.json` (P2-04).
  - Screenshots da execução em `/tmp/futebas-it-results/e2e-artifacts-20261230-082311-174076/` (temporários em `/tmp`).

---

## 4. Bugs reproduzidos em runtime (recomendo corrigir nesta ordem)

| # | ID / Severidade | Bug e evidência real | Causa: Escopo × Implementação | Issue |
|---|---|---|---|---|
| 1 | **P1-01** | **Não há tela para promover `tesoureira`.** Em DB limpo, presidente cria racha e nunca consegue dar baixa mensal nem gerar rateio do Caixa (backend devolve `403 FORBIDDEN_ROLE` para `presidente`, confirmado em HTTP; botões somem na UI). `TeamApiService.updateMemberRole` (`team-api.service.ts:52`) existe mas tem **0 chamadores** em componentes. Nos testes de tesoureira tivemos que promover via `PATCH` externo à UI. | **Lacuna de escopo** (nenhuma história FUT-01..36 definiu gestão de papéis na UI) + integração incompleta. | `docs/arch/issues/p1-01-sem-ui-promover-tesoureira.md` |
| 2 | **P1-02** | **Caixa cobra o aluguel MENSAL inteiro por cada jogo do racha mensal.** Racha mensal com `rentAmountCents=80000` (R$ 800/mês) teve `ensure-next` gravando `game_sessions.rent_amount_cents=80000` em cada jogo. Com lista aberta e 3 confirmados, `POST .../charges` ("Gerar rateio" do Caixa) retornou **3 cobranças de R$ 266,67 / R$ 266,67 / R$ 266,66 (total R$ 800)** para UM jogo — além da mensalidade. Agravante: Caixa chama `GET /games` sem `upcoming=true` e seleciona `games[0]` (`caixa.ts:217`). | **Conflito de escopo** (`rent_amount_cents` virou valor mensal no A1, mas `ensureGameDateTx` e `ledger` continuam tratando como valor por jogo) + implementação sem guarda de `paymentFrequency`. | `docs/arch/issues/p1-02-caixa-cobra-aluguel-mensal-por-jogo.md` |
| 3 | **P2-04** | **`ensure-next` engatilha jogo que já nasce com lista fechada.** Hoje (quarta 30/12, 08:40 Bahia), racha mensal quarta 20:00 recebeu 1º jogo `startsAt=2026-12-30T23:00Z` e `closesAt=2026-12-28T23:00Z` (corte 48h já vencido, `listClosed: true`). RSVP dos 3 usuários retornou `409 LIST_CLOSED` e Caixa falhou `422 NO_CONFIRMED_RSVP`. Como a UI mensal exibe os cards de `ensure-next` e libera RSVP no próximo, o usuário abre Jogos e não consegue confirmar presença. | **Implementação** (`NextOccurrences` filtra só `starts_at` futuro em `calendar.go:66` e ignora `closes_at = starts - 48h` de `schedule_repo.go:94`), com ligação ao escopo B2/B3 ("botão Vou comparecer"). | `docs/arch/issues/p2-04-ensure-next-gera-jogo-com-corte-48h-vencido.md` |
| 4 | **P2-01** | **RSVP some no diário quando card 0 é projeção e card 1 é jogo persistido.** Reproduzido deterministicamente em navegador: 2 cards renderizados, `attendButtonsPerCard: [0, 0]`, enquanto sorteio/convidadas apontam para o `gameId` persistido do card 1. Causa: template exige `i === 0` e `card.isPersisted` (`proximos-jogos.html`), mas `nextGameChange` emite o primeiro persistido de qualquer índice (`proximos-jogos.ts`). | **Ambos:** escopo dizia ora "1º card" ora "próximo persistido" (`BACKLOG.md:655` e rascunho não limpo em `fut-30...md:35,45`), e implementação usou dois critérios diferentes. | `docs/arch/issues/p2-01-rsvp-diario-sumiu-projecao-antes-persistido.md` |
| 5 | **P2-02** | **Excluir externo apaga `PENDING` de meses passados.** Antes do `DELETE`: mês `2026-11` tinha `1` linha `PENDING` de `12345` centavos; depois do `DELETE` (`204`): `0` linhas. `externals_repo.go:152` faz `DELETE FROM monthly_fees ... AND status='PENDING'` sem filtro de mês (comentário diz "mensalidades futuras"). | **Implementação** (SQL mais amplo que a própria intenção/comentário), potencializado por regra de escopo de `remainingCents` não recalcular linhas deletadas. | `docs/arch/issues/p2-02-delete-externo-apaga-pending-meses-passados.md` |
| 6 | **P2-03** | **Excluir e recriar externo com mesmo nickname deixa RSVP `declined` vinculado ao ID antigo.** Recriação devolve `201`, externo fica `active=true` (entra no divisor do rateio A1), mas `game_rsvps` segue `declined` com `external_participant_id` do externo antigo e `inConfirmedAfterRecreate=false` nos próximos jogos. UPDATEs filtram só ID antigo/null e `INSERT ... ON CONFLICT DO NOTHING` esbarra no índice único por `lower(guest_name)`. Em `diaria`, `ensure-next` não repara (`schedule_service.go:22`). | **Implementação** (caso de borda não tratado em `EnsureExternalRSVP` e índice de unicidade), originado de ambiguidade de escopo A3 sobre unicidade de apelido/colaboração com convidados. | `docs/arch/issues/p2-03-recriar-externo-mesmo-nickname-rsvp-declined.md` |
| 7 | **P3-09** | **Cadastro ignora `name` e usa prefixo do e-mail.** Enviado `"name": "Guilherme Teste"` → salvo/exibido como prefixo do e-mail (ex.: `qa.p.1798629854...`), reproduzido no HTTP direto, no proxy Angular e no browser real. UI envia `name`, handler Go (`handler.go:132`) só lê `email`/`password` e `service.go:217` usa `strings.Split(email,"@")[0]`; OpenAPI `CreateRegister` também omitia `name`. | **Contrato/implementação** (backend/OpenAPI desalinhados com o formulário de login da UI). | `docs/arch/issues/p3-09-registro-ignora-campo-name.md` |
| 8 | **P3-08 (já existente — confirmado em browser)** | **Esc imediatamente após abrir `TaskPaymentModal` não fecha.** Em browser real: foco inicial continuou no botão acionador fora do painel (`focusInsideDialogOnOpen: false`) e Escape não fechou (`modalClosedByImmediateEscape: false`). Handler `(keydown.escape)` está no `div.modal-panel` (`task-payment-modal.html:8`). | **Implementação** (acessibilidade/teclado); escopo de histórias pedia modal fechável com Esc (`app/AGENTS.md`). | `docs/arch/issues/p3-08-foco-inicial-modais-tarefa-sorteio.md` (acrescentada evidência E2E ao final do arquivo) |

### Confirmado por leitura de código, ainda não reproduzido em runtime

- **P3-10 (`p3-10-refresh-limpa-sessao-em-erro-de-rede.md`):** `AuthService.refresh()` (`auth.service.ts:86-89`) chama `clearSession()` em qualquer falha do `/auth/refresh` — inclusive erro de rede (`status=0`) ou `502/503` quando o gateway reinicia. Apaga refresh token válido de 7 dias. Criada como issue P3 com declaração explícita de evidência estática (teste com `HttpTestingController` exigido na correção).

---

## 5. Cobertura por história (Lote 5 e P3 absorvidos) e regressão dos lotes anteriores

Legenda: **OK** = verificado passando em ambiente real rebuildado; **OK c/ ressalva** = fluxo principal passou, mas há bug relacionado ou decisão de escopo afetando o resultado; **FALHA** = critério importante reproduzido quebrado.

| História | Resultado na integração real | Evidência principal |
|---|---|---|
| **FUT-19** Contrato, migration 004, campos Team, CORS | **OK** | Banco limpo cria 001→004 e colunas/tabelas presentes; upgrade 001–003→004 com dados preservado 3/3; preflight `OPTIONS` com `PATCH`/`DELETE` (`CORS_PREFLIGHT_MATRIX`) passa. |
| **FUT-20** Rename Jogos e limpeza de sections (B1) | **OK** | E2E browser: aba `"Jogos"`, sem `"Primeira vez jogando com a gente"` e sem `"Criar jogo da semana"` no mensal; diário mantém formulário conforme regra do spec B1. |
| **FUT-21** Ícones Lucide cobrar/copiar lado a lado (A4) | **OK** | E2E browser: `HandCoins` e `Copy` na linha `PENDING` lado a lado na ordem esperada. |
| **FUT-22** Access token 1h (C2 backend) | **OK** | `exp - iat = 3600` no JWT, `expiresIn = 3600` no login/registro/refresh em HTTP e browser. |
| **FUT-23** Interceptor `/api`, refresh single-flight e sessão expirada (C2 FE) | **OK c/ ressalva** | E2E browser: access inválido + refresh válido → `/auth/refresh` 1 vez e recarrega `/api` sem deslogar; refresh inválido → `<app-login/>` com `"Sessão expirada. Faça login novamente."`. Ressalva: limpa sessão em 5xx/rede (P3-10, estático) e expiração efetiva de sessão é 7d de refresh, não 1h (escopo, seção 6). |
| **FUT-24** Rateio mensal valor cheio + externos (A1) e P3-02 | **OK c/ ressalva** | Meta cheia sem ×4 (`monthlyTargetCents=80000`), divisor membros+externos ativos, baixa de membro e externo recalculando `paidCents`/`remainingCents` (`A1_*`, 11 checks A1 passaram). Ressalvas de escopo: divergência `SUM(fees)` ao entrar/sair externo no meio do mês e `PENDING` passado apagado por P2-02. P3-02 (ex-membro `paidCents`) não foi re-testado isoladamente neste harness. |
| **FUT-25** Externos CRUD e presença (A3) | **FALHA (2 bugs)** | CRUD, 409 duplicado, trim 2..80 e presença inicial passaram; mas remoção apaga PENDING passado (P2-02) e recriar mesmo nickname deixa RSVP `declined` (P2-03). |
| **FUT-26** `ensure-next` / `confirm-date` (B2/B3 BE) | **FALHA (P2-04) + escopo** | Idempotência 3 jogos mensal (mesmos IDs na 2ª chamada), `[]` em diaria, RBAC `confirm-date` (`membro` 403, passado 400) passaram. Falha quando próxima ocorrência está a <48h (nasce `listClosed: true`, RSVP 409 — P2-04). Escopo: `confirm-date` aceito em mensal e copia aluguel mensal para `game_sessions` (P1-02). |
| **FUT-27** Avulsos backend (B5 BE) | **OK** | Snapshot de `valorAvulsoCents`, duplicado/nome curto, baixa pres/tes e membro 403 passaram; rejeita diário com `422 AVULSO_ONLY_MONTHLY` conforme FUT-27 (ver seção 6). |
| **FUT-28** `RachaDetail` bola e externos (UI) | **OK** | Section colapsável abre/fecha, editar bola para membro e externo persiste após reload, preflight PATCH passa; guardar comentário de notas menores anteriores (`membersResource.error` sem texto continua inalterado). |
| **FUT-29** Modal pagamento por tarefa (UI) | **OK c/ P3-08** | Nota curta bloqueada em `outros`, tarefa fixa sem nota aceita com label canônico, confirma e Desfazer preservando saldo passaram em UI e API; Esc imediato não fecha e foco fica fora (P3-08). |
| **FUT-30** Componente `ProximosJogos` (UI B2/B3) | **FALHA no diário (P2-01)** | Mensal exibe 2 cards, garante 3 e RSVP só no próximo passou no cenário com lista aberta; diário perde botões RSVP na ordenação `[projeção, persistido]` (reproduzido em browser). |
| **FUT-31** Componente `SortearTimes` (B4) | **OK** | E2E browser: tamanho 5 gera grupos fechados + grupo `"Próximo"` com lembrete e link `wa.me` com texto dos times. |
| **FUT-32** Payment-tasks backend (A4 BE) | **OK c/ escopo** | XOR `month`/`gameId`, validação `outros` 3..200, RBAC pres/tes (membro 403), DELETE idempotente e isolamento total de saldo/rateio passaram. Escopo: upsert sobrescreve tarefa anterior do período (seção 6). |
| **FUT-33** Campo valor de avulso BRL no form + P3-04 | **OK** | E2E: `valorAvulsoCents` e `rentAmountCents` convertidos de reais para centavos no payload; `paymentDueDay` inválido só exibe erro após `touched`/submit e bloqueia POST inválido. |
| **FUT-34** Integração detalhe/bola/externos na Home Racha | **OK c/ P1-01 (escopo)** | Adicionar externo pela UI mostra linha e recalcula cota; bola persiste. Falta tela para definir tesoureira (P1-01). |
| **FUT-35** Integração pagamento por tarefa na Home Racha | **OK c/ P3-08** | Pagamento por tarefa de membro/externo confirmado, desfeito e sem alterar `quantoFalta` passou em browser real (tesoureira promovida via API); Esc imediato falha (P3-08). |
| **FUT-36** Integração final guia Jogos | **OK c/ P2-01/P2-04** | Fluxo mensal completo de cards, sorteio e avulso funciona em browser; avulsos corretamente ocultos em diaria; afetado pelos bugs de diário/P2-04 quando aplicáveis. |
| **P3-05** Trava `settlingUserId` até GET recarga | **OK** | E2E browser confirmou botões `"Dar baixa"` desabilitados até concluir o GET de recarga pós-baixa. |
| **P3-01 / P3-03 / P3-04** | **OK** | P3-01 absorvida em FUT-23 (passou E2E); P3-03 (422 órfão OpenAPI) e P3-04 verificados em contrato/form. |
| **Regressão Lotes anteriores (FUT-01..18)** | **OK nos fluxos principais** | Registro/login e sessão, criar/entrar em racha (`inviteCode`), `POST /games` e RSVP confirm/decline, Caixa `GenerateCharges` com externos (só tesoureira) e `settle`/`reverse` alterando `balanceCents` no ledger, Tarefas 5 tipos (422 `ASSIGNEE_REQUIRED` sem responsável) e renderização das abas Caixa/Tarefas sem erros HTTP inesperados. |

---

## 6. Decisões de escopo (passaram conforme spec, mas provavelmente explicam o que você achou "quebrado")

Estes pontos **não são falha de implementação isolada**: o código faz exatamente o que as histórias congelaram. Precisam da sua decisão de produto antes de mexer:

1. **Baixa de mensalidade e baixa de avulso NÃO aumentam o "Saldo interno" do Caixa.**
   - Confirmado em HTTP e browser: após tesoureira dar baixa de mensalidade e avulso (`status=PAID`), `balanceCents` do `GET /ledger` permanece inalterado, pois só cobranças por jogo legadas escrevem em `ledger_entries`. É o que FUT-14/FUT-27 especificaram — mas quem paga mensalidade/avulso e olha o Caixa vê caixa zerado.
2. **A1 com externo entrando no meio do mês diverge a soma das cotas da meta.**
   - Confirmado: linhas já geradas não mudam; novo externo recebe `floor(meta / nAtual)`; `monthlyTargetCents` continua `meta` e `remainingCents` usa `meta - paidCents`. Resultado medido no teste: `sum(fees) = 93.333`, enquanto meta era `80.000` (exemplo real do JSON: `targetAfterAdd: 80000`, `sumAfterAdd: 93333`, `remainingCentsAfterAdd: 32000`). A própria UI mostra `baseAmountCents` como "valor por membro" mesmo havendo linhas antigas diferentes.
3. **Pagamento por tarefa é separado da aba Tarefas e guarda só 1 tarefa por período.**
   - A4 criou `payment_task_settlements` com chaves próprias (`lavar_coletes`, `costurar_coletes`, `levar_bola`, `sumula_caixa`, `outros`) independentes das tarefas rotativas de `task_occurrences` (`bola`, `coletes`, ...). Lançar uma 2ª tarefa no mesmo período sobrescreve a 1ª (confirmado: `rowsForTargetAfterSecond: 1`). E pagamento por tarefa nunca marca como cumprida uma tarefa que o membro recebeu na aba Tarefas.
4. **C2: token dura 1h, mas a sessão NÃO pede login a cada 1h — e não existe rota `/login`.**
   - O brainstorm mudou C2 para refresh silencioso (`refreshToken` de 7 dias, rotativo). Resultado comprovado no E2E: após 1h o access token expira, o interceptor renova sozinho via `/auth/refresh` e a pessoa continua logada. Só vai para `<app-login/>` (gate em `app.html`, não rota) quando o refresh falha. Se a intenção original era "sessão expira em 1h e força novo login", o escopo implementou outra coisa.
5. **Avulso (B5) foi restrito ao racha mensal.**
   - O pedido B5 falava genericamente em adicionar avulso no próximo jogo, mas FUT-27 limitou criação a racha `mensal` (`422 AVULSO_ONLY_MONTHLY` no diário, confirmado). No diário o bloco de avulsos é escondido pela UI (`JogoAvulsos` tem `@if (!isDaily())`). Confirmar se avulso deve existir também no diário.
6. **Endpoints de criação de jogo soltos × regra "só mensal auto-gerado":**
   - `POST .../games/confirm-date` aceita data em racha **mensal** (HTTP 200 para pres/tes, embora OpenAPI diga "data de jogo diário"); `POST .../games` legado permite qualquer `membro` criar jogo em qualquer racha; e a UI mensal renderiza apenas os jogos retornados por `ensure-next`, escondendo desses cards qualquer jogo manual fora dos 3 horários fixos da semana (embora esse jogo possa aparecer/selecionar no Caixa — ver P1-02). Sem advisory lock compartilhado no `POST /games` legado (já registrado em `P3-07`).

---

## 7. Classificação de evidência exigida pelo plano (sem inventar execução)

### Executado e testado de verdade nesta rodada
- Build fresco da imagem `gateway` em Docker e subida em projeto Compose isolado com volume novo e portas efêmeras; smoke HTTP real no gateway e pelo proxy Angular com `OPTIONS` preflight e RBAC.
- Migrations 001→004 em banco zerado e upgrade pré-004→004 com dados legados + idempotência em restart.
- `go test -p 1 ./... -count=1 -v` contra Postgres real do projeto QA (102 PASS, 0 SKIP, 10 pacotes).
- Navegador Chromium headless real contra Angular `ng serve` isolado: 31 checks de fluxo de UI com DOM real, cliques, teclado, screenshots e telemetria de console/rede.
- Stack principal do usuário rebuildado e smoke HTTP real via `http://localhost:4200` (dados de teste removidos em seguida).

### Escrito/verificado estaticamente, mas não executado em runtime nesta rodada
- **P3-10** (`AuthService.refresh()` limpando sessão em 502/status 0) — evidência por leitura direta de código; teste unitário exigido na correção.
- Comportamento visual de `Caixa` selecionando `games[0]` antigo quando existem jogos passados (foi verificado que `GET /games` devolve passados primeiro e que `caixa.ts:220` escolhe `games[0]`, mas o harness E2E só verificou renderização/HTTP da aba Caixa).
- `P3-02` (`paidCents` de ex-membro removido via SQL) — correção anterior confirmada por QA unitário, não repetida isoladamente no script novo.

### Bloqueado por dependência externa ou fora do ambiente de teste local
- **Login OAuth real Google e Apple:** exige client IDs/credenciais válidas e provedores externos. O E2E de navegador isolou o script do Google Identity Services com stub local para não falhar por rede externa; login por e-mail/senha foi testado de ponta a ponta de verdade.
- **Fluxos de build de produção com Service Worker PWA (`ngsw`) e layout fino em 375px:** o harness rodou em `ng serve` de desenvolvimento (sem service worker) e não fez auditoria pixel-a-pixel em 375px; os E2Es focaram funcionalidade integrada.
- **Integrações Stripe/webhook:** não fazem parte dos fluxos testados nesta rodada e não estão ativas nos fluxos de baixa manual testados.

---

## 8. O que mudou no processo de QA e nos scripts (entregue)

1. **Perfis de agentes corrigidos e espelhos sincronizados:**
   - `.kimi-code/agents/qa-reviewer.md` (e cópia idêntica em `Kit-Squad-Agentico-Futebas/.kimi-code/agents/qa-reviewer.md`): autoriza Docker em projeto `futebas-qa-*`, **proíbe** `up -d` sem build/`restart` como evidência e proíbe mexer no stack do usuário; torna `scripts/qa-integration.sh` obrigatório para diffs de backend/HTTP/integração; proíbe `PARECER: APROVADO` quando o portão obrigatório não roda.
   - `.kimi-code/agents/go-developer.md` (e espelho): corrige papéis reais (`presidente`/`tesoureira`/`membro`), pacotes de domínio reais (`gateway/internal/...`), exige `go test -p 1` com `TEST_DATABASE_URL` real (sem testes SQL pulados) e permite iniciar Postgres isolado em Docker `futebas-qa-*`.
   - `Kit-Squad-Agentico-Futebas/.kimi-code/agents/frontend-angular.md` e `scripts/run-session.sh` do Kit-Squad sincronizados com a raiz (o script do espelho tinha bug de `set -e` que abortava antes de capturar exit code e ignorava 4º argumento de workdir).
2. **`scripts/mkqa.py` versionado:** gerador de prompt de QA sem dependência dos arquivos `/tmp/futebas-lote5-prompts/db-*.sh`, sem exigir seção no `BACKLOG.md` para issues não-FUT e incluindo o portão de integração com Docker rebuildado (ligado por padrão para `go`/`full`, configurável por flags).
3. **Runbook e avisos:** `docs/arch/QA-INTEGRACAO.md` (regras de segurança, portões e interpretação de exit/JSON), aviso destacado de `--build` no topo de `docker-compose.yml`, notas de adendo factual em `PLANO-LOTE5.md` e `EXECUCAO-LOTE5.md` e referência em `app/AGENTS.md` e `Guia-Squad-Agentico-Futebas.md` (+ espelho).

---

## 9. Recomendação de sequência de correção (próximo passo, após sua decisão)

Antes de mandar implementar, responda só as decisões de produto da seção 6 (especialmente itens 1, 2, 3, 4 e a regra de bloqueio do Caixa no P1-02). Sugestão de lotes curtos com QA usando o novo harness:

- **Lote Corr-1 (P1 — dinheiro e desbloqueio financeiro):** `P1-01` (UI tesoureira) + `P1-02` (impedir cobrança dupla mensal no Caixa + filtro de jogos do Caixa).
- **Lote Corr-2 (P2 — reservas e RSVP):** `P2-04` (`ensure-next` com lista aberta) + `P2-01` (RSVP diário alinhado ao `nextGameChange`) — tocam fluxos de reserva/acoplamento de Jogos.
- **Lote Corr-3 (P2 — externos):** `P2-02` + `P2-03` (backend `team/externals`, histórico e re-vínculo de RSVP) + eventual decisão B5 diário.
- **Lote Corr-4 (P3 — qualidade):** `P3-09` (`name` registro), `P3-08` (foco/Esc modais, já tem issue e evidência), `P3-10` (refresh 5xx), `P3-07` (lock `CreateGame`), mais notas menores já registradas (`note > 200` spec, mensagens `membersResource.error`).

---

## 10. Adendo factual — encerramento das correções (2026-12-31)

As 3 levas de correção derivadas dos problemas confirmados foram implementadas, revisadas por QA isolado (parecer `APROVADO` em cada lane) e mergeadas localmente na `main` (sem push):

- **Lote Corr-1 (P1 e RBAC financeiro):** merges `44c94eb`, `8aa54bd`, `0fc2777`. Entregues: UI para presidente promover/rebaixar tesoureira e baixa mensal por presidente (`P1-01`); rateio por jogo bloqueado no mensal com `422 MONTHLY_USE_MONTHLY_FEES` e Caixa filtrado em `upcoming=true` com orientação mensal (`P1-02`); baixas creditando saldo do ledger; proteção do último presidente (`409 LAST_PRESIDENT_REQUIRED`).
- **Lote Corr-2 (P2 reservas, externos e RSVP):** merges `99bb82a`, `c893b31`, `5ecb093`. Entregues: exclusão de externo preservando `PENDING` passados (`P2-02`); recriação de externo com mesmo apelido re-vinculando RSVP futuro confirmado (`P2-03`); `ensure-next` mensal alinhado à janela de vencimento em America/Bahia e corte da lista do mensal em `starts_at` (diária mantida em 48h) (`P2-04` + decisões PO, migration `006`); RSVP exibido no primeiro jogo persistido alvo (`nextTargetGameId`/`isNextTarget`) e textos de `LIST_CLOSED`/fechamento por frequência (`P2-01`).
- **Lote Corr-3 (P3 qualidade):** merges `5297f31`, `5b23d1e`, `fba2af1` (mais `a783429` ajustando o helper `registerApi` do E2E para enviar `name` único, já que o backend passou a persistir `name`). Entregues: `name` opcional no registro por e-mail com trim, 2..80 runas, fallback prefixo do e-mail e OpenAPI atualizado (`P3-09`); `AuthService.refresh()` limpando sessão apenas em HTTP 401, preservando tokens em erro de rede (`status 0`) e `5xx` (`P3-10`); foco inicial dentro de `[role="dialog"]`, `Esc` imediato, focus trap Tab/Shift+Tab, restauração de foco e `game.confirmed ?? []` nos modais `TaskPaymentModal` e `SortearTimes` (`P3-08`).
- Ajuste de harness registrado em `76e88c1` (`waitFor` ao abrir "Nova data") e `a783429` (nomes únicos em `registerApi`).

### Verificação final na `main` local (commit base `fba2af1`, antes apenas do commit documental)
- **Go (Postgres 16 real descartável):** `gofmt`, `go vet`, `go build` OK; `go test -p 1 ./... -count=1` exit 0, **0 FAIL, 0 SKIP**.
- **Angular:** `npm run test:run` **288/288 testes passaram** (39 arquivos); `npm run build` concluído (somente warnings pré-existentes de budget).
- **Integração completa (`scripts/qa-integration.sh`):** **`total: 120, passed: 120, bug_reproduced: 0, failed: 0, failed_infra: 0, skipped: 0`**, `infraFailed: false`, `ALLOWLIST_RESULT: PASS`. JSON: `/tmp/futebas-it-main-corr3/results.json`.

### Mantidos fora de escopo por decisão de produto (PO)
Avulso no diário (`422 AVULSO_ONLY_MONTHLY` mantido), recálculo A1 de cotas no meio do mês, múltiplas tarefas A4 (upsert mantido), logout forçado em 1h (refresh 7d mantido), `P3-06` e `P3-07`. OAuth Google/Apple real e Stripe/webhook não foram testados.
