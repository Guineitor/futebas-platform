# PLANO-LOTE4 — Spike e plano de lotes: Home → Racha simplificado com resumo da quadra, rateio por periodicidade e cobrança via WhatsApp (FUT-13 a FUT-18)

Documento de spike (definição para o Tech Lead) produzido em sessão exclusiva de planejamento/brainstorm em **2026-12-28**, sem implementação de código.
Especificação funcional canônica: `docs/mvp/BACKLOG.md` (seção "Incremento Lote 4 — Home / Racha"). Prompts completos e autocontidos: arquivos `docs/arch/issues/fut-13-*.md` a `fut-18-*.md` listados na seção 5.

---

## 0. Portão de entrada, congelados e doutrina de execução

- **Antes de abrir worktrees:** revisar e commitar este plano (`docs/arch/PLANO-LOTE4.md`), o incremento em `docs/mvp/BACKLOG.md` e os 6 arquivos em `docs/arch/issues/` na `main` local, com a árvore limpa (`git status` vazio).
- **Precedência de contrato:** `docs/mvp/BACKLOG.md` descreve a intenção funcional; **`docs/arch/openapi-slice1.yaml` (já atualizado por FUT-13) tem precedência** em campos JSON, envelopes, `nullable` e códigos HTTP de `monthly-fees` e `Team`. FUT-13 escreve o contrato **antes** de qualquer paralelismo que consuma essas rotas — a mesma doutrina de contrato único usada em FUT-01 e Lote 3.
- **Congelados (proibido editar em todas as issues do Lote 4):**
  - `gateway/internal/team/migrations/002_mvp_slice.sql` (alterações de schema do Lote 4 vão exclusivamente na migration nova `003_payment_periodicity.sql`, idempotente).
  - `gateway/internal/auth/**`, `gateway/internal/token/**` e `app/src/app/core/auth/**`.
  - `gateway/go.mod`, `gateway/go.sum` e `app/package.json`, `app/package-lock.json` (**zero dependência nova**).
  - `app/src/app/app.ts` e `app/src/app/app.html` (**nenhuma** issue do Lote 4 os edita: o seletor de racha minimalista e as sub-abas já existem na Home e `<app-rachas/>` já é renderizado na sub-aba Racha; o fluxo de 0 rachas já usa `<app-rachas/>`). Também **não** criar `provideRouter`/`RouterOutlet`.
- **Privacidade do telefone (inviolável):** telefone do membro não existe nos modelos e nunca transita. Não buscar, não exibir, não incluir em URL, input, log ou teste como parâmetro de WhatsApp. A URL do WhatsApp é **exclusivamente** `https://wa.me/?text=<mensagem>` (sem número no path). A privacidade é garantida por **não utilização**, não por controle de acesso no backend.
- **Doutrina de simplicidade e qualidade:**
  - Funções ≤ 80 linhas; arquivos de produção ≤ 250 linhas quando viável (specs de integração/componente podem exceder com funções de teste pequenas ≤80 linhas, seguindo precedente de FUT-09/11).
  - Backend: Go stdlib `net/http` (`http.ServeMux` com padrões `"MÉTODO /caminho/{param}"`) + `pgx`/`pgxpool` com SQL parametrizado (`$1, $2...`), erros `{ "error": { "code": "...", "message": "<PT-BR>" } }`, testes unitários sempre passando sem banco (`TEST_DATABASE_URL` ausente → `t.Skip` **apenas** nos testes SQL de integração, nunca em testes de service/handler).
  - Frontend: Angular 22.3 zoneless, OnPush implícito, classes sem sufixo `Component`, `fileNameStyleGuide: "2025"` (`nome.ts`/`nome.html`/`nome.css`), `@Service()` + `inject()`, signal privado + `asReadonly()` + `computed()`, `linkedSignal()`/`resource()` quando necessário, Signal Forms com `[formField]` sem `name`/`maxlength` manual (NG8022), sem `FormsModule`/`ngModel`/`any`/emoji, Lucide importado literalmente. Regras completas em `app/AGENTS.md`.
