# PLANO-LOTE5 — Spike e plano de lotes: Home Racha (detalhe, bola, externos, rateio mensal, pagamento por tarefa) e Jogos (próximos, sorteio, avulsos) + auth 1h + P3 (FUT-19 a FUT-36)

Documento de spike (definição para o Tech Lead) produzido em sessão exclusiva de planejamento/brainstorm em **2026-12-29**, sem implementação de código.

> **Adendo de processo de QA (2026-12-30):** os portões executados por worktree em §4 usaram apenas testes unitários/SQL e não rebuildavam a imagem Docker do gateway. O item 4 (smoke em navegador) ficou pendente de execução real na época. Novo portão obrigatório pós-merge e por história full-stack: `./scripts/qa-integration.sh` (rebuild da imagem do gateway em projeto Compose isolado `futebas-qa-*`, smoke HTTP no container + proxy Angular + preflight CORS + E2E browser). Regras completas em `docs/arch/QA-INTEGRACAO.md` e resultados em `docs/arch/RELATORIO-INTEGRACAO-LOTE5.md`.
Especificação funcional canônica de histórias: `docs/mvp/BACKLOG.md` ("Incremento Lote 5 — Home / Racha e Jogos (FUT-19 a FUT-36)"). Prompts completos: `docs/arch/issues/fut-19-*.md` a `fut-36-*.md`. Issues individuais P3: `docs/arch/issues/p3-01-*.md` a `p3-05-*.md`.

## 0. Portão de entrada, congelados e doutrina de execução

- **Portão inicial (antes de abrir worktrees):** commitar na `main` local APENAS os arquivos deste incremento de definição (`docs/mvp/BACKLOG.md`, `docs/arch/PLANO-LOTE5.md` e os 23 arquivos de `docs/arch/issues/` do Lote 5 e P3) com `git add` explícito. **Não incluir `Cronograma-Futebas-14-dias.md`** — já estava modificado na árvore antes desta sessão e não pertence ao Lote 5.
- **Precedência de contrato:** `docs/mvp/BACKLOG.md` e este plano descrevem intenção; **`docs/arch/openapi-slice1.yaml` depois de mergeada FUT-19 tem precedência** em nomes JSON, envelopes, `nullable` e códigos HTTP. Divergência encontrada por executor posterior = parar e reportar bloqueio ao Tech Lead (não editar OpenAPI em FUT-20+).
- **Migrations:** `002_mvp_slice.sql` e `003_payment_periodicity.sql` congeladas. Schema novo exclusivamente na migration `004_lote5_home_racha_jogos.sql` criada em **FUT-19** (`team.Lote5MigrationSQL` via `//go:embed`, executada em `newPool` logo após `PaymentMigrationSQL`). Nenhuma FUT posterior cria/edita migration — se precisar, serializar revisão do Tech Lead.
- **Congelados gerais:**
  - `gateway/go.mod`, `gateway/go.sum`, `app/package.json`, `app/package-lock.json` (**zero dependência nova**).
  - `gateway/internal/auth/**` (produção) — só literais em `*_test.go` se assertarem `900` de access; lógica de rotação/OTP/OAuth intocada.
  - `app/src/app/core/auth/**` e `app/src/app/features/login/**` ficam congelados para TODAS as issues EXCETO **FUT-23**.
  - `app/src/app/app.ts`/`app.html` ficam congelados para TODAS as issues EXCETO rótulo `'Jogo'`→`'Jogos'` em **FUT-20** (nenhuma outra issue toca o shell). Sem `provideRouter`/`RouterOutlet` em lugar algum. `homeSubTab` interno continua `'jogo'`; pasta `features/jogo` e seletor `<app-jogo>` inalterados.
- **Privacidade por não utilização (telefone):** telefone não existe nos modelos e nunca transita (nem em `team_externals`, nem em `game_avulsos`). Links WhatsApp sempre `https://wa.me/?text=<texto>` sem número no path, em `_blank` com `noopener`.
- **RBAC por racha e SQL:** papéis reais `'presidente'`, `'tesoureira'`, `'membro'`. Checagem de papel no frontend via `TeamContext.activeRole()` (role da membership **no racha ativo**) e no backend via SQL em `memberships` filtrando `team_id` + `auth.UserIDFromContext(ctx)`. Cross-team retorna `403`/`404` sem vazar existência. Pacotes Go de domínio não importam uns aos outros (`fees`, `booking`, `avulsos`, `paymenttasks` leem tabelas vizinhas por SQL `pgx` parametrizado direto).
- **Doutrina de qualidade e git:** funções ≤80 linhas, arquivos produção ≤250 linhas quando viável. Angular 22.3 zoneless/padrão 2025/Signal Forms NG8022/sem `any`/`ngModel`/emoji; Go `net/http` + `pgx`. Testes unitários sempre passam **sem Postgres**; `TEST_DATABASE_URL` apenas adiciona testes SQL (`t.Skip` quando ausente). Agentes rodam em worktree `kimi -w <worktree> --agent <agente>`, `/model` K3.2 Flash, `/effort` high, sem subagentes, symlink `app/node_modules` e Node 22.22.3+. Proibido push/commit em main por agentes; `qa-reviewer` revisa cada PR/worktree (P0/P1 bloqueiam; P2/P3 reportados) e Tech Lead/humano faz merge `--no-ff` na `main` local na ordem de lotes.

## 1. Síntese executiva da spike e divisão de escopo

Esta rodada altera na Home **apenas** as sub-abas **Racha** (`<app-rachas>`) e **Jogo → Jogos** (`<app-jogo>`), além de dois pontos transversais pedidos em "Futebas / Futebol" (valor de avulso na tabela do racha `teams` + formulário de criação, e duração/renovação de token de acesso com volta ao login). As outras seções da Home (`Caixa`, `Tarefas`, estado de 0 rachas, seletor de racha no topo) são preservadas.

### Divisão em lotes A–F pedida no enunciado (avaliação da proposta inicial do usuário)
O enunciado sugeria agrupar em A (frontend rápido), B (backend regras), C (features fullstack novas), D (complexas dependendo do Tech Lead), E (brainstorm A3) e F (P3). Após o brainstorm, **A3 deixou de estar bloqueada** (formatado completamente) e **B2/B3 e B4 deixaram de depender de respostas abertas de produto** — mas suas escolhas arquitetônicas estão registradas na §3.4 abaixo como **validações explícitas para o Tech Lead confirmar** antes de liberar merge (podem ser confirmadas por leitura da spike sem nova sessão de produto, salvo se o Tech Lead rejeitar alguma premissa marcada).

Distribuição real para **maximizar paralelismo sem overlap de arquivos** segue a tabela da seção 4 (Lotes 1 a 5 efetivos), combinando as sugestões A–F assim:

- **Sugestão A (Angular rápido):** FUT-20 (B1), FUT-21 (ícones A4) e FUT-23 (C2 interceptor/login) → todas no **Lote 1**, em paralelo com backend.
- **Sugestão B (Backend Go regras):** FUT-22 (C2 TTL) no **Lote 1**; A1 backend em FUT-24 e C1 persistência/OpenAPI em FUT-19 (`teams.valor_avulso_cents`) com form C1 Angular em FUT-33; A4 backend em FUT-32 (entrou no Lote 3 só para não colidir em `main.go` com FUT-27).
- **Sugestão C (Fullstack novas features):** A2 (`RachaDetail` FUT-28 + integração FUT-34) e B5 (backend `avulsos` FUT-27 + UI `JogoAvulsos` construído dentro de FUT-36 para economizar uma sessão de componente isolado mínimo).
- **Sugestão D (Jogos/reservas/sorteio):** backend FUT-26, `ProximosJogos` FUT-30 e `SortearTimes` FUT-31 no **Lote 2** em subpastas novas isoladas (trabalham simultaneamente sem conflito), integrados no `Jogo` em FUT-36 no **Lote 4**.
- **Sugestão E (A3 externo sem conta):** brainstorm resolvido nesta sessão; implementado em FUT-25 (Go) + FUT-28 (gestão na UI) + FUT-34 (linhas/convite/cobrança).
- **Sugestão F (P3):** 5 issues individuais em arquivos; 4 absorvidas em histórias que já editam os mesmos arquivos (evitando retrabalho e merge conflicts) e **P3-05** no Lote 5 final.

## 2. Decisões do brainstorm com o usuário (consolidado)

## Dúvidas do brainstorm respondidas (decisões do usuário)

Todas as perguntas obrigatórias foram feitas ao usuário **antes** de escrever as histórias, após leitura real do código em `app/` e `gateway/`, e todas foram respondidas via sessão estruturada de brainstorm em 2026-12-29. Não há implementação de código nesta sessão de definição.