- **Git local e worktrees:**
  - Agentes trabalham em worktree isolada via `kimi -w <nome-da-worktree> --agent <agente>` a partir do `HEAD` commitado da `main`.
  - Para worktrees Angular: criar symlink `app/node_modules` apontando para o `node_modules` do repo principal (ou rodar `npm ci`) e usar Node 22.22.3+ (`nvm use`).
  - `git add` sempre explícito dos arquivos permitidos (nunca `git add -A` com `node_modules` symlinkado). Proibido `git push`, merge em `main` ou commit em `main` por agentes de implementação — quem faz merge `--no-ff` na `main` local é o Tech Lead/humano após revisão (`qa-reviewer`) e validação.

---

## 1. Síntese executiva da spike

O objetivo do incremento é transformar a sub-aba **Racha** da Home (`<app-rachas/>`) em uma visão direta de cobrança da quadra, mantendo apenas o seletor minimalista de racha já presente no topo da Home:

- **Sai da sub-aba Racha quando há racha ativo:** "Rachas que participo", painel "Racha ativo" (inclui código de convite e lista antiga de membros), formulário "Criar racha" e formulário "Entrar por código".
- **Fica no lugar:** nova seção de resumo com data do próximo jogo (modo diário) ou mês e vencimento (modo mensal), valor do rateio por membro com precisão de centavos, quanto falta para pagar a quadra e lista paginada de **5** membros por página com nome, função e status de pagamento (sem e-mail e sem telefone).
- **Cobrança WhatsApp (100% client-side):** botão "Cobrar pagamento da quadra" nas linhas `PENDING` visível apenas para quem tem `activeRole()` `'presidente'` ou `'tesoureira'` no racha ativo; abre `https://wa.me/?text=...` em nova aba com mensagem fixa pré-preenchida (sem telefone — contato escolhido manualmente no WhatsApp) e oferece botão secundário "Copiar mensagem" como fallback.
- **Correção de rota que adicionou backend ao lote:** no brainstorm (pergunta 6), o usuário definiu que o racha precisa escolher na criação a periodicidade de pagamento — **`diaria`** (por pelada/jogo, rateio distribuído na hora) ou **`mensal`** (rateio durante o mês com **dia fixo de vencimento**) — e que o modo mensal precisa de cálculo de meta/pagamentos mensais persistidos com baixa. Como `charges` atuais são presas a `(game_id, rsvp_id)` (por presença em jogo), criar mensalidade exigiu persistência e endpoints próprios.
- **Por isso existem lotes Backend Go no incremento** (Sessão B), porém **exclusivamente** para periodicidade/mensalidade: `FUT-13` (contrato + migration 003 + `team` Go) e `FUT-14` (pacote isolado `fees` com resumo mensal auto-idempotente e baixa manual exclusiva da tesoureira). O WhatsApp em si não tem backend.

### Mapeamento com Sessões A, B e C propostas no escopo

| Sessão do escopo original | Existe? | Onde está no Lote 4 |
|---|---|---|
| **Sessão A — Refatoração da UI da tela "racha" (Angular), incluindo deep link do WhatsApp** | **Sim** | `FUT-17` (componente WhatsApp, Lote 1), `FUT-15` (form de criação com periodicidade, Lote 2), `FUT-16` (limpeza + resumo + paginação, Lote 2) e `FUT-18` (integração do botão por papel + baixa mensal, Lote 3). |
| **Sessão B — Backend (Go)** | **Sim, mas restrita a racha/rateio/mensalidade** — não por WhatsApp nem histórico de cobranças | `FUT-13` (periodicidade no `team` + migration 003 + OpenAPI, Lote 1) e `FUT-14` (`monthly-fees` + baixa tesoureira, Lote 2). |
| **Sessão C — Server-side para WhatsApp** | **Não — descartada** | Cobrança WhatsApp é deep link + clipboard, 100% Angular. |

---

## 2. Decisões do brainstorm com o usuário (perguntas obrigatórias + complementares)