| Tema obrigatório | Pergunta central | Decisão confirmada pelo usuário |
|---|---|---|
| **A1** (rateio mensal) | Valor mensal é informado uma vez ou fórmula por dia? Valor cheio é por membro ou total da quadra? | **Valor informado uma vez é o valor cheio TOTAL da quadra para todos os dias reservados do mês** (`rent_amount_cents` em racha mensal). Cota = `valor cheio ÷ participantes`, **sem multiplicar por 4/5 dias**. Corrige o erro de hoje, que multiplica `rent × GamesInMonth`. |
| **A1** (dias e migração) | Quantos dias da semana por racha mensal? E mensalidades já geradas no mês corrente? | **1 dia fixo por racha** (`weekday` único; horário `startTime` único). Meses com linhas já geradas **não têm linhas existentes alteradas** (`PENDING`/`PAID` preservadas); fórmula nova vale para meses sem linhas. |
| **A2** ("quem tá com a bola" e detalhe) | Campo único ou lista? Estado atual ou histórico? Fonte de elegíveis? O que mais vai no detalhe? | Section colapsável `'Detalhe do racha'` (começa **recolhida**). Bola é **1 pessoa por racha, estado atual sem histórico**. Editável por **presidente ou tesoureira**; seletor com **membros com conta + externos fixos do racha (A3)** (qualquer pessoa fixa da pelada). Detalhe também mostra **dados cadastrais do racha** (nome, tipo, periodicidade, dia/horário, quadra, aluguel e vencimento no mensal). |
| **A3** (identificação do não cadastrado) | Como identificar? Telefone? | **Nome/apelido (`nickname`) 2–80 único no racha entre externos ativos (case-insensitive), sem telefone** (privacidade do Lote 4 preservada). Ícone de convite ao lado do apelido. |
| **A3** (persistência, adição e presença) | Onde aparece, quem adiciona e como entra na presença? A3 = B5? | **Lista fixa de externos do racha** em tabela própria `team_externals`. Diferente de B5 (B5 avulso é por jogo). **Qualquer membro adiciona** (e remove por soft-delete — assunção registrada) e, **enquanto ativo no racha, entra automaticamente confirmado nos próximos jogos persistidos** e participa da presença. |
| **A3** (rateio, cobrança e convite) | Conta no rateio? Como cobra/convida? | **Conta nos dois** (diário divide entre confirmados; mensal entra no divisor e ganha linha própria em `monthly_fees` com `external_id`). Cobrança manual WhatsApp pelo ícone (`wa.me/?text=` sem telefone). Convite com **`LucideUserPlus` ao lado do apelido abrindo WhatsApp** com mensagem fixa contendo `inviteCode` e URL base do app. |
| **A3** (mês corrente) | Externo entrando/saindo no meio de mês já gerado? | Linhas existentes de `monthly_fees` não mudam; novos recebem `baseAmountCents` vigente; ao remover externo, suas linhas `PENDING` de mensalidade são removidas e `PAID` preservadas (e `paidCents` continua somando todas as `PAID` do mês). |
| **A4** (ícones e posição) | Ícones Lucide de cobrar/copiar? Posicionamento e visibilidade? | Cobrar = **`LucideHandCoins`**, copiar = **`LucideCopy`**. **Lado a lado, nesta ordem (`HandCoins` → `Copy`), alinhados à direita** da linha, `aria-label`/`title` descritivos. Visibilidade atual mantida: só para `presidente`/`tesoureira` do racha ativo e linha `PENDING`. |
| **A4** (pagamento por tarefa) | Lista fixa de tarefas? `Outros` pré-selecionado? Observação? | Lista fixa além de `Outros`: **Lavar coletes**, **Costurar / remendar coletes**, **Levar a bola**, **Fazer a lista / súmula ou levar o caixa** (+ `Outros` sempre por último). Select começa **sem seleção (`''`)** — `Outros` NÃO vem pré-selecionado. Observação **obrigatória (3–200 chars trimados) só para `Outros`** (opcional até 200 nas fixas). Vale **mensal e diário** (diário exige jogo persistido). |
| **A4** (regra de confirmação e saldo) | O que significa tarefa voluntária vs pagamento e efeito no saldo? | Tarefa só quita quando **afirmada/confirmada ativamente por presidente ou tesoureira** — sem confirmação é voluntária e não quita nada. Ao confirmar, linha fica **`Pago via tarefa`** (some cobrar e baixa da linha) com opção **Desfazer** (pres/tes). **NÃO altera saldo/pago em dinheiro da quadra nem `quantoFalta`/`remainingCents` e NÃO recalcula rateio.** |
| **B2/B3** (estratégia de geração) | Ao acessar tela, cron backend ou ambos? Idempotência? O que acontece se mudar dia/horário? | **Ao acessar a guia Jogos, via backend idempotente, sem job cron externo.** Dedup por `team_id` + `starts_at` com lock transacional por racha. Mudança futura de weekday/horário não reescreve jogos já gerados (vale só para datas ainda não criadas). |
| **B2 × B3** (3 garantidas × 2 exibidas) | Mensal e diário se comportam igual? | **Diferentes por modalidade (refinamento explícito do usuário):** **Mensal** garante/persiste **3** próximas reservas no banco e exibe **2** próximos cards. **Diário** **NÃO persiste** automaticamente: mostra **2** datas projetadas ("atual e próxima") sem gravar em `game_sessions`; **presidente ou tesoureira** clica "Confirmar data" para persistir a `game_session` e só após persistida há presença/sorteio daquele jogo. |
| **B3** (confirmação de presença e 48h) | Disponível em quais jogos? Corte 48h continua? Ícone? | Disponível **apenas no próximo jogo persistido** (1º card), tanto mensal quanto diário. **Mantém corte 48h (`listClosed`)**: desabilita `Vou comparecer` com aviso e mantém `Não vou` permitido. Ícone **`LucideCalendarCheck`** (sugestões avaliadas: `CalendarCheck`, `CircleCheck`, `UserCheck`). |
| **B1** (remoções e rename) | Onde remove `'Criar jogo da semana'` e `'Primeira vez...'`? Nome da página? | Renomear label visível da página/sub-aba **`Jogo` → `Jogos`**. `'Primeira vez jogando com a gente'` **removida nos dois modos**. `'Criar jogo da semana'` **suprimida só no modo mensal** (inclusive `'Nova data'`); **no modo diário o formulário é mantido**. |
| **B4** (sorteio: aleatoriedade, tamanho, permissão, persistência) | Puro ou balanceado? Quando escolhe tamanho? Quem sorteia? Salva? | **Aleatório puro (Fisher–Yates)**. Tamanho **4/5/6/7 escolhido no modal na hora da execução** (default 5). **Qualquer membro** sorteia (presidente, tesoureira ou membro), em mensal e diário (diário só com próximo jogo persistido). Resultado **local, sem salvar no banco**. |
| **B4** (grupo Próximo e WhatsApp) | Regra da sobra e template? | `floor(n/k)` times fechados de `k` + **um único grupo `Próximo`** com a sobra `< k` quando houver (`n=4,k=5` → todos no Próximo; `n=10,k=5` → sem bloco Próximo). Lembrete fixo: **"quem chegar primeiro joga (se atrasar, perde a vez)"**. Texto **WhatsApp com template fixo** + copiar, link `wa.me/?text=` sem telefone. Ícone `LucideShuffle`. |
| **B5** (avulso: modo, limite, rateio, 1ª vez) | Limite por jogo? Entra no rateio? O que `primeira vez` dispara? Conta no sorteio? Ícone? | **Regra de avulso por jogo vale só para racha mensal** (no diário quem joga participa do rateio do dia, com convidada/cadastro atual mantidos). Avulso **sem limite fixo por jogo**; **não divide a cota dos mensalistas** — paga o **valor fixo de avulso (C1)** com controle próprio Pendente/Pago por jogo. `'É a primeira vez jogando'` só exibe selo `1ª vez` e mensagem de acolhimento (sem criar conta nem WhatsApp automático). **Entra no sorteio**. Botão com **`LucideUserPlus`**. Baixa manual do avulso por **presidente ou tesoureira** (decisão explícita do usuário). |
| **C1** (valor avulso: persistência, BRL, obrigatoriedade) | Onde persiste exatamente? Obrigatório? Máscara? | Coluna **`teams.valor_avulso_cents`** (`>= 0`, default `0`), exposta como `valorAvulsoCents` em `Team` e campo **`Valor de avulso (R$)` no `CreateRachaForm`**. **Opcional, default `0,00`**, input texto `inputmode="decimal"` com **o mesmo parser de BRL do aluguel (`parseRentAmountToCents`)** convertendo para centavos — sem máscara de deslocamento de centavos. |
| **C2** (TTL e destino da expiração) | 1 hora para quais tokens? Vai para qual tela/rota? Comportamento em 401? | Access token **`1 hora` (`ExpiresIn = 3600`)**; **refresh token continua `7 dias`**. Login no projeto **não tem rota `/login` nem tela "jogo login"**: é o gate `<app-login/>` renderizado quando `!auth.isAuthenticated()`. Ao acessar `/api`, access expirado **tenta refresh 1x**; só limpa sessão e volta ao gate `<app-login/>` (exibindo **`Sessão expirada. Faça login novamente.`**) se refresh falhar. |
| **C3** (origem dos P3, validação e formato) | Quais são os P3? Template/local? | Usuário pediu para verificar nos logs do codebase/sessões e validar: verificados nos logs `~/.kimi-code/sessions/wd_futebas-new-app_*/` e no código real de `main` `87c14c6`. Encontrados 9 citados em pareceres → **5 ainda presentes** viram **5 arquivos individuais `docs/arch/issues/p3-01..05-*.md`** (formato: título, severidade, descrição, passos de reprodução, comportamento esperado, comportamento atual, critérios de aceite e prompt) + índice no BACKLOG. Os 4 já corrigidos/sem defeito ficam documentados só na spike. P3-01..04 são absorvidas em histórias FUT correspondentes (marcadas para não duplicar); **P3-05** tem execução independente. |
| **Geral** (protótipo) | Há protótipo externo para consultar? | **Não há protótipo externo** (nem Figma/export HTML no repo). Referência é o **app/código atual** — incluindo o form inline `'Levar convidada (sem conta)'` existente (`jogo.html`) como referência visual/funcional adaptada para o modal de avulso mensal de B5. |

## 3. Contrato técnico, schema, fórmulas e validações para o Tech Lead

### 3.1 Delta exato de OpenAPI (FUT-19)

### Delta EXATO do OpenAPI (FUT-19 é a ÚNICA história que edita `docs/arch/openapi-slice1.yaml`)

Manter `openapi: 3.0.x` e o estilo atual do arquivo (`nullable: true`, `$ref` para `#/components/responses/...`, segurança `bearerAuth`). Não renomear nem remover nenhuma rota/schema anterior. Todas as novas rotas ficam sob `/api/...`, exigem `bearerAuth` e usam parâmetros `$ref: "#/components/parameters/TeamId"` (e `GameId` quando houver; adicionar `ExternalId` e `PaymentTaskId` e `AvulsoId` em `components.parameters` no mesmo formato de `TeamId`). Erros documentados usam `{ "error": { "code", "message" } }` via `components.responses`.

**1. `Team` e `CreateTeamRequest` e `AuthResult`:**
- `Team.required` passa a incluir `valorAvulsoCents` e `ballHolder` (além dos atuais). Properties novas:
  - `valorAvulsoCents: { type: integer, format: int64, minimum: 0 }`
  - `ballHolder: { $ref: "#/components/schemas/BallHolder", nullable: true }`
- `CreateTeamRequest.properties` adiciona `valorAvulsoCents: { type: integer, format: int64, minimum: 0, default: 0 }` (NÃO entra em `required`).
- Schema novo `BallHolder`: `type: object`, `required: [kind, id, name]`, properties `kind: { type: string, enum: [member, external] }`, `id: { type: string, format: uuid }` (userId quando `member`, externalId quando `external`), `name: { type: string }`.
- Schema novo `SetBallHolderRequest`: `type: object`, sem `required`, properties `userId: { type: string, format: uuid, nullable: true }`, `externalId: { type: string, format: uuid, nullable: true }`. Descrição: ambos omitidos ou `null` limpa o responsável; os dois preenchidos simultaneamente é `400 VALIDATION_ERROR`.
- Em `AuthResult` (ou schema equivalente que contém `expiresIn` na linha ~755), atualizar `expiresIn` para `description: Segundos de validade do access token (3600 = 1 hora)` e `example: 3600` (ou `default: 3600` sem quebrar exemplos).

**2. Ball holder:**
- `PATCH /api/teams/{teamId}/ball-holder` (tag `Teams`, `summary` em PT-BR indicando exclusividade de `presidente`/`tesoureira`):
  - Body obrigatório JSON `SetBallHolderRequest`. Respostas: `"200"` com schema `$ref` de `Team`; `"400"`, `"401"`, `"403"`, `"404"`, `"422"` (usar apenas refs de responses existentes; `422` = alvo não é membro ativo do time nem externo ativo do time — descrição explícita).

**3. Externos fixos do racha (A3):**
- Schemas novos:
  - `ExternalParticipant`: `required: [id, teamId, nickname, active, createdAt]`, properties `id` uuid, `teamId` uuid, `nickname` string, `active` boolean, `createdAt` date-time.
  - `ExternalsResponse`: `required: [externals]`, `externals` array items `$ref` `ExternalParticipant`.
  - `CreateExternalRequest`: `required: [nickname]`, `nickname` string `minLength: 2, maxLength: 80`.
- Rotas:
  - `GET /api/teams/{teamId}/externals` (todos os papéis com membership): `"200"` `ExternalsResponse` (somente externos `active = true`); `"401"`, `"403"`.
  - `POST /api/teams/{teamId}/externals` (todos os papéis com membership): body `CreateExternalRequest` → `"201"` `ExternalParticipant`; `"400"`, `"401"`, `"403"`, `"409"` (`409` código `EXTERNAL_EXISTS` para apelido duplicado case-insensitive entre ativos do mesmo racha).
  - `DELETE /api/teams/{teamId}/externals/{externalId}` (todos os papéis com membership): `"204"` sem body; `"401"`, `"403"`, `"404"` (`404` quando não existe, já inativo ou pertence a outro team).

**4. Mensalidades (`fees`):**
- `MonthlyFeeItem`:
  - `required` passa a ser `[userId, externalId, isExternal, name, role, amountCents, status, paidAt]`.
  - `userId` vira `{ type: string, format: uuid, nullable: true }`; `role` vira `{ type: string, enum: [presidente, tesoureira, membro], nullable: true }` (inline ou ref com nullable conforme formato do arquivo — garantir YAML válido; em OpenAPI 3.0 `$ref` com `nullable` ao lado não propaga em todos parsers, então para `role` usar inline `type: string, enum: [...], nullable: true` e `userId` inline).
  - Adicionar `externalId: { type: string, format: uuid, nullable: true }` e `isExternal: { type: boolean }` (descrição: `userId` preenchido/`isExternal=false` para membros; `externalId` preenchido/`isExternal=true`/`role=null`/`userId=null` para externos fixos).
- Em `/api/teams/{teamId}/monthly-fees/{userId}/settle`: **remover a chave `"422"`** das responses (absorve P3-03), mantendo `"200"`, `"400"`, `"401"`, `"403"`, `"404"`.
- Nova rota `POST /api/teams/{teamId}/monthly-fees/externals/{externalId}/settle` (somente `tesoureira`):
  - Body opcional JSON (aceita vazio) inline ou reutilizando `MonthlyFeeSettleRequest` (`month` opcional `YYYY-MM`). Resposta `"200"` inline object `required: [externalId, month, amountCents, status, paidAt]`: `externalId` uuid, `month` string, `amountCents` integer int64, `status` string `enum: [PAID]`, `paidAt` date-time. Responses permitidas SOMENTE: `"200"`, `"400"`, `"401"`, `"403"`, `"404"` (sem 422). Descrição: baixa idempotente preserva `paidAt` original; mensalidade de externo exige `external_id` ativo no time (se inativo após gerado e ainda PENDING, pode ter sido removida → `404`).

**5. Jogos/reservas (B2/B3):**
- `POST /api/teams/{teamId}/games/ensure-next` (qualquer papel com membership; body opcional vazio):
  - Resposta `"200"` inline object `required: [games]`, `games` array items `$ref` `#/components/schemas/Game`. Descrição detalhada: para `paymentFrequency='mensal'`, garante idempotentemente as 3 próximas ocorrências futuras de `weekday`+`startTime` e devolve os jogos futuros relevantes (ao menos os 3 garantidos, ordenados `startsAt ASC` — fixar contrato: devolve a lista dos 3 próximos jogos após garantir, `[games]` com até 3 itens ordenados; se weekday/startTime inválidos devolve `200 { "games": [] }` sem criar). Para `diaria`, NÃO persiste nada e devolve `200 { "games": [] }` (o cliente usa `GET /games?upcoming=true` e projeções locais). Para `mensal` com weekday/startTime inválidos devolve `200 { "games": [] }`. Erros: `"400"`, `"401"`, `"403"`.
  - Leitura de `proximos-jogos` em mensal (fixada): `ensure-next` devolve `200 { "games": [...] }` com os 3 próximos `Game` completos ordenados por `startsAt ASC` (criados ou reutilizados). O componente `proximos-jogos` (FUT-30) usa essa resposta diretamente (`slice(0, 2)` para exibir 2 cards) sem GET extra; após RSVP chama `ensure-next` novamente para recarregar do servidor. Fixar exatamente esse comportamento no OpenAPI e em FUT-26/FUT-30.
- `POST /api/teams/{teamId}/games/confirm-date` (SOMENTE `presidente` ou `tesoureira`):
  - Body obrigatório inline object `required: [startsAt]`, `startsAt: { type: string, format: date-time }`.
  - Resposta `"200"` com `$ref` `Game` (devolve o jogo recém-criado OU o já existente no mesmo `team_id` e `starts_at` — sempre HTTP `200`, sem duplicar, sem sobrescrever jogo existente). Erros: `"400"` (data inválida ou passada — `startsAt <= now` retorna `400 VALIDATION_ERROR`), `"401"`, `"403"` (`FORBIDDEN_ROLE` para `membro`), `"404"` (cross-team inexistente).

**6. Avulsos de jogo (B5 — racha mensal):**
- Schemas novos:
  - `GameAvulsoStatus`: string `enum: [PENDING, PAID]`.
  - `GameAvulso`: `required: [id, gameId, name, isFirstTime, amountCents, status, paidAt, createdAt]`; properties `id` uuid, `gameId` uuid, `name` string, `isFirstTime` boolean, `amountCents` integer int64 minimum 0, `status` `$ref GameAvulsoStatus`, `paidAt` `{ type: string, format: date-time, nullable: true }`, `createdAt` date-time.
  - `GameAvulsosResponse`: `required: [avulsos]`, `avulsos` array items `$ref GameAvulso`.
  - `CreateGameAvulsoRequest`: `required: [name]`, properties `name` string `minLength: 2, maxLength: 80`, `isFirstTime` boolean `default: false`.
  - `SettleGameAvulsoResponse`: `required: [id, gameId, amountCents, status, paidAt]`, `id` uuid, `gameId` uuid, `amountCents` integer int64, `status` string `enum: [PAID]`, `paidAt` date-time.