Todas as perguntas obrigatórias foram feitas ao usuário antes da escrita das histórias, após verificação do código real do backend e frontend. Resultado:

| # | Pergunta obrigatória | Resposta/decisão do usuário | Impacto no backlog |
|---|---|---|---|
| 1 | Limite de itens por página na lista de membros? | **5 itens por página**, paginação no cliente (`GET .../members` já devolve todos os membros sem paginação de servidor). Controles Anterior/Próxima, indicador `Página X de Y`, reset para página 1 ao trocar o racha ativo. | FUT-16 |
| 2 | Template da mensagem WhatsApp fixo ou personalizável? Texto exato? | **Fixo.** Texto exato decidido: `Olá, {nome}! Sua cota da quadra ({data}) é de R$ {valor}. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!` — `{valor}` é número PT-BR com 2 casas sem repetir `R$` (ex.: `22,22`); `{data}` é `dd/MM/yyyy` (data do próximo jogo no modo diário; data de vencimento do mês corrente no mensal). Não editável na tela. | FUT-17 (geração pura), FUT-18 (dados passados) |
| 3 | Como calcular "quanto falta para pagar a quadra"? | **Aluguel − pagamentos realizados.** No diário: `max(0, rentAmountCents do próximo jogo − Σ amountCents das charges PAID do jogo)`. No mensal: `max(0, monthlyTargetCents − paidCents)` (exposto como `remainingCents`). Sempre com centavos e nunca negativo. | FUT-16 (exibição) e FUT-14 (`remainingCents` do mensal) |
| 4 | Botão de cobrança: só gestão logada ou por função na lista? Histórico? | **Visível apenas para usuária logada com role `presidente` ou `tesoureira`**, usando **exclusivamente a role no racha ativo (`TeamContext.activeRole()`)** — o usuário enfatizou: *"a role é específica para cada racha; se a pessoa for presidente em um racha e membro em outro, as visões devem ser diferentes"*. Botão aparece **nas linhas de membros com pagamento pendente** (`PENDING`). **Sem histórico de cobranças.** Complemento decidido depois: botão **"Dar baixa"** da mensalidade na Home **somente para `tesoureira`** nas linhas `PENDING` mensais. | FUT-14 (RBAC `settle`), FUT-18 (UI por racha ativo + baixa) |
| 5 | Backend já possui endpoints de racha, rateio e membros ou precisa criar novos? | Verificado em código e confirmado pelo usuário: **endpoints existentes** (`GET /api/teams/{teamId}`, `GET .../members`, `GET .../games?upcoming=true` com `rentAmountCents`/`confirmedCount`, `GET .../games/{gameId}/charges` com `userId`/`amountCents`/`status`) **são reutilizados** para o modo diário. **Novos endpoints** são necessários **apenas** por causa da periodicidade mensal definida na pergunta 6 (`GET .../monthly-fees` e `POST .../monthly-fees/{userId}/settle`). | FUT-13 (OpenAPI), FUT-14 (Go); FUT-16 consome os existentes |
| 6 | Existe regra de negócio para o rateio? | **Correção de rota do usuário:** ao criar o racha não havia periodicidade; precisa escolher **mensal** ou **diária** na criação e o cálculo deve usar esse parâmetro. Esclarecido em seguida: **"diária" = reserva por um dia / pelada** (rateio com valor da diária distribuído na hora = por jogo). **"mensalista"**: rateio feito durante o mês e existe **dia fixo de pagamento**. Fórmula mensal escolhida: **custo mensal ÷ membros do racha** (`custoMensal = rent_amount_cents do racha × nº de ocorrências do weekday no mês corrente`; divisão igualitária em centavos com resto determinístico). **Geração automática e idempotente** na consulta; **baixa manual pela tesoureira na Home**; **dia fixo do mês na criação (1–28)**; select com **default `diaria`** e rachas antigos migrados para `diaria`. | FUT-13, FUT-14, FUT-15, FUT-16 |
| 7 | Ambiente sem WhatsApp (desktop sem app, iOS/Android)? | **Abrir link + botão "Copiar mensagem"**: abre `https://wa.me/?text=...` em nova aba (`window.open(url, '_blank', 'noopener')`, deixando o SO/whatsapp web resolver) e oferece fallback "Copiar mensagem" via `navigator.clipboard` com exibição do texto em tela quando a Clipboard API falha/está indisponível. | FUT-17 |
| Extra | O que acontece com "Criar racha"/"Entrar por código" para quem tem **0 rachas**, já que `app.html` renderiza `<app-rachas/>` nesse estado? | **Criar/entrar só sem racha ativo:** com `activeTeamId()` preenchido, a sub-aba Racha mostra **somente** a nova seção (o seletor de racha já fica no topo da Home); quando `activeTeamId()` é `null` (0 rachas), `<app-rachas/>` continua mostrando estado vazio + criar racha + entrar por código para não travar o onboarding/entrada. | FUT-16 |