- Rotas:
  - `GET /api/teams/{teamId}/games/{gameId}/avulsos` (qualquer membro do time): `"200"` `GameAvulsosResponse` (`avulsos: []` quando nenhum; funciona para qualquer jogo pertencente ao time); `"401"`, `"403"`, `"404"` (jogo inexistente ou de outro time).
  - `POST /api/teams/{teamId}/games/{gameId}/avulsos` (qualquer membro do time, SOMENTE em racha `mensal`): body `CreateGameAvulsoRequest` → `"201"` `GameAvulso` (`amountCents` snapshot de `teams.valor_avulso_cents` no momento do insert); `"400"` (nome inválido), `"401"`, `"403"`, `"404"`, `"409"` (código `AVULSO_EXISTS` em duplicidade case-insensitive no mesmo jogo, OU `LIST_CLOSED` quando lista fechada 48h — descrever os 2 códigos no summary/description do 409), `"422"` (código `AVULSO_ONLY_MONTHLY` quando racha não é `mensal`, com cenário explícito — `422` documentado COM uso real).
  - `POST /api/teams/{teamId}/avulsos/{avulsoId}/settle` (**`presidente` OU `tesoureira`**, body opcional vazio): `"200"` `SettleGameAvulsoResponse` (idempotente, preserva `paidAt` original); `"401"`, `"403"` (membro comum recebe 403 `FORBIDDEN_ROLE`; cross-team 403/404), `"404"`. Sem `"422"`.

**7. Quitação por tarefa (A4):**
- Schemas novos:
  - `PaymentTaskKey`: string `enum: [lavar_coletes, costurar_coletes, levar_bola, sumula_caixa, outros]`.
  - `PaymentTaskTargetType`: string `enum: [member, external]`.
  - `PaymentTaskItem`: `required: [id, targetType, targetId, targetName, taskKey, taskLabel, note, confirmedBy, createdAt]` — `id` uuid, `targetType` `$ref PaymentTaskTargetType`, `targetId` uuid, `targetName` string, `taskKey` `$ref PaymentTaskKey`, `taskLabel` string, `note` string, `confirmedBy` uuid, `createdAt` date-time.
  - `PaymentTasksResponse`: `required: [items]`, `items` array items `$ref PaymentTaskItem`.
  - `CreatePaymentTaskRequest`: `required: [targetType, targetId, taskKey]`, properties `month` string pattern `^\\d{4}-\\d{2}$` (ou `example: "2027-01"` sem pattern complexo — usar `pattern: '^[0-9]{4}-(0[1-9]|1[0-2])$'` escapado corretamente no YAML com aspas simples), `gameId` uuid, `targetType` `$ref`, `targetId` uuid, `taskKey` `$ref`, `note` string `maxLength: 200`. Descrição: exatamente um de `month` ou `gameId` deve ser informado (senão `400`); `taskKey='outros'` exige `note` com 3..200 caracteres após trim (senão `400`); demais keys permitem `note` vazio.
- Rotas:
  - `GET /api/teams/{teamId}/payment-tasks` (qualquer membro): query params opcionais inline `month` (string `YYYY-MM`) e `gameId` (uuid) — exatamente um obrigatório na prática (`400` se ambos ou nenhum). Resposta `"200"` `PaymentTasksResponse`; `"400"`, `"401"`, `"403"`.
  - `POST /api/teams/{teamId}/payment-tasks` (**`presidente` ou `tesoureira`**): body `CreatePaymentTaskRequest` → **`"200"` `PaymentTaskItem`** (upsert idempotente por alvo+período: substitui tarefa/nota do mesmo alvo+período sem duplicar linha, sempre HTTP `200`). Erros: `"400"` (período ambíguo/formato ou `outros` sem nota válida), `"401"`, `"403"` (`FORBIDDEN_ROLE` para membro), `"404"` (gameId de outro team), `"422"` (código `TARGET_NOT_IN_TEAM` com cenário explícito: `targetId` não é membro ativo do time nem externo ativo do time).
  - `DELETE /api/teams/{teamId}/payment-tasks/{paymentTaskId}` (**`presidente` ou `tesoureira`**): `"204"` (idempotente — se ID não existir mas time for o do path, ou não existir globalmente, comportamento definido: `204` quando já inexistente e pertencente/ausente sem vazar cross-team? Para não vazar cross-team, definir: apaga filtrando por `team_id` e retorna **`204` sempre após checar membership e papel no `teamId` do path**, mesmo quando `paymentTaskId` não existe). Erros: `"401"`, `"403"`.


### 3.2 Schema da migration `004_lote5_home_racha_jogos.sql` (FUT-19)
- **`teams`:** adiciona `valor_avulso_cents integer NOT NULL DEFAULT 0` (`CHECK >= 0`), `ball_holder_user_id uuid NULL REFERENCES users(id)`, `ball_holder_external_id uuid NULL REFERENCES team_externals(id)` e CHECK com no máximo 1 não-nulo. Sem histórico de bola: estado atual sobrescrito no PATCH.
- **`team_externals` (9ª tabela de domínio):** `id` uuid PK, `team_id` FK `teams ON DELETE CASCADE`, `nickname text NOT NULL`, `active boolean NOT NULL DEFAULT true`, `created_by uuid NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`, `removed_at timestamptz NULL`. Índice único parcial `(team_id, lower(nickname)) WHERE active`.
- **`game_rsvps`:** adiciona `external_participant_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE` + índice único parcial `(game_id, external_participant_id) WHERE external_participant_id IS NOT NULL`. Linhas de externo usam `user_id = NULL`, `guest_name = nickname` — o CHECK `(user_id IS NULL) <> (guest_name IS NULL)` e o índice único de `lower(guest_name)` continuam valendo sem alteração. Código existente de `booking` (`COALESCE(users.name, game_rsvps.guest_name)`/`displayName` e `confirmedCount` de `status='confirmed'`) passa a contar/mostrar externos sem mudança de query.
- **`monthly_fees`:** `user_id` passa a `DROP NOT NULL`, adiciona `external_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE` e CHECK XOR (`user_id` XOR `external_id`), mais índice único parcial `(team_id, reference_month, external_id) WHERE external_id IS NOT NULL`. Mantido índice único atual de `(team_id, reference_month, user_id)` (NULLs não colidem em btree padrão do Postgres).
- **`game_avulsos` (10ª tabela de domínio):** `id` PK, `game_id` FK `game_sessions ON DELETE CASCADE`, `name text NOT NULL`, `is_first_time boolean NOT NULL DEFAULT false`, `amount_cents integer NOT NULL` (`>= 0`, snapshot de `teams.valor_avulso_cents`), `status text NOT NULL DEFAULT 'PENDING'` (`PENDING|PAID`), `paid_at timestamptz`, `paid_by uuid NULL REFERENCES users(id)`, `created_by uuid NOT NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`. Único por `(game_id, lower(name))`.
- **`payment_task_settlements` (11ª tabela de domínio):** `id` PK, `team_id` FK `teams`, `reference_month date NULL`, `game_id uuid NULL` FK `game_sessions`, `target_user_id uuid NULL` FK `users`, `target_external_id uuid NULL` FK `team_externals`, `task_key text` (CHECK 5 valores), `task_label text NOT NULL` (canônico do servidor), `note text NOT NULL DEFAULT ''`, `confirmed_by uuid NOT NULL` FK `users`, `created_at timestamptz NOT NULL DEFAULT now()`. CHECK XOR de período e de alvo + 4 índices únicos parciais (1 por combinação alvo+período).
- **Teto informal de tabelas:** convenção do slice MVP era ≤9 tabelas de domínio (7 da `002` → 8 com `monthly_fees` da `003` + 2 auth = 10 tabelas totais hoje). Com as 3 tabelas propostas acima vamos a **11 tabelas de domínio (13 totais com `users` e `refresh_tokens`)**. Justificativa técnica: unificar pagamento por tarefa dentro de `monthly_fees`/`charges` exigiria marcar `status='PAID'` sem dinheiro ou criar colunas de exclusão de saldo em duas tabelas financeiras (alto risco de regredir `SUM`/`paidCents`/`remainingCents` e `GenerateCharges`); unificar avulsos em `charges` violaria a invariante `SUM(charges) == rent` do diário. Por isso a recomendação do PO é **autorizar essas 3 tabelas isoladas neste incremento**. Tech Lead pode validar/rejeitar na revisão desta spike (decisão registrada antes de abrir FUT-19).

### 3.3 Fórmulas, regras e matriz RBAC consolidados

**Mensal (A1 + A3 externo):**
- `monthlyTargetCents = teams.rent_amount_cents` (valor cheio total informado uma vez — remover multiplicação por `GamesInMonth`).
- Geração inicial do mês: conjunto `U` = memberships do time (`user_id`) + `team_externals` ativos (`external_id`); `n = |U|`, `base = floor(monthlyTargetCents / n)`, `rem = monthlyTargetCents % n`; primeiros `rem` na ordem determinística recebem `base+1` e os demais `base` (`SUM` exato = meta). Divisor de exibição `baseAmountCents = floor(monthlyTargetCents / nAtual)` quando `nAtual > 0`.
- Mês já gerado: linhas existentes nunca alteradas; participante adicionado depois recebe `baseAmountCents` vigente. `paidCents` = `SUM(amount_cents)` de `monthly_fees` `status='PAID'` do `(team_id, reference_month)` **incluindo linhas de ex-membros/externos removidos** (P3-02). `remainingCents = max(0, monthlyTargetCents - paidCents)`.
- Remoção de externo: soft-delete `active=false`, RSVPs futuros passam a `declined`, linhas `monthly_fees` `PENDING` do externo são apagadas e `PAID` preservadas.