### Suposições registradas (Assumptions — podem ser revistas pelo Tech Lead/produto antes de FUT-13)

1. **Funções da lista:** o enunciado citou "limitar a 5 funções: membro, presidente, tesoureiro". Como o sistema tem exatamente 3 papéis em `memberships.role` (`presidente`, `tesoureira`, `membro`), o Lote 4 interpreta como **limitar aos papéis de função do domínio sem criar roles novas**, exibindo `presidente` → "Presidente", `tesoureira` → "Tesoureira", `membro` → "Membro". Nenhuma migração cria 5 roles.
2. **Fallback de `weekday` vazio na fórmula mensal:** quando o racha foi criado com "Dia da semana = A definir" (`weekday = ""`) e tem periodicidade mensal, não há dia da semana para contar ocorrências do mês — o backend usa fallback determinístico de **4 jogos** no mês (`GamesInMonth` documentada e testada).
3. **Isolamento contábil da mensalidade:** `monthly_fees` tem controle próprio de status (`PENDING`/`PAID`) e `paid_at` e **não grava em `ledger_entries` nem altera `charges`**. Assim o saldo/extrato por jogo da aba Caixa (`FUT-05`/`FUT-06`) e o E2E FUT-09 não mudam de comportamento. Se no futuro o produto quiser somar mensalidade paga no livro-caixa único, abrir issue dedicada de integração `fees`↔`ledger`.

---

## 3. Contrato técnico e regras de cálculo do Lote 4

### 3.1 Schema (migration `003_payment_periodicity.sql` — FUT-13)

- Em `teams`:
  - `payment_frequency text NOT NULL DEFAULT 'diaria'` (`CHECK payment_frequency IN ('diaria','mensal')`).
  - `payment_due_day integer` (nullable; `CHECK payment_due_day IS NULL OR payment_due_day BETWEEN 1 AND 28`).
  - CHECK composta: `payment_frequency <> 'mensal' OR payment_due_day IS NOT NULL`.
  - Constraints adicionadas via blocos `DO $$ ... IF NOT EXISTS (SELECT 1 FROM pg_constraint ...) ... $$` para serem 100% idempotentes.
- Tabela nova `monthly_fees` (8ª tabela do schema — dentro do teto ≤9 do projeto):
  - `id uuid PK DEFAULT gen_random_uuid()`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `reference_month date NOT NULL` (sempre dia 1), `user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `amount_cents integer NOT NULL CHECK (amount_cents >= 0)`, `status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','PAID'))`, `paid_at timestamptz`, `paid_by uuid REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`.
  - Índice único `(team_id, reference_month, user_id)` garantindo idempotência real via `ON CONFLICT (...) DO NOTHING` / constraint de unicidade.
- Aplicação: `team.PaymentMigrationSQL` (`//go:embed`) executado em `newPool` de `main.go` imediatamente após `team.MigrationSQL`.

### 3.2 Retrocompatibilidade de `Team` e `POST /api/teams`