**Pagamento por tarefa (A4):** overlay puro na UI — não muda `status` de `monthly_fees`/`charges` nem grava `ledger_entries`. Se linha tem `paymentTask` ativo e não tem `PAID` em dinheiro → mostra `Pago via tarefa` e esconde cobrar/baixa; `Desfazer` apaga linha em `payment_task_settlements` e volta estado real.

**Avulso mensal (B5):** `amountCents` = snapshot de `teams.valor_avulso_cents` no insert (aceita `0` → exibe `R$ 0,00`); total não altera `monthlyTargetCents` nem `remainingCents`. Baixa por presidente ou tesoureira em `game_avulsos` apenas.

**Matriz de permissões por papel no racha ativo:**

| Ação | Membro (`membro`) | Presidente (`presidente`) | Tesoureira (`tesoureira`) | Observação |
|---|---|---|---|---|
| Ver Detalhe do racha / quem está com a bola | Sim | Sim | Sim | Todos os papéis leem |
| Editar quem está com a bola (`PATCH ball-holder`) | Não (UI oculta / API 403) | Sim | Sim | Alvo deve ser membro do time ou externo ativo |
| Adicionar / remover externo fixo (`/externals`) | Sim | Sim | Sim | Qualquer membro; soft-delete na remoção |
| Abrir `ensure-next` / garantir jogos mensais | Sim | Sim | Sim | Qualquer membro; idempotente |
| Confirmar data projetada diária (`confirm-date`) | Não (API 403) | Sim | Sim | Cria `game_session` idempotente |
| Confirmar presença `Vou comparecer` (só 1º jogo persistido) | Sim | Sim | Sim | Respeita `listClosed` 48h; `Não vou` sempre permitido |
| Cobrar / copiar mensagem na linha (ícones `HandCoins`/`Copy`) | Não | Sim (só `PENDING`) | Sim (só `PENDING`) | Link sem telefone; visível só em `PENDING` |
| Dar baixa mensalidade em dinheiro (membro ou externo) | Não | Não | Sim (só `PENDING`) | Regra financeira de FUT-14 preservada |
| Confirmar / desfazer pagamento por tarefa | Não | Sim | Sim | Só registro isolado; não muda saldo |
| Adicionar avulso B5 em jogo mensal | Sim | Sim | Sim | Só mensal; 48h `listClosed` bloqueia (assunção) |
| Dar baixa em avulso (`avulsos/{id}/settle`) | Não (API 403) | Sim | Sim | **Presidente ou tesoureira** (diferente da mensalidade!) |
| Sortear times (`SortearTimes`) | Sim | Sim | Sim | Local no modal, qualquer papel, mensal e diário |


### 3.4 Validações técnicas solicitadas ao Tech Lead (estratégias a confirmar antes de liberar implementação)

Estas são as escolhas técnicas recomendadas, já alinhadas funcionalmente com o usuário, que o Tech Lead deve **validar explicitamente** ao revisar esta spike (mudanças de arquitetura que alterem campo/rota exigem atualizar FUT-19 ANTES do Lote 2):

1. **Geração das próximas reservas (B2/B3) — recomendação:** on-access síncrono no backend (`POST .../games/ensure-next`) em vez de job cron externo. Usar transação com `pg_advisory_xact_lock(hashtext(team_id))` + dedup por `team_id` e `starts_at` (evita corrida de múltiplos usuários abrindo a aba e não depende de índice único que quebraria com duplicatas legadas). Fuso `America/Bahia` para converter `weekday`+`startTime` em `starts_at`, `closes_at = starts_at - 48h`. **Sem fallback de datas fictícias:** se `weekday` ou `startTime` estiver vazio/inválido, retorna `200 { games: [] }` sem criar (diferente do `GamesInMonth` que tinha fallback 4 só para contagem). Diário fica propositalmente sem auto-persistência (projeção + `confirm-date` do gestor). *Confirmar se Tech Lead concorda com `ensure-next` retornando os 3 `Game` completos no mensal (o front exibe `slice(0, 2)`).*

2. **Modelo de presença do externo fixo (A3) — recomendação:** reutilizar `game_rsvps` com `user_id=NULL`, `guest_name=nickname` e nova coluna `external_participant_id` em vez de relaxar o CHECK de XOR de `game_rsvps` ou criar subqueries em todas as contagens de RSVP. *Confirmar tratamento de colisão de apelido com uma `guest_name` avulsa homônima existente no mesmo jogo (prompt FUT-25 orienta vincular apenas quando `user_id IS NULL` e `external_participant_id` livre).*

3. **Controle de quitação por tarefa (A4) — recomendação:** tabela própria `payment_task_settlements` + overlay de UI, mantendo `monthly_fees.status='PENDING'` e `charges` intactos. *Confirmar que Tech Lead aprova relaxar teto informal de tabelas de domínio de 8 para 11 (ver §3.2).*

4. **Método de sorteio (B4) — recomendação:** Fisher–Yates local com RNG injetável, sem persistência em banco, grupos `floor(n/k)` + grupo único `Próximo`, template fixo via `wa.me/?text=`. *Sem validação de nível/habilidade (não existe no schema e usuário escolheu aleatório puro).*

5. **Token C2 (TTL 1h + interceptor `/api`):** access token = `1h` / `ExpiresIn=3600`, refresh `7d` com rotação inalterada. Interceptor passa a interceptar `/api/`, sobrescrevendo via `setHeaders` o Bearer manual que services atuais colocam (`team-api.service.ts` etc. não precisam ser reescritos), e faz refresh single-flight 1x em 401. *Validar que o efeito colateral é positivo e seguro para endpoints `/api` protegidos (não há rotas públicas sob `/api` hoje — conferir `main.go` em revisão) e que `expireSession` não faz POST recursivo para `/auth/logout` (para não loopar em 401).*

6. **Impacto retroativo de A1 em rachas mensais já cadastrados:** rachas mensais existentes cujo `rent_amount_cents` foi digitado como valor por jogo (ex.: R$ 200 sendo aluguel por pelada 4x no mês) passarão a ter meta de **novos meses** igual a R$ 200 cheios (meses já gerados não mudam). Decisão funcional do usuário ("valor cheio total da quadra"), mas sem tela de edição de racha hoje para corrigir o número de rachas antigos — Tech Lead deve decidir se comunica o impacto ou abre issue futura de edição de `rent_amount_cents`.

7. **Assunções finas registradas (podem ser confirmadas com um OK do Tech Lead/produto sem nova reunião):**
   - Remover externo fixo A3 pode ser feito por **qualquer membro** (usuário escolheu que qualquer membro adiciona e não restringiu remoção; se preferir restringir remoção a gestão, ajustar FUT-25 antes do merge de FUT-19 no OpenAPI).
   - Adicionar avulso B5 em jogo com **lista fechada 48h** retorna `409 LIST_CLOSED` (espelha o form de convidada atual; usuário optou por manter 48h na presença).
   - Bola `'quem tá com a bola'` começa com section colapsada **recolhida** e section posicionada entre o card de resumo e a lista de membros.
   - Label canônico do servidor para `sumula_caixa` é exatamente `"Fazer a lista / súmula ou levar o caixa"` (label escolhida na opção de multiselect do brainstorm).

## 4. Lotes paralelizáveis, worktrees, Sessões A/B/C e portões de merge

| Lote | Histórias (agentes) | Dependências de merge prévio na `main` local | Paralelismo e disjunção |
|---|---|---|---|
| **Lote 1** | **FUT-19** (`go-developer`), **FUT-20** (`frontend-angular`), **FUT-21** (`frontend-angular`), **FUT-22** (`go-developer`), **FUT-23** (`frontend-angular`) | Nenhuma (após commitar os docs deste plano e a seção do BACKLOG na `main` local, com `git add` explícito e sem incluir `Cronograma-Futebas-14-dias.md`). | 5 em paralelo (todos disjuntos) |
| **Lote 2** | **FUT-24** (`go-developer`), **FUT-25** (`go-developer`), **FUT-26** (`go-developer`), **FUT-27** (`go-developer`), **FUT-28** (`frontend-angular`), **FUT-29** (`frontend-angular`), **FUT-30** (`frontend-angular`), **FUT-31** (`frontend-angular`) | **FUT-19** mergeada (contrato OpenAPI e migration 004 na base). Sub-pastas Angular novas de FUT-28..31 são independentes das integrações. | 8 elegíveis entre si — arquivos disjuntos (recomendação operacional de teto de 4–5 worktrees simultâneas por CPU/RAM; rodar em sub-ondas dentro do lote apenas na mesma base com FUT-19 mergeada). |
| **Lote 3** | **FUT-32** (`go-developer`), **FUT-33** (`frontend-angular`), **FUT-34** (`frontend-angular`) | **FUT-32:** FUT-19, FUT-27. **FUT-33:** FUT-19. **FUT-34:** FUT-19, FUT-21, FUT-24, FUT-25, FUT-28 (e recomendado FUT-20 já mergeada como baseline). | 3 em paralelo (arquivos disjuntos; só FUT-32 toca `main.go` neste lote). |
| **Lote 4** | **FUT-35** (`frontend-angular`), **FUT-36** (`frontend-angular`) | **FUT-35:** FUT-19, FUT-29, FUT-32, FUT-34 mergeadas. **FUT-36:** FUT-20, FUT-27, FUT-30, FUT-31, FUT-34 mergeadas (FUT-34 garante `app.spec.ts` já ajustado antes). | 2 em paralelo (FUT-35 proibida de tocar `app.spec.ts`/`jogo`; FUT-36 proibida de tocar `rachas/*`). |
| **Lote 5 (final serial)** | **P3-05** (`frontend-angular`) | **FUT-34 e FUT-35** mergeadas (arquivo `rachas.ts` estável; recomendado também após merge da integração Jogos FUT-36 para smoke final completo). | Nenhuma (serial final em `rachas.ts`). Sessão/worktree própria usando o prompt de `docs/arch/issues/p3-05-trava-settling-reload.md` com `--agent frontend-angular`. |