- Go retorna sempre `paymentFrequency` (`"diaria"` por padrão) e `paymentDueDay` (`null` em diária; `1..28` em mensal).
- `POST /api/teams` aceita body **sem** `paymentFrequency` → assume `"diaria"` (preserva clientes/testes antigos FUT-01..10). Se `paymentFrequency` vier com valor fora de `diaria`/`mensal` → `400 VALIDATION_ERROR`. Se `"mensal"` sem `paymentDueDay` válido (1–28) → `400 VALIDATION_ERROR`. Se `"diaria"`, normaliza `paymentDueDay` para `null` (e rejeita com 400 se vier fora de 1–28 quando preenchido).
- Em TypeScript, `paymentFrequency?` e `paymentDueDay?` são opcionais em `Team` para não quebrar factories de teste existentes; `CreateRachaForm` sempre envia os dois campos explicitamente.

### 3.3 Rateio diário (por pelada — valores exibidos na Home)

- Fonte do jogo: `GET /api/teams/{teamId}/games?upcoming=true` → primeiro item (`startsAt` mais próximo). Tem `rentAmountCents` e `confirmedCount`.
- Fonte das cobranças: `GET /api/teams/{teamId}/games/{gameId}/charges` (`charges` com `userId`, `amountCents`, `status` em `PENDING`/`PAID`/`VOID`). Atenção: **só existem após a tesoureira gerar o rateio na aba Caixa**.
- **Parcela por membro exibida no card (em BRL com centavos):**
  - Se houver `charges` válidas (`PENDING`/`PAID`): usa a menor parcela (`min(amountCents)`) como parcela base — por ex. aluguel R$ 200,00 com 9 confirmados gera 2 parcelas de `2223` (R$ 22,23) e 7 de `2222` (R$ 22,22), então o card mostra `R$ 22,22` com nota `"Ajuste de R$ 0,01 por centavos em algumas cotas"`. E o botão de cobrança individual passa **exatamente** `charge.amountCents` daquela pessoa (a "Ana" cobrada usa `R$ 22,23` se for uma das parcelas com o centavo extra).
  - Se ainda não houver `charges` geradas (sem `VOID` apenas): usa estimativa `floor(rentAmountCents / confirmedCount)` (ou `memberCount` se `confirmedCount = 0` e houver membros — regra fechada e testada em FUT-16) marcada visivelmente com **"Estimativa"**.
- **Quanto falta:** `max(0, rentAmountCents - Σ(amountCents onde status === 'PAID'))`. Ex.: aluguel `20000` centavos, cobranças `PAID` somando `10000` → falta `10000` = **R$ 100,00**.

### 3.4 Rateio mensal (meta mensal, auto-geração e baixa)

- `GamesInMonth(weekday, year, month)`: mapeia os 7 rótulos PT-BR (`segunda-feira`…`domingo`) para `time.Weekday` e conta ocorrências reais no mês (4 ou 5); `weekday` vazio/desconhecido → `4`.
- `monthlyTargetCents = teams.rent_amount_cents × GamesInMonth(weekday, mês)`. Se `payment_frequency != 'mensal'` ou `rent_amount_cents == 0` ou `nMembros == 0`: não gera linhas e devolve resumo com totais zerados e `fees: []` (além de `paymentFrequency` e `dueDay`/`dueDate` correspondentes).
- Quando elegível, o `GET /api/teams/{teamId}/monthly-fees` auto-gera numa **transação única** com `ON CONFLICT (team_id, reference_month, user_id) DO NOTHING`:
  - Lote inicial (mês sem linhas ainda): parcela base `base = floor(monthlyTargetCents / n)`, resto `rem = monthlyTargetCents % n`; os primeiros `rem` membros ordenados por `user_id ASC` recebem `base + 1` e os demais `base`, garantindo `Σ(amount_cents) == monthlyTargetCents` exato.
  - Gerações seguintes / novos membros que entraram depois: membros sem linha recebem `baseAmountCents` atual com `DO NOTHING`, **sem reescrever linhas existentes** (preserva quem já pagou).