### Verificação de disjunção de arquivos dentro de cada lote
Validada programaticamente na geração deste pacote documental (ver seção 7 de verificação abaixo): nenhum par de histórias marcadas como paralelas compartilha arquivo ou diretório permitido. Pontos sensíveis e como foram isolados:

- **`gateway/cmd/api/main.go`:** em Lote 1, só FUT-19 toca (apenas `newPool`); FUT-22 não toca. Em Lote 2, **somente FUT-27** toca (`domainRegistrars` + imports e teste 401 em `main_test.go`); FUT-24 (`fees/**`), FUT-25 (`team/**`) e FUT-26 (`booking/**`) registram suas rotas nos `RegisterRoutes` de pacotes já montados — sem `main.go`. Em Lote 3, **somente FUT-32** toca `main.go`/`main_test.go` e depende de FUT-27 já mergeada.
- **`gateway/internal/team/`:** FUT-19 (Lote 1) edita; FUT-25 (Lote 2) edita depois de FUT-19 mergeada. Não correm juntas.
- **`gateway/internal/fees/` e `booking/`:** cada uma tem 1 única história Go proprietária no Lote 2 (FUT-24 e FUT-26 respectivamente), isoladas. A4 backend ficou em pacote novo `paymenttasks/` (FUT-32) para não colidir com FUT-24.
- **OpenAPI:** editado **exclusivamente por FUT-19**. Nenhuma outra história (nem P3 isolada após merge) edita `openapi-slice1.yaml`.
- **`rachas.ts` / `summary/` / `create-racha-form/` / subpastas:**
  - Lote 1: FUT-21 toca só `charge-button/**`, sem overlap com ninguém. FUT-20 toca só `features/jogo` raiz e label do shell, sem overlap.
  - Lote 2: FUT-28 cria `racha-detail/**` e FUT-29 cria `task-payment/**` (pastas irmãs disjuntas, sem tocar `rachas.ts`); FUT-30 cria `proximos-jogos/**` e FUT-31 cria `sortear-times/**` (não tocam `jogo.ts`).
  - Lote 3: FUT-33 toca `create-racha-form/**` e `team.model.ts` (`valorAvulsoCents?`), enquanto FUT-34 toca `rachas.ts`/`summary/**`/`app.spec.ts` — disjuntas.
  - Lote 4: FUT-35 toca `rachas.ts`/`summary/task-overlay*` e **proíbe `app.spec.ts`**; FUT-36 cria `jogo/avulsos/**`, integra `jogo.ts/html/css` e é a **única dona de `app.spec.ts`**, que contém flush defensivo em `afterEach` de requests residuais (`/payment-tasks`, `/externals`, `/ensure-next`, `/avulsos`) para absorver o carregamento assíncrono de `payment-tasks` de FUT-35 na branch integrada.
  - Lote 5: P3-05 roda sozinha em `rachas.ts` após FUT-35 mergeada (e recomendado após FUT-36 para rodar smoke completo final).

### Mapeamento para Sessões A/B/C e exemplo de comandos
- **Sessão A (Angular / frontend):** executa em worktrees Angular as histórias `frontend-angular` de cada lote conforme dependências mergeadas.
- **Sessão B (Backend Go / contrato):** executa `go-developer` (`gateway/**` e OpenAPI em FUT-19).
- **Sessão C (server-side WhatsApp):** continua **não existente** — WhatsApp segue 100% deep link client-side sem telefone. Sorteio também é client-side (local).
Exemplos (na raiz do repo após commit do plano e merge das dependências indicadas na tabela):
```bash
# Lote 1 (5 paralelas):
kimi -w fut-19-contrato-lote5 --agent go-developer   # FUT-19 (prompt completo em docs/arch/issues/fut-19-contrato-openapi-migration004-team.md)
kimi -w fut-20-jogos-limpeza-b1 --agent frontend-angular   # FUT-20 (prompt completo em docs/arch/issues/fut-20-b1-rename-jogos-e-limpeza-sections.md)
kimi -w fut-21-icones-charge-button --agent frontend-angular   # FUT-21 (prompt completo em docs/arch/issues/fut-21-a4-icones-charge-button.md)
kimi -w fut-22-token-ttl-1h --agent go-developer   # FUT-22 (prompt completo em docs/arch/issues/fut-22-c2-access-token-1h-backend.md)
kimi -w fut-23-interceptor-api-expiracao --agent frontend-angular   # FUT-23 (prompt completo em docs/arch/issues/fut-23-c2-interceptor-api-e-sessao-expirada.md)
```

### Portões de QA e merge entre lotes
1. Cada história roda seus comandos de aceite na worktree (`go vet ./... && go test ./... && go build ./...` ou `npm run test:run && npm run build`). Com Postgres disponível via `docker compose`, rodar adicionalmente testes SQL de domínio alterados com `TEST_DATABASE_URL` sem substituir nem apagar volumes do usuário (usar banco/schema descartável ou compose dedicado).
2. Invocar `qa-reviewer` (perfil existente `.kimi-code/agents/qa-reviewer.md`) por worktree antes do merge, verificando diff contra OpenAPI e Arquivos permitidos, sem editar arquivos. P0/P1 bloqueiam; P2/P3 são registrados (novos P3 encontrados seguem mesmo formato individual em `docs/arch/issues/`).
3. Merge `--no-ff` de todas as histórias de um lote na `main` local pelo Tech Lead/humano, resolvendo apenas conflitos triviais previstos (mocks em `app.spec.ts` ou imports) quando houver — depois de cada merge de lote, rodar **suite completa Go e Angular na `main` local** antes de liberar o lote seguinte.
4. Após merge do Lote 5 (P3-05), executar **smoke manual/E2E local assistido** (Postgres compose + `go run ./cmd/api` + `npm start` com proxy) cobrindo: racha mensal criado com valor cheio R$ 800 e 2 externos (cota por pessoa = meta ÷ (membros+externos), sem ×4/×5), quem tá com a bola editado por pres/tes, externo convidado por `UserPlus` e cobrado por `HandCoins`, pagamento por tarefa confirmado/desfeito mantendo `quantoFalta` idêntico, Jogos mensal garantindo 3/exibindo 2 e presença só no 1º, sorteio k=5 gerando Próximo com lembrete e texto WhatsApp, avulso B5 adicionado/baixado por presidente e tesoureira, diário mantendo form e projetando 2 datas confirmadas pelo gestor, e token access 1h com refresh em `/api`. Registrar evidências nas 3 categorias (executado e testado / escrito mas não executado / bloqueado por dependência externa) sem inventar execução.

## 5. Issues de P3 — investigação forense, validação e arquivo por issue

### 5.1 Como a informação foi encontrada e validada
O usuário relatou que durante sessões de teste houve log informando P3 e pediu para verificar e validar no codebase. Buscamos em:
- Logs de sessões Kimi do projeto em `/home/fedora/.kimi-code/sessions/wd_futebas-new-app_bdd4a828c5d5/` (`wire.jsonl` de main e subagentes, `tasks/*/output.log`, `.squad-logs/*.log` das worktrees). Sessão atual foi excluída da busca.
- Branches/worktrees Git (`git worktree list`, todas as branches locais `fut-*` estão 0 commits à frente de `main` — todos os merges já entraram). Não há relatórios `.md` de QA versionados fora dos logs; os P3 estavam nos pareceres de `qa-reviewer` e no texto final do orquestrador.
Fonte do log principal lembrado pelo usuário: texto final do orquestrador em `.../session_3e9c78e5-d1ad-4474-9bf6-d240f8e378a7/agents/main/wire.jsonl` (`2026-12-29 06:49:05`): *"Achados P3 não bloqueantes registrados: na FUT-18, a trava settlingUserId é liberada antes do GET de recarga terminar... nas anteriores, erro de form sem .touched() na FUT-15 e detalhes documentais já aceitos pelo QA nas FUT-13/16."* A investigação forense mostrou que esse resumo **omitiu** o P3 de `paidCents` da FUT-14 (cortado por `tail -n 6` na execução do QA) e outros P3 de pareceres. Ao todo, pareceres oficiais citaram **9 itens P3**; **4 não são bugs abertos** e **5 continuam presentes** no código atual `87c14c6` (conferidos por leitura direta dos arquivos atuais).

### 5.2 Os 5 P3 válidos e presentes (1 issue individual criada para cada)

| ID | Título | Arquivo individual | Onde/linha atual | Execução nos lotes |
|---|---|---|---|---|
| `P3-01` | 401 em `/api/**` cai em erro genérico sem tentar refresh de token | `docs/arch/issues/p3-01-401-api-sem-refresh.md` | `app/src/app/core/auth/auth.interceptor.ts:18-21` define `isProtectedAuthRoute = path.startsWith('/auth/') && ...` e faz `if (!isProtectedAuthRoute) return next... | Absorvida por **FUT-23** (não duplicar) |
| `P3-02` | `paidCents` de `monthly-fees` omite mensalidade paga de quem saiu do time | `docs/arch/issues/p3-02-paidcents-omite-ex-membro.md` | `gateway/internal/fees/repository.go:110-116` parte de `memberships m` com `LEFT JOIN monthly_fees` e `:127-130` acumula `res.PaidCents` iterando apenas os iten... | Absorvida por **FUT-24** (não duplicar) |
| `P3-03` | OpenAPI documenta resposta `422` em settle de mensalidade que o backend nunca emite | `docs/arch/issues/p3-03-openapi-422-settle-sem-uso.md` | `docs/arch/openapi-slice1.yaml:360` (posição atual em `main` `87c14c6`; era `:332` na época da FUT-13) contém `"422": { $ref: "#/components/responses/Unprocessa... | Absorvida por **FUT-19** (não duplicar) |
| `P3-04` | Erro de validação de `paymentDueDay` aparece sem `.touched()` no formulário de criar racha | `docs/arch/issues/p3-04-paymentdueday-erro-sem-touched.md` | `app/src/app/features/rachas/create-racha-form/create-racha-form.html:25` contém `@if (createForm.paymentDueDay().invalid()) {`, divergindo de `:6` e `:55` que ... | Absorvida por **FUT-33** (não duplicar) |
| `P3-05` | Trava `settlingUserId` é liberada antes do GET de recarga da baixa terminar | `docs/arch/issues/p3-05-trava-settling-reload.md` | `app/src/app/features/rachas/rachas.ts:162-167` (posição em `main` `87c14c6`; linhas exatas devem ser relidas pois FUT-34/35 podem ter deslocado algumas linhas)... | **Sessão própria (Lote 5)** |

#### P3-01 — resumo técnico verificável
- **Arquivo completo (título, descrição, passos, esperado/atual, critérios e prompt):** `docs/arch/issues/p3-01-401-api-sem-refresh.md`.
- **Reprodução:** Autenticar no app (ou configurar tokens de teste com `accessToken` expirado/inválido e `refreshToken` válido em `STORAGE_KEYS.authTokens`). / Abrir uma tela que chama `/api/...` (ex.: Home → aba Racha, que chama `GET /api/teams` e `GET /api/teams/{id}/...`). / Observar a sequência de requisições HTTP: ocorre `GET /api/...` com Bearer expirado → API responde `401 UNAUTHORIZED` (`"Sessão inválida ou expirada."`). / Verificar se o cliente chama `POST /auth/refresh`: hoje NÃO chama — a feature mostra seu estado de erro genérico (`Não foi possível carregar...`) mesmo tendo refresh token válido.
- **Esperado vs atual:** Esperado: Requisições `/api/**` passam pelo tratamento centralizado do interceptor: anexam/atualizam `Authorization: Bearer`, e em `401` (não repetida ainda) acionam `AuthService.refresh()` single-flight e repetem a requisição original 1 vez com o novo token. Só limpam a sessão e voltam ao `<app-login/>` (com aviso de sessão expirada, conforme C2) se o refresh falhar ou a repetição continuar 401. Atual: `app/src/app/core/auth/auth.interceptor.ts:18-21` define `isProtectedAuthRoute = path.startsWith('/auth/') && ...` e faz `if (!isProtectedAuthRoute) return next(req);`. `app/src/app/core/team/team-api.service.ts:22-25` só monta `Authorization: Bearer ${auth.getAccessToken()}` manualmente sem tratar 401.

#### P3-02 — resumo técnico verificável
- **Arquivo completo (título, descrição, passos, esperado/atual, critérios e prompt):** `docs/arch/issues/p3-02-paidcents-omite-ex-membro.md`.
- **Reprodução:** Com Postgres de teste (`TEST_DATABASE_URL`), criar time mensal e membros A (tesoureira) e B; gerar as mensalidades do mês. / Dar baixa manual (`POST .../monthly-fees/{B}/settle`) na mensalidade de B → `paidCents` passa a incluir `amount_cents` de B. / Remover a linha de B em `memberships` direto via SQL (`DELETE FROM memberships WHERE team_id=$1 AND user_id=$2`). / Chamar de novo `GET .../monthly-fees` e observar `paidCents` e `remainingCents`.
- **Esperado vs atual:** Esperado: `paidCents` reflete `COALESCE(SUM(amount_cents), 0)` de todas as linhas `monthly_fees` com `status = 'PAID'` para aquele `(team_id, reference_month)`, independentemente de a pessoa continuar ou não em `memberships` (e idem para `fees`/histórico não sumir silenciosamente — no mínimo o total `paidCents`/`remainingCents` deve ser calculado direto da tabela `monthly_fees`). Atual: `gateway/internal/fees/repository.go:110-116` parte de `memberships m` com `LEFT JOIN monthly_fees` e `:127-130` acumula `res.PaidCents` iterando apenas os itens desse JOIN; `:137` calcula `RemainingCents` sobre esse valor incompleto.

#### P3-03 — resumo técnico verificável
- **Arquivo completo (título, descrição, passos, esperado/atual, critérios e prompt):** `docs/arch/issues/p3-03-openapi-422-settle-sem-uso.md`.
- **Reprodução:** Ler em `docs/arch/openapi-slice1.yaml` (bloco atual por volta da linha 360) a lista `responses` de `/api/teams/{teamId}/monthly-fees/{userId}/settle`: contém `"422": { $ref: "#/components/responses/Unprocessable" }`. / Buscar em `gateway/internal/fees/` o código de status `422` / `http.StatusUnprocessableEntity`: `service.go` e `handler.go` retornam `400` para parâmetro inválido e `403` para papel — nenhum fluxo de negócio retorna `422`. / Confirmar via chamada real/teste com `month: "mês-errado"` ao endpoint: resposta HTTP é `400`, não `422`.
- **Esperado vs atual:** Esperado: OpenAPI para esse `settle` documenta exatamente os códigos HTTP emitidos pelo backend (`200`, `400`, `401`, `403`, `404`), sem `422` órfão (ou com cenário real — como não há cenário, remover `422`). Atual: `docs/arch/openapi-slice1.yaml:360` (posição atual em `main` `87c14c6`; era `:332` na época da FUT-13) contém `"422": { $ref: "#/components/responses/Unprocessable" }` dentro de `POST /api/teams/{teamId}/monthly-fees/{userId}/settle`. Em `gateway/internal/fees/service.go` e `handler.go` os erros de entrada retornam apenas `400`.

#### P3-04 — resumo técnico verificável
- **Arquivo completo (título, descrição, passos, esperado/atual, critérios e prompt):** `docs/arch/issues/p3-04-paymentdueday-erro-sem-touched.md`.
- **Reprodução:** Renderizar `<app-create-racha-form>` e selecionar Periodicidade = `'Mensal'` (`paymentFrequency = 'mensal'`). / Localizar o input `#team-payment-due-day` (default `'10'`). / Limpar o valor ou digitar `'0'`/`'29'` disparando apenas evento `input` (sem `blur`/`focusout` e sem clicar em submit). / Observar que `.field-error` já está visível no DOM imediatamente durante a edição, enquanto `name`/`rentAmount` só mostram após touched.
- **Esperado vs atual:** Esperado: Erro de `paymentDueDay` só é renderizado quando `createForm.paymentDueDay().touched() && createForm.paymentDueDay().invalid()`, e uma tentativa de submit inválido marca o campo/form touched para que a mensagem apareça e o POST seja bloqueado. Atual: `app/src/app/features/rachas/create-racha-form/create-racha-form.html:25` contém `@if (createForm.paymentDueDay().invalid()) {`, divergindo de `:6` e `:55` que usam `.touched() && .invalid()`.

#### P3-05 — resumo técnico verificável
- **Arquivo completo (título, descrição, passos, esperado/atual, critérios e prompt):** `docs/arch/issues/p3-05-trava-settling-reload.md`.
- **Reprodução:** Autenticar como `tesoureira` de racha `mensal` com pelo menos 2 membros `PENDING` (A e B) e abrir aba Racha da Home. / Em teste com `HttpTestingController` (ou DevTools com network throttling): clicar `'Dar baixa'` na linha de A. / Responder `200` ao `POST /api/teams/{teamId}/monthly-fees/{userIdA}/settle`, e NÃO responder imediatamente o `GET /api/teams/{teamId}/monthly-fees` subsequente de recarga (deixá-lo pendente). / Inspecionar os botões `'Dar baixa'` no DOM nesse instante: hoje estão com `disabled === false` (trava liberada antes do GET terminar).
- **Esperado vs atual:** Esperado: A trava visual da baixa permanece ativa (`settlingUserId()` não-nulo ou flag equivalente de recarga mantendo todos os botões `'Dar baixa'` desabilitados) até que a recarga GET pós-baixa realmente conclua com a resposta nova do servidor (ou falhe com tratamento de erro). Só depois disso a linha reflete o estado do servidor e os botões são reabilitados (as linhas agora `PAID` já não exibem botão). Atual: `app/src/app/features/rachas/rachas.ts:162-167` (posição em `main` `87c14c6`; linhas exatas devem ser relidas pois FUT-34/35 podem ter deslocado algumas linhas) executa `this.summaryResource.reload();` dentro do `try` e `this.settlingUserIdState.set(null)` em `finally` assim que o POST resolve, sem esperar o GET do resource concluir. `rachas.html` usa `[disabled]="settlingUserId() !== null"` no botão de baixa.

### 5.3 Os outros 4 itens citados como P3 em pareceres — validados como resolvidos ou não-bugs (sem issue aberta)
| Achado citado como P3 | Onde foi citado | Validação em `main` (`87c14c6`) e evidência | Conclusão |
|---|---|---|---|
| FUT-02 parsing ambíguo de `"20.000"` → 2000 centavos | QA FUT-02, `session_cbe1da84-...` (`2026-12-28 10:25`) | Worktree não estava commitada no momento do QA; commit final `24a29f0` já incluiu `thousandsOnly = /^\d{1,3}(\.\d{3})+$/`. Hoje em `create-racha-form.ts:33-42` `'20.000'` vira `2_000_000` centavos; teste explícito em `jogo-create.spec.ts:81`. | **Já corrigido e mergeado** — não criar issue de código. |
| FUT-11/12 `CreateRachaFormModel` e `INITIAL_CREATE_MODEL` sem `export` | QA FUT-11/12, `session_c922d900-...` (`2026-12-28 19:29`) | Commit `8941cfd` (FUT-15, merge `9f38922`) já adicionou `export` aos dois símbolos — confirmado em `create-racha-form.ts:9` e `:21`. | **Já corrigido e mergeado** — não criar issue aberta. |
| FUT-16 `firstValueFrom` não aborta HTTP antigo | QA FUT-16, `session_80ddc635-...` (`2026-12-29 04:38`) | Próprio parecer classificou como `P3 informativo` afirmando que `resource()` descarta resultados de `params` obsoletos e **não há sobrescrita por corrida**. Código atual usa `resource` com params (`rachas.ts:89-107`) e não apresenta defeito funcional reproduzível. | **Nota informativa sem defeito de código** — não criar issue executável. |
| FUT-18 relatório de smoke em 3 categorias não fornecido na sessão de QA | QA FUT-18, `session_ab015da0-...` (`2026-12-29 05:13`) | Não é bug de código. O worker produziu relatório nas 3 categorias (`session_b3ad290d-...`), que o orquestrador não repassou ao QA. Depois do merge `87c14c6`, o orquestrador rodou smoke HTTP real contra API Go e Postgres descartável (`session_3e9c78e5-...`, `2026-12-29 06:48:43`) com `=== SMOKE HTTP REAL CONCLUÍDO COM SUCESSO ===` e 23 linhas `: OK` (o texto do agente disse "28 checks"; o log literal tem 23 — discrepância apenas verbal de contagem, todos os checks do script passaram). | **Lacuna de handoff de QA resolvida por evidência posterior** — smoke manual em navegador segue pendência operacional a executar no portão final (§4), não issue P3 de bug. |

### 5.4 Notas de raciocínio (`think`) de subagentes que NÃO viraram P3 em parecer oficial
Para completude, os logs contêm hipóteses consideradas pelo próprio revisor e descartadas do parecer final: `decodeBody` >1MB retornando 400 em vez de 413 (em `team/handler.go`), UUID sem `encodeURIComponent` (descartado pelo próprio revisor), `settleError` não limpo ao trocar de racha (`rachas.ts:79` — "very minor P3 not required", **não incluído nas 5 issues** porque usuário optou formalmente pelos **5 P3 válidos oficiais**; fica registrado aqui caso o Tech Lead queira abrir issue extra futura de UX) e `imports: []` em FUT-17 (descartado; parecer oficial declarou zero achados). Nenhum desses é tratado como P3 oficial aberto neste lote.

## 6. Índice de todos os prompts e issues gerados

### 6.1 Prompts por história FUT-19 a FUT-36
| ID | Arquivo de prompt completo | Agente | Worktree (`kimi -w ...`) | Depende de | Paralela com |
|---|---|---|---|---|---|
| `FUT-19` | `docs/arch/issues/fut-19-contrato-openapi-migration004-team.md` | `go-developer` | `fut-19-contrato-lote5` | nenhuma | FUT-20, FUT-21, FUT-22, FUT-23 |
| `FUT-20` | `docs/arch/issues/fut-20-b1-rename-jogos-e-limpeza-sections.md` | `frontend-angular` | `fut-20-jogos-limpeza-b1` | nenhuma | FUT-19, FUT-21, FUT-22, FUT-23 |
| `FUT-21` | `docs/arch/issues/fut-21-a4-icones-charge-button.md` | `frontend-angular` | `fut-21-icones-charge-button` | nenhuma | FUT-19, FUT-20, FUT-22, FUT-23 |
| `FUT-22` | `docs/arch/issues/fut-22-c2-access-token-1h-backend.md` | `go-developer` | `fut-22-token-ttl-1h` | nenhuma | FUT-19, FUT-20, FUT-21, FUT-23 |
| `FUT-23` | `docs/arch/issues/fut-23-c2-interceptor-api-e-sessao-expirada.md` | `frontend-angular` | `fut-23-interceptor-api-expiracao` | nenhuma | FUT-19, FUT-20, FUT-21, FUT-22 |
| `FUT-24` | `docs/arch/issues/fut-24-a1-fees-rateio-mensal-externos.md` | `go-developer` | `fut-24-fees-a1-externos` | FUT-19 | FUT-25, FUT-26, FUT-27, FUT-28, FUT-29, FUT-30, FUT-31 |
| `FUT-25` | `docs/arch/issues/fut-25-a3-externals-crud-e-presenca-go.md` | `go-developer` | `fut-25-externals-crud-presenca` | FUT-19 | FUT-24, FUT-26, FUT-27, FUT-28, FUT-29, FUT-30, FUT-31 |
| `FUT-26` | `docs/arch/issues/fut-26-b2-b3-booking-reservas-go.md` | `go-developer` | `fut-26-booking-ensure-next` | FUT-19 | FUT-24, FUT-25, FUT-27, FUT-28, FUT-29, FUT-30, FUT-31 |
| `FUT-27` | `docs/arch/issues/fut-27-b5-avulsos-backend-go.md` | `go-developer` | `fut-27-avulsos-backend` | FUT-19 | FUT-24, FUT-25, FUT-26, FUT-28, FUT-29, FUT-30, FUT-31 |
| `FUT-28` | `docs/arch/issues/fut-28-a2-racha-detail-bola-e-externos-ui.md` | `frontend-angular` | `fut-28-racha-detail-ui` | FUT-19 | FUT-24, FUT-25, FUT-26, FUT-27, FUT-29, FUT-30, FUT-31 |
| `FUT-29` | `docs/arch/issues/fut-29-a4-modal-pagamento-por-tarefa.md` | `frontend-angular` | `fut-29-task-payment-modal` | FUT-19 | FUT-24, FUT-25, FUT-26, FUT-27, FUT-28, FUT-30, FUT-31 |
| `FUT-30` | `docs/arch/issues/fut-30-b2-b3-proximos-jogos-componente.md` | `frontend-angular` | `fut-30-proximos-jogos-ui` | FUT-19 | FUT-24, FUT-25, FUT-26, FUT-27, FUT-28, FUT-29, FUT-31 |
| `FUT-31` | `docs/arch/issues/fut-31-b4-sortear-times-componente.md` | `frontend-angular` | `fut-31-sortear-times-ui` | FUT-19 | FUT-24, FUT-25, FUT-26, FUT-27, FUT-28, FUT-29, FUT-30 |
| `FUT-32` | `docs/arch/issues/fut-32-a4-paymenttasks-backend-go.md` | `go-developer` | `fut-32-paymenttasks-backend` | FUT-19, FUT-27 | FUT-33, FUT-34 |
| `FUT-33` | `docs/arch/issues/fut-33-c1-valor-avulso-form-criacao-racha.md` | `frontend-angular` | `fut-33-valor-avulso-form` | FUT-19 | FUT-32, FUT-34 |
| `FUT-34` | `docs/arch/issues/fut-34-integracao-a2-a3-home-racha.md` | `frontend-angular` | `fut-34-home-racha-externos-bola` | FUT-19, FUT-21, FUT-24, FUT-25, FUT-28 | FUT-32, FUT-33 |
| `FUT-35` | `docs/arch/issues/fut-35-integracao-a4-tarefa-na-home-racha.md` | `frontend-angular` | `fut-35-home-racha-pagto-tarefa` | FUT-19, FUT-29, FUT-32, FUT-34 | FUT-36 |
| `FUT-36` | `docs/arch/issues/fut-36-integracao-final-guia-jogos.md` | `frontend-angular` | `fut-36-jogos-integracao` | FUT-20, FUT-27, FUT-30, FUT-31, FUT-34 | FUT-35 |

### 6.2 Arquivos individuais de issues P3
| P3 | Arquivo | Agente | Absorção / lote |
|---|---|---|---|
| `P3-01` | `docs/arch/issues/p3-01-401-api-sem-refresh.md` | `frontend-angular` | Absorvida por FUT-23 |
| `P3-02` | `docs/arch/issues/p3-02-paidcents-omite-ex-membro.md` | `go-developer` | Absorvida por FUT-24 |
| `P3-03` | `docs/arch/issues/p3-03-openapi-422-settle-sem-uso.md` | `go-developer` | Absorvida por FUT-19 |
| `P3-04` | `docs/arch/issues/p3-04-paymentdueday-erro-sem-touched.md` | `frontend-angular` | Absorvida por FUT-33 |
| `P3-05` | `docs/arch/issues/p3-05-trava-settling-reload.md` | `frontend-angular` | Independente — Lote 5 (após FUT-35) |