- Campos da resposta `MonthlyFeesResponse` (`month`, `paymentFrequency`, `dueDay`, `dueDate` em `YYYY-MM-DD` ou `null`, `monthlyTargetCents`, `baseAmountCents`, `paidCents` = soma das `PAID`, `remainingCents` = `max(0, monthlyTargetCents - paidCents)`, `fees` = array por membro com `userId`, `name`, `role`, `amountCents`, `status`, `paidAt` ordenado por `name ASC, userId ASC`).
  - **Envelope escolhido: o array chama-se `fees`** (não `memberFees` — consistente nos prompts FUT-13, FUT-14, FUT-16 e FUT-18).
- Exemplo numérico de aceite: `rent_amount_cents = 20000` (R$ 200,00), mês com 4 ocorrências do weekday → meta `80000` (R$ 800,00); 4 membros → parcelas de `20000` (R$ 200,00); 1 membro paga → `paidCents = 20000`, `remainingCents = 60000` (R$ 600,00) e `quantoFalta` exibe `R$ 600,00`.
- `POST /api/teams/{teamId}/monthly-fees/{userId}/settle`: **só `tesoureira`** (`403 FORBIDDEN_ROLE` para `presidente`/`membro`, `403` para não-membro do racha, `401` sem Bearer). Usa `paid_at` injetado com `COALESCE(paid_at, nowInjetado)` ou guarda original em transação — baixa repetida/concorrente retorna `200` com `status: "PAID"` e **preserva o `paidAt` original** sem contar o valor duas vezes em `paidCents`.

### 3.5 Regras de visibilidade na UI da Home/Racha (consolidado)

| Elemento | Quando aparece | Dados passados / ação |
|---|---|---|
| Seletor de racha minimalista | Topo da Home (`app.html`, intocado) | Troca `TeamContext.activeTeamId()` → nova seção recarrega e volta para página 1. |
| Criar racha / Entrar por código em `<app-rachas>` | **Somente quando `activeTeamId()` for `null`** (0 rachas) | Fluxos atuais preservados; `CreateRachaForm` inclui periodicidade (FUT-15). |
| Card "Data do próximo jogo" | Modo `diaria` com jogo futuro | `dd/MM/yyyy` em PT-BR; sem jogo futuro mostra estado vazio amigável e mantém lista de membros. |
| Card "Vencimento" / mês de referência | Modo `mensal` | `dueDate` em `dd/MM/yyyy` e mês de referência legível. |
| Card "Valor do rateio por membro" | Sempre com racha ativo (exceto ausência de dados de cota) | `R$ X,XX` com centavos; "Estimativa" quando sem charges; nota `R$ 0,01` quando houver resto; no mensal cada linha também mostra sua parcela exata. |
| "Quanto falta para pagar a quadra" | Sempre que houver jogo/rateio base | `max(0, aluguel − PAID)` (diário) ou `remainingCents` (mensal) formatado em BRL. |
| Lista de membros (5/pág) | Sempre que houver membros | Nome (sem e-mail/telefone), função `Presidente`/`Tesoureira`/`Membro`, status `Pendente`/`Pago` quando aplicável; Anterior/Próxima com disabled correto. |
| `<app-charge-button>` ("Cobrar pagamento da quadra" + "Copiar mensagem") | `activeRole()` em `{presidente, tesoureira}` **E** linha `PENDING` (no diário apenas quando há charge `PENDING` para aquele `userId`; no mensal conforme `fees`) | `memberName`, `amountCents` **exato da pendência da pessoa**, `referenceDate` (`dd/MM/yyyy`). Abre `https://wa.me/?text=` em nova aba sem telefone. |
| Botão "Dar baixa" (mensalidade) | Modo `mensal` **E** `activeRole() === 'tesoureira'` **E** linha `PENDING` | POST `.../monthly-fees/{userId}/settle` com `{ month }`, bloqueio contra duplo clique, reload do GET `monthly-fees` antes de refletir `Pago`, `role="alert"` em erro. |

---

## 4. Lotes paralelizáveis e tabela de execução para o Tech Lead

### 4.1 Por que os lotes são paralelizáveis de verdade

- **FUT-13** é a única que altera o OpenAPI (`docs/arch/openapi-slice1.yaml`), o pacote `gateway/internal/team/` e a função `newPool` de `main.go` — por isso fica no Lote 1 junto apenas com FUT-17 (100% isolada em `app/src/app/features/rachas/charge-button/**`, sem HTTP e sem OpenAPI).
- Após FUT-13 mergeada, **contrato OpenAPI e endpoints `team` já estão na `main`**. No Lote 2:
  - **FUT-14** fica em `gateway/internal/fees/**` + `domainRegistrars` em `main.go` (+ `main_test.go` opcional). Nenhuma outra issue do Lote 2 toca Go, `main.go` ou `main_test.go`.
  - **FUT-15** fica exclusivamente em `team.model.ts` (apenas tipos opcionais que não quebram literais) e `create-racha-form/**` (inclui o novo spec lá). Usa apenas `<app-create-racha-form>` cujos inputs/outputs (`(created)`, selector) não mudam. Não toca `rachas.*`, `app.spec.ts` nem `settings.spec.ts` (verificado: `toMatchObject` tolera campos extras).
  - **FUT-16** fica em `rachas.ts/html/css/spec.ts`, `rachas-app.spec.ts`, `summary/**` e ajuste só de mocks HTTP em `app.spec.ts`. Não toca `team.model.ts` (usa fallback local de leitura para `paymentFrequency`) nem `create-racha-form/**` nem `charge-button/**`.
- **FUT-18** roda sozinha no Lote 3, após todos mergeados e validados, integrando `ChargeButton` (FUT-17) nas linhas construídas por FUT-16 e o `settle` da FUT-14.

### 4.2 Tabela de lotes e sessões

| Ordem / Lote | Issue | Agente exato | História resumida | Branch / worktree | Comando manual (`kimi -w`) | Pré-requisito (merge na `main` local) | Paralelo com |
|---|---|---|---|---|---|---|---|
| **Lote 1** (rodar 2 em paralelo) | **FUT-13** | `go-developer` | OpenAPI delta + migration 003 + periodicidade em `team` Go | `fut-13-periodicidade-base` | `kimi -w fut-13-periodicidade-base --agent go-developer` | `main` limpa com Lote 4 commitado | FUT-17 |
| **Lote 1** (paralelo) | **FUT-17** | `frontend-angular` | Componente `ChargeButton` (WhatsApp deep link sem telefone + copiar) | `fut-17-cobranca-whatsapp` | `kimi -w fut-17-cobranca-whatsapp --agent frontend-angular` | `main` limpa com Lote 4 commitado | FUT-13 |
| **Lote 2** (rodar 3 em paralelo, após merge de FUT-13) | **FUT-14** | `go-developer` | Pacote `fees` (resumo mensal auto-idempotente + baixa tesoureira) montado no `main.go` | `fut-14-monthly-fees` | `kimi -w fut-14-monthly-fees --agent go-developer` | FUT-13 mergeada | FUT-15, FUT-16 (também sem overlap com FUT-17 se ainda aberta) |
| **Lote 2** (paralelo) | **FUT-15** | `frontend-angular` | Select periodicidade + dia vencimento em `CreateRachaForm` e tipos TS | `fut-15-form-periodicidade` | `kimi -w fut-15-form-periodicidade --agent frontend-angular` | FUT-13 mergeada | FUT-14, FUT-16 |
| **Lote 2** (paralelo) | **FUT-16** | `frontend-angular` | Remover seções antigas com racha ativo + nova seção resumo + lista 5/pág (diário/mensal) | `fut-16-racha-resumo-limpeza` | `kimi -w fut-16-racha-resumo-limpeza --agent frontend-angular` | FUT-13 mergeada | FUT-14, FUT-15 |
| **Lote 3** (serial — fechamento) | **FUT-18** | `frontend-angular` | Integrar botão cobrança por `activeRole()` + linha `PENDING` + baixa mensal tesoureira e validar integração | `fut-18-cobranca-integracao-home` | `kimi -w fut-18-cobranca-integracao-home --agent frontend-angular` | FUT-14, FUT-15, FUT-16 e FUT-17 mergeadas | Nenhuma |

### 4.3 Procedimento de portão do Tech Lead entre lotes

1. **Abertura do Lote 1:** confirmar `main` limpa com este plano commitado. Abrir as 2 sessões (`FUT-13` e `FUT-17`). Para FUT-17, criar symlink de `app/node_modules` na worktree.
2. **Fechamento do Lote 1 → Lote 2:**
   - Rodar `qa-reviewer` em cada branch antes do merge; merge `--no-ff` na `main` local (sugerido nesta ordem: `FUT-17` primeiro — não toca OpenAPI — e depois `FUT-13`).
   - Após mergear FUT-13, rodar na `main` local: `cd gateway && go vet ./... && go test ./...` e `cd app && npm run test:run` (com `TEST_DATABASE_URL` do compose quando disponível). Só abrir Lote 2 com a `main` verde.
   - Commitar eventuais ajustes de merge documentais antes de abrir as próximas worktrees.
3. **Fechamento do Lote 2 → Lote 3:**
   - Revisar e mergear `FUT-14`, `FUT-15` e `FUT-16` (ordem sugerida para minimizar atrito de teste: `FUT-14` → `FUT-15` → `FUT-16`; após cada merge Angular, rodar `npm run test:run`). Como `FUT-16` ajusta mocks em `app.spec.ts`/`rachas-app.spec.ts` e `FUT-15` não toca esses arquivos, não há conflito textual esperado; ainda assim revalidar `npm run test:run` e `npm run build` na `main` local antes de abrir `FUT-18`.
4. **Fechamento do Lote 3:**
   - Revisar `FUT-18`, rodar `cd gateway && go vet ./... && go test ./...`, `cd gateway && go build ./...`, `cd app && npm run test:run` e `cd app && npm run build`.
   - Executar smoke ponta a ponta real contra API/Postgres local (`docker compose up -d --build` ou `go run ./cmd/api` + `npm start`) registrando evidências separadas em **executado e testado**, **escrito mas não executado** e **bloqueado por dependência externa** (mesmo critério de honestidade de FUT-10). Não declarar concluído o que não foi verificado.

---

## 5. Índice dos prompts completos por história (arquivos autocontidos)

Seguindo o padrão atual do projeto (FUT-11 e FUT-12 em `docs/arch/issues/`), cada prompt completo vive no seu próprio arquivo — basta passar o caminho ou colar o conteúdo integral na sessão `kimi -w` correspondente. Eles também estão resumidos com link em cada issue de `docs/mvp/BACKLOG.md`:

- **FUT-13** (`go-developer`): `docs/arch/issues/fut-13-periodicidade-contrato-migration-team.md`
- **FUT-14** (`go-developer`): `docs/arch/issues/fut-14-backend-monthly-fees.md`
- **FUT-15** (`frontend-angular`): `docs/arch/issues/fut-15-form-criacao-periodicidade.md`
- **FUT-16** (`frontend-angular`): `docs/arch/issues/fut-16-home-racha-limpeza-e-resumo.md`
- **FUT-17** (`frontend-angular`): `docs/arch/issues/fut-17-cobranca-whatsapp-componente.md`
- **FUT-18** (`frontend-angular`): `docs/arch/issues/fut-18-integracao-cobranca-e-baixa-home.md`

Todos os prompts contêm: cabeçalho de sessão/modelo (K3.2 Flash, effort `high`, sem subagentes), leitura mínima obrigatória e proibida, contexto verificado no código real, escopo passo a passo com fórmulas/strings exatas, fora de escopo, lista exclusiva de arquivos permitidos, critérios de aceite verificáveis, comandos de aceite e as 5 regras de execução padrão do projeto.
