# Backlog do MVP — Futebas (14 dias)

10 issues pequenas e ordenadas (`FUT-01` a `FUT-10`), derivadas de `docs/mvp/PRD-MVP.md`.

## Regras globais para todas as issues

- **Backend (exclusivo `go-developer`):** Go stdlib `net/http` + `pgx` no módulo `gateway/` (`futebas/gateway`). Novas rotas sob `/api/...` protegidas por `AuthMiddleware` existente + checagem de membership via `UserIDFromContext(ctx)`. Nunca confiar em `teamId` do cliente sem checar membership. Cross-team retorna `403` ou `404` sem vazar existência. Erros JSON no formato `{ "error": { "code": "<CODE>", "message": "<PT-BR curto>" } }`. Sem framework HTTP novo, sem auth nova, sem Stripe neste ciclo.
- **Contrato e banco únicos na base:** FUT-01 escreve `docs/arch/openapi-slice1.yaml` completo do slice (todas as rotas de FUT-01, FUT-03, FUT-05 e FUT-07) e a migration idempotente `gateway/internal/team/migrations/002_mvp_slice.sql` com as **7 tabelas novas** (`teams`, `memberships`, `game_sessions`, `game_rsvps`, `charges`, `ledger_entries`, `task_occurrences`), reutilizando `users` do auth. Nenhuma issue posterior altera essa migration; ajustes pontuais que sejam indispensáveis exigem revisão humana e serialização.
- **Paralelismo real sem overlap:** `gateway/cmd/api/main.go` só é editado em FUT-01 e FUT-09. `booking`, `ledger` e `tasks` **não importam o pacote Go umas das outras** (leem/escrevem diretamente via SQL parametrizado nas tabelas já criadas por FUT-01) e não importam/editam `internal/auth` (apenas chamam `auth.AuthMiddleware` e `auth.UserIDFromContext` quando necessário, sem modificá-lo). Cada pacote Go exporta `Handler`/`RegisterRoutes(mux *http.ServeMux, ...)` para montagem.
- **Frontend (exclusivo `frontend-angular`):** Angular 22.3 zoneless, OnPush implícito, classes sem sufixo `Component`, arquivos `nome.ts`/`nome.html`/`nome.css`/`nome.spec.ts` na pasta da feature. `@Service()` + `inject()` para serviços globais, signal privado + `asReadonly()` + `computed()`, Signal Forms com `[formField]` (sem `name`/`maxlength` manual no HTML — regra NG8022), sem `FormsModule`/`ngModel`, sem `any` (usar `unknown` + type guards), sem `provideRouter`. Ícones Lucide importados literalmente, sem emoji. `AuthService`/interceptor JWT existentes já anexam Bearer e tratam refresh em 401: reutilizá-los sem reescrevê-los. `app.ts` e `app.html` só são editados em FUT-02 e FUT-10; features posteriores são testadas isoladamente até a integração em FUT-10.
- **Verificação adicional:** `go test` em Go inclui testes de autorização cross-team para toda rota com dado de time; testes SQL que precisam de Postgres real podem usar `TEST_DATABASE_URL` com `t.Skip` quando ausente (sem derrubar `go test ./...`), mas mocks/repositórios em memória precisam cobrir regras e handlers em `httptest` no comando padrão.

---

## FUT-01 — Fundação multi-tenant: OpenAPI do slice, migração SQL, rachas e memberships

- **ID:** `FUT-01`
- **Título:** Fundação multi-tenant do Racha: contrato OpenAPI completo, migration 002, `teams`/`memberships` e RBAC base
- **Agente responsável:** `go-developer`
- **Contexto (2 linhas):**
  Auth JWT (`/auth/...`, `AuthMiddleware`, `UserIDFromContext`) e tabela `users` já existem em `gateway/` e não devem ser reescritos.
  Todas as demais issues dependem do contrato OpenAPI e do schema SQL base para trabalhar em paralelo sem conflito.
- **Escopo:**
  - Criar `docs/arch/openapi-slice1.yaml` documentando **todo o contrato do MVP** antes do paralelismo: `/api/teams` (`POST`, `GET`), `/api/teams/join` (`POST` por `inviteCode`), `/api/teams/{teamId}` (`GET`), `/api/teams/{teamId}/members` (`GET`) e `/api/teams/{teamId}/members/{userId}/role` (`PATCH`), `/api/teams/{teamId}/games` (`POST`, `GET`), `/api/teams/{teamId}/games/{gameId}` (`GET`), `/api/teams/{teamId}/games/{gameId}/rsvp` (`PUT`/`POST` próprio e registro de convidada), `/api/teams/{teamId}/games/{gameId}/charges` (`POST` gerar rateio, `GET` listar), `/api/teams/{teamId}/charges/{chargeId}/settle` (`POST` baixa Pix) e `/reverse` (`POST` estorno), `/api/teams/{teamId}/ledger` (`GET` saldo + extrato), `/api/teams/{teamId}/games/{gameId}/tasks` (`GET`, `POST` gerar padrão) e `/api/teams/{teamId}/tasks/{taskId}` (`PATCH` assumir/status).
  - Criar migration SQL embutida (`//go:embed`) idempotente `002_mvp_slice.sql` com exatamente 7 tabelas novas:
    - `teams` (`id uuid PK`, `name`, `kind` (`racha_ancora`|`coletivo`), `weekday`, `start_time`, `venue_name`, `rent_amount_cents`, `welcome_text`, `invite_code text UNIQUE NOT NULL`, `created_by uuid REFERENCES users(id)`, `created_at`).
    - `memberships` (`team_id`, `user_id`, `role text CHECK (role IN ('presidente','tesoureira','membro'))`, `created_at`, `PRIMARY KEY (team_id, user_id)`).
    - `game_sessions` (`id uuid PK`, `team_id`, `starts_at timestamptz NOT NULL`, `closes_at timestamptz NOT NULL`, `venue_name`, `rent_amount_cents integer CHECK >= 0`, `created_by`, `created_at`).
    - `game_rsvps` (`id uuid PK`, `game_id`, `user_id uuid NULL REFERENCES users(id)`, `guest_name text NULL`, `status text CHECK IN ('confirmed','declined')`, `is_first_time boolean NOT NULL DEFAULT false`, `created_at`, `CHECK ((user_id IS NULL) <> (guest_name IS NULL))`, índices únicos parciais para não repetir `user_id` nem `lower(guest_name)` no mesmo jogo).
    - `charges` (`id uuid PK`, `team_id`, `game_id`, `rsvp_id uuid NOT NULL REFERENCES game_rsvps(id)`, `amount_cents integer NOT NULL CHECK > 0`, `status text NOT NULL DEFAULT 'PENDING' CHECK IN ('PENDING','PAID','VOID')`, `created_at`, `UNIQUE (game_id, rsvp_id)`).
    - `ledger_entries` (`id uuid PK`, `team_id`, `charge_id uuid NULL REFERENCES charges(id)`, `reverses_entry_id uuid NULL REFERENCES ledger_entries(id)`, `kind text NOT NULL CHECK IN ('charge_payment','reversal')`, `signed_amount_cents integer NOT NULL CHECK (signed_amount_cents <> 0)`, `note text NOT NULL DEFAULT ''`, `created_by uuid NOT NULL REFERENCES users(id)`, `created_at`, índice único parcial `UNIQUE (charge_id) WHERE kind = 'charge_payment'` e `UNIQUE (reverses_entry_id) WHERE kind = 'reversal'`).
    - `task_occurrences` (`id uuid PK`, `team_id`, `game_id`, `kind text CHECK IN ('bola','coletes','pagar_aluguel','levar_caixa','sumula')`, `assignee_id uuid NULL REFERENCES users(id)`, `status text NOT NULL DEFAULT 'open' CHECK IN ('open','done','confirmed')`, `due_date date NOT NULL`, `updated_at`, `UNIQUE (game_id, kind)`).
  - Implementar `gateway/internal/team/` (`service.go`, `handler.go`, `middleware.go` ou helpers de autorização, SQL via `pgxpool` com interface de repositório para testes, aplicação idempotente da DDL no boot de `team`): criar time (gera `invite_code` aleatório e cria membership `presidente` do criador na mesma transação), listar meus times (com meu `role` e dados do racha), entrar via `POST /api/teams/join` `{ "inviteCode": "..." }` (cria membership `membro` idempotente, sem duplicar), `GET /api/teams/{teamId}` (membros veem), `GET /api/teams/{teamId}/members` (membros veem, incluindo `name`/`email` vindos de `users` apenas para membros do mesmo time), `PATCH .../members/{userId}/role` (somente `presidente`, valida `role`).
  - Montar as rotas de `team` em `gateway/cmd/api/main.go` sob `auth.AuthMiddleware` e aplicar a migration `002` na subida após a migration existente, preservando todas as rotas `/auth/...` e comportamento atual de `main.go`.
- **Fora de escopo:**
  - Não alterar `gateway/internal/auth/**`, `gateway/internal/token/**` nem tabelas do login; não adicionar OTP, cookies ou `provideRouter`.
  - Não implementar handlers de `booking`, `ledger` ou `tasks` (apenas documentá-los no OpenAPI); não criar tabelas de Stripe/webhook; não criar campo `vice`/`secretaria`.
- **Arquivos permitidos:** `gateway/internal/team/**`, `gateway/cmd/api/main.go`, `docs/arch/openapi-slice1.yaml`
- **Critérios de Aceite verificáveis:**
  - `docs/arch/openapi-slice1.yaml` lista todas as rotas acima com request/response schemas, códigos de erro (`400`, `401`, `403`, `404`, `409`, `422`) e header `Authorization: Bearer` — servindo de contrato único para FUT-02/03/04/05/06/07/08.
  - Rodar a migration `002_mvp_slice.sql` duas vezes seguidas não gera erro nem tabela extra; total de tabelas novas = 7 (≤9); `users` e `refresh_tokens` permanecem inalteradas.
  - Chamar `POST /api/teams` sem Bearer retorna `401`; usuária autenticada cria racha e passa a ter `role == "presidente"` e `invite_code` não vazio; outra usuária entra via `POST /api/teams/join` com esse código e recebe `role == "membro"` (entrar de novo não duplica membership).
  - Teste de acesso cross-team: usuária membra do time A (ou autenticada sem membership) recebe `403` ou `404` ao chamar `GET /api/teams/{B}`, `GET /api/teams/{B}/members` e `PATCH` de papel no time B; `membro` do próprio time B recebe `403` ao tentar `PATCH` de papel (somente `presidente` passa).
- **Comando de teste:** `cd gateway && go vet ./... && go test ./...` (foco adicional: `cd gateway && go test ./internal/team/...`)
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** nenhuma

---

## FUT-02 — Contexto do time ativo, cliente HTTP e tela de Rachas/Membros no Angular

- **ID:** `FUT-02`
- **Título:** Contexto do Racha ativo (`core/team`) e feature `rachas` (criar, entrar por código, convidar e membros)
- **Agente responsável:** `frontend-angular`
- **Contexto (2 linhas):**
  O login Angular já salva tokens e injeta `Authorization: Bearer` via `AuthService`/interceptor; o shell atual usa gates por signals sem `provideRouter`.
  Precisamos de uma base compartilhada de `teamId` ativo e da primeira tela de domínio, sem editar `core/auth` nem criar router.
- **Escopo:**
  - Em `app/src/app/core/team/`: modelos TypeScript tipados alinhados a `docs/arch/openapi-slice1.yaml` (`Team`, `Membership`, `Member`, `Role` union `'presidente' | 'tesoureira' | 'membro'`), `TeamApiService` (`@Service()` usando `HttpClient` injetado) e `TeamContext` store (`@Service()`, signal privado `activeTeamId` + `teams` e leitura pública `asReadonly()`, `activeTeam` e `activeRole` via `computed()`). Persistir apenas o ID do time ativo em `localStorage` (adicionar chave em `storage-keys.ts` somente se necessário — se editar `storage-keys.ts`, incluir explicitamente no diff sem tocar na chave `authTokens`). Carregar meus times ao iniciar autenticada e restaurar `activeTeamId` válido no reload.
  - Em `app/src/app/features/rachas/` (`rachas.ts`, `rachas.html`, `rachas.css`, `rachas.spec.ts` e store local da feature se útil): componente `Rachas` (sem sufixo `Component`) para (1) listar meus rachas e selecionar o racha ativo, (2) criar racha via Signal Forms (nome, tipo `racha_ancora`/`coletivo`, dia da semana, horário previsível, quadra, valor do aluguel em BRL convertido para centavos no cliente, texto de boas-vindas), (3) entrar em racha por código de convite via Signal Forms, (4) exibir código de convite do racha ativo com botão "Copiar código" (Web API Clipboard com fallback visível) e lista de membros com seus papéis.
  - Em `app/proxy.conf.json`: adicionar proxy para `"/api"` apontando para `http://localhost:8080` preservando a entrada existente de `"/auth"`.
  - Em `app/src/app/app.ts` e `app/src/app/app.html`: renderizar `<app-rachas/>` quando a usuária estiver autenticada (`auth.isAuthenticated()` true após `!auth.initializing()`), mantendo o gate de login e a lógica de onboarding existente funcionando sem `provideRouter`. Não importar componentes `Jogo`, `Caixa` ou `Tarefas` ainda (não existem nesta etapa).
- **Fora de escopo:**
  - Não criar `provideRouter` nem `RouterOutlet`; não alterar `core/auth/**` nem refazer login/logout; não editar `features/jogo`, `features/caixa`, `features/tarefas` (não existem ainda).
  - Não enviar convites por e-mail/WhatsApp, não importar contatos e não criar seletor de arquivos de agenda.
- **Arquivos permitidos:** `app/src/app/core/team/**`, `app/src/app/features/rachas/**`, `app/src/app/core/constants/storage-keys.ts`, `app/src/app/app.ts`, `app/src/app/app.html`, `app/proxy.conf.json`
- **Critérios de Aceite verificáveis:**
  - Criar um racha válido envia o POST para `/api/teams`, atualiza a store com `.set()`/`.update()` imutável e torna esse racha o ativo; recarregar a store restaura o `activeTeamId` salvo e o associa ao time carregado do servidor.
  - Entrar com código de convite válido adiciona o time à lista; código inválido (erro `4xx` da API) exibe mensagem curta em `<p role="alert">` sem limpar o racha previamente selecionado.
  - Com racha ativo, clicar em "Copiar código" usa `navigator.clipboard` (mockado no teste) e mostra feedback "Código copiado" ou o código selecionável em fallback; lista de membros exibe nome e papel de cada um.
  - Testes Vitest com `provideHttpClientTesting` cobrindo store e interação via DOM real (`await fixture.whenStable()`); template usa `@if`/`@for`, sem `ngModel`/`FormsModule` e sem `any`; `npm run build` passa.
  - Botões e campos têm labels/`type` corretos, touch targets ≥44px e layout sem scroll horizontal a 375px.
- **Comando de teste:** `cd app && npm run test:run` (foco em `src/app/core/team` e `src/app/features/rachas`) e `cd app && npm run build`
- **Depende de:** FUT-01
- **Pode rodar em paralelo com quais IDs:** FUT-03, FUT-05, FUT-07

---

## FUT-03 — Jogo da semana, RSVP e lista fechada 48h no backend

- **ID:** `FUT-03`
- **Título:** Domínio `booking` em Go: jogos semanais, RSVP de membros e convidadas e corte de lista em 48h
- **Agente responsável:** `go-developer`
- **Contexto (2 linhas):**
  O Racha Âncora depende de horário previsível e lista fechada 48 horas antes para não sobrar aluguel sem rateio.
  As tabelas `game_sessions` e `game_rsvps` já são criadas por FUT-01; este pacote não edita `main.go` nem importa `ledger`/`tasks`.
- **Escopo:**
  - Criar `gateway/internal/booking/` com repositório (`pgx` SQL parametrizado `$1, $2`) e `Handler`/`RegisterRoutes` (assinatura compatível com o OpenAPI de FUT-01, para montagem posterior em FUT-09). Receber relógio injetável (`now func() time.Time` com default `time.Now`) para testar o corte de 48h sem `time.Sleep`.
  - `POST /api/teams/{teamId}/games` (papéis `presidente` ou `tesoureira` — ou qualquer membro se definido no OpenAPI, mas fixar e testar um deles: **permitir `presidente`, `tesoureira` e `membro` autenticados do time criarem jogos**, pois qualquer pessoa do racha pode abrir a data; validar `rentAmountCents >= 0` e `startsAt` futuro): persiste `closes_at = starts_at - interval '48 hours'`.
  - `GET /api/teams/{teamId}/games` (lista ordenada por `starts_at`, com filtro opcional `upcoming=true` retornando próximos jogos) e `GET /api/teams/{teamId}/games/{gameId}`: retorna dados do jogo, `closesAt`, `listClosed` (calculado como `!now.Before(closesAt)`), `confirmedCount`, `firstTimeCount` e lista de confirmados (nome ou `guestName`, flag `isFirstTime`).
  - `POST /api/teams/{teamId}/games/{gameId}/rsvp` com body `{ "status": "confirmed" | "declined", "isFirstTime"?: boolean, "guestName"?: string }`:
    - Sem `guestName`: registra/atualiza o RSVP da própria usuária autenticada (`user_id` do contexto; upsert seguro).
    - Com `guestName`: registra convidada sem conta no app; exigir papel de gestão ou permitir qualquer membra do time registrando convidada — seguir o OpenAPI de FUT-01 de forma consistente (sugestão: qualquer membra do time pode incluir convidada com nome, prevenindo barreira no piloto; validar `guestName` 2–80 chars e unicidade case-insensitive por jogo).
    - Se `status == "confirmed"` e `listClosed == true`: responder `409` com código `LIST_CLOSED`. Se `status == "declined"` (cancelamento): permitir mesmo após `closesAt`, removendo-a da contagem de confirmadas.
  - Toda rota exige Bearer + membership no `teamId` do path; jogos de outro time acessados pelo path de um time alheio retornam 403/404 (nunca devolver recurso por ID global sem filtrar por `team_id` na query SQL).
- **Fora de escopo:**
  - Não editar `gateway/cmd/api/main.go` nem `migrations/002_mvp_slice.sql` nem pacotes `team`/`ledger`/`tasks` (helpers locais de verificação de membership dentro de `booking`).
  - Não enviar notificações push/WhatsApp, não criar fila offline, não implementar placar/estatísticas nem Stripe; não criar job cron externo (corte é determinístico por `now`).
- **Arquivos permitidos:** `gateway/internal/booking/**`
- **Critérios de Aceite verificáveis:**
  - `closesAt` retornado é exatamente `startsAt - 48h`; testes com relógio injetado provam `listClosed == false` a 48h+1s do início e `listClosed == true` a exatamente 48h do início.
  - Com `listClosed == true`, `status: "confirmed"` (novo ou já existente tentando reverter de `declined`) retorna `409 LIST_CLOSED`, enquanto `status: "declined"` de quem estava confirmado retorna sucesso e decrementa `confirmedCount`.
  - Mesma membra confirmando duas vezes atualiza o próprio RSVP sem duplicar linha nem contador (`confirmedCount` conta 1); convidada `guestName` é contabilizada com `isFirstTime` sem exigir registro em `users`; combinação inválida/duplicada respeita as constraints do banco.
  - Teste de acesso cross-team: usuária autenticada sem membership (ou de outro time) recebe `403` ou `404` em `GET /games`, `GET /games/{gameId}` e `POST .../rsvp` do time alvo (inclusive passando `gameId` existente de outro time no path de um time do qual ela participa).
- **Comando de teste:** `cd gateway && go vet ./... && go test ./...` (foco adicional: `cd gateway && go test ./internal/booking/...`)
- **Depende de:** FUT-01
- **Pode rodar em paralelo com quais IDs:** FUT-02, FUT-05, FUT-07

---

## FUT-04 — Tela "Jogo desta semana" no Angular com RSVP e acolhimento

- **ID:** `FUT-04`
- **Título:** Feature `jogo`: cartão do jogo da semana, contagem 48h, RSVP próprio/convidadas e acolhimento
- **Agente responsável:** `frontend-angular`
- **Contexto (2 linhas):**
  A jornada principal começa pelo cartão "Jogo desta semana", onde cada jogadora confirma presença sem depender da organizadora digitar tudo.
  O componente usa `TeamContext` (FUT-02) e o contrato `/games` (FUT-03), mas é montado no shell apenas em FUT-10.
- **Escopo:**
  - Criar `gateway`-client de jogos local à feature (`app/src/app/features/jogo/jogo-api.service.ts` tipado conforme OpenAPI, usando `HttpClient` e `TeamContext.activeTeamId`).
  - Criar componente `Jogo` (`jogo.ts`, `jogo.html`, `jogo.css`, `jogo.spec.ts`, selector `app-jogo`, padrão 2025) que carrega o próximo jogo (`upcoming=true` → primeiro item, ou estado vazio com botão/formulário para criar o jogo da semana) sempre que `TeamContext.activeTeamId()` mudar (usar `linkedSignal` ou reação explícita via método de recarga chamado pelas ações — evitar `effect()` para lógica derivável; leitura com `resource()`/`httpResource()` ou serviço chamado em método).
  - Exibir data/hora formatada PT-BR, quadra, valor do aluguel em BRL, contagem de confirmadas (`computed()` derivado da lista de RSVP carregada) com referência visual à faixa 8–12 ("Faltam X para 8 confirmadas" / "Meta mínima batida"), data/hora limite de fechamento e badge "Lista fechada" quando `listClosed` (ou quando o horário local passar de `closesAt` — recarregar do servidor nas ações para confirmar regra real).
  - Ações de presença: botões "Vou jogar" (`confirmed`) e "Não vou" (`declined`), com checkbox/toggle de acolhimento "É minha primeira vez neste racha" (`isFirstTime`) e formulário Signal Forms para adicionar convidada por `guestName` (possibilidade de marcar `isFirstTime`). Em caso de erro `409 LIST_CLOSED` da API, recarregar o estado do servidor e mostrar mensagem explicativa clara — sem manter confirmação otimista falsa na tela.
  - Bloco de acolhimento "Primeira vez jogando com a gente?" exibindo orientações práticas e o `welcomeText`/orientação do racha (horário de chegada, tipo de chuteira para quadra society, convivência acolhedora), além de lista de confirmadas mostrando nomes e selo discreto "1ª vez" para quem marcou `isFirstTime`.
  - Formulário Signal Forms "Criar jogo da semana" (quando vazio ou via botão "Nova data") com `startsAt` (`datetime-local`), `venueName` e `rentAmountCents` (input em reais convertido para centavos com validação cross-field/schema).
- **Fora de escopo:**
  - Não editar `app.ts`, `app.html`, `core/team/**` nem arquivos de `rachas`/`caixa`/`tarefas` (testar o componente isoladamente no `.spec.ts` com `TeamContext` fornecido/mockado).
  - Não criar fila offline de RSVP, não implementar cronômetro/placar ao vivo nem chat; não alterar backend.
- **Arquivos permitidos:** `app/src/app/features/jogo/**`
- **Critérios de Aceite verificáveis:**
  - Clicar em "Vou jogar" envia `POST` para `/api/teams/{teamId}/games/{gameId}/rsvp`, aguarda sucesso e atualiza contador e estado do botão via signals imutáveis (refletido por `computed()`); clicar em "Não vou" reverte presença e decrementa contagem.
  - Quando `listClosed` for true (ou API responder `409 LIST_CLOSED`), o botão "Vou jogar" fica desabilitado/bloqueado com texto explicativo visível sobre o fechamento 48h, enquanto a opção "Não vou" permanece disponível e funcional.
  - É possível adicionar convidada apenas com nome (sem e-mail/senha) marcando "1ª vez", e a nova convidada aparece na lista de confirmadas com o selo correspondente após confirmação do servidor.
  - Erro de rede/500 em ação de presença exibe `<p role="alert">` e não altera o contador confirmado para valor não salvo; estados inicial de carregamento e sem jogo criado aparecem corretamente nos testes via DOM real (`fixture.whenStable()`).
  - Templates usam `@if`/`@for`, zero `any`, Signal Forms conforme NG8022 (sem `name`/`maxlength` em `[formField]`), botões com `type` correto, touch targets ≥44px e sem overflow a 375px.
- **Comando de teste:** `cd app && npm run test:run` (foco em `src/app/features/jogo`) e `cd app && npm run build`
- **Depende de:** FUT-02, FUT-03
- **Pode rodar em paralelo com quais IDs:** FUT-06, FUT-08, FUT-09

---

## FUT-05 — Rateio do aluguel, baixa manual Pix e ledger imutável no backend

- **ID:** `FUT-05`
- **Título:** Domínio `ledger` em Go: rateio exato, baixa manual Pix exclusiva da tesoureira, estorno e extrato
- **Agente responsável:** `go-developer`
- **Contexto (2 linhas):**
  O piloto não usa custódia nem Stripe no caminho crítico: o Pix é pago direto à tesoureira e ela registra a baixa manual.
  O dinheiro exige atomicidade e constraints reais no Postgres: nunca dupla baixa nem edição de lançamentos do livro-caixa.
- **Escopo:**
  - Criar `gateway/internal/ledger/` com acesso SQL `pgx` direto às tabelas `game_sessions`, `game_rsvps`, `charges`, `ledger_entries` e `memberships` (criadas em FUT-01) — sem importar `internal/booking` nem `internal/team`, reutilizando apenas `auth.UserIDFromContext` e checagem de papel por SQL em `memberships`.
  - `POST /api/teams/{teamId}/games/{gameId}/charges` (**somente `tesoureira`**; `membro`/`presidente` recebem `403`): lê `rent_amount_cents` do jogo e `game_rsvps` com `status = 'confirmed'`, calcula divisão igualitária em centavos (`base = total / n`, `rem = total % n`, primeiras `rem` cobranças recebem `base + 1` ordenadas deterministicamente por `rsvp.id`), garantindo `SUM(charges.amount_cents) == rent_amount_cents`. Se `n == 0`, responder `422` com código de validação claro e não criar nada. Idempotência por `UNIQUE (game_id, rsvp_id)` (`ON CONFLICT (game_id, rsvp_id) DO NOTHING` dentro da transação, retornando a lista completa do rateio existente). Se aluguel já estiver rateado e surgirem cancelamentos posteriores, não reescrever cobranças já `PAID` (retornar o rateio vigente sem duplicar).
  - `GET /api/teams/{teamId}/games/{gameId}/charges` (membras do time): lista cobranças com status (`PENDING`/`PAID`), valor e identificação da jogadora/convidada (via join com `game_rsvps` e `users` quando houver `user_id`, ou `guest_name`).
  - `POST /api/teams/{teamId}/charges/{chargeId}/settle` (**somente `tesoureira`**): em única transação `BEGIN/COMMIT`, insere em `ledger_entries` com `kind = 'charge_payment'`, `charge_id`, `signed_amount_cents = charge.amount_cents` e atualiza `charges.status = 'PAID'` apenas se ainda estiver `PENDING` (ou protegido pelo índice único parcial). Baixa repetida da mesma charge retorna `200` idempotente **sem** inserir segunda entrada no ledger (ou `409 ALREADY_PAID` — escolher resposta idempotente documentada no OpenAPI; garantir que `COUNT` de entradas `charge_payment` para a `charge_id` seja sempre exatamente 1).
  - `POST /api/teams/{teamId}/charges/{chargeId}/reverse` (**somente `tesoureira`**): estorna uma baixa existente inserindo novo lançamento em `ledger_entries` com `kind = 'reversal'`, `reverses_entry_id` apontando para a entrada original, `signed_amount_cents` de sinal oposto e `note` motivo obrigatório ou padrão curto; atualiza `charges.status` coerente (ex.: volta para `PENDING` ou `VOID` conforme regra fixada e documentada no OpenAPI, impedindo estorno duplicado pela constraint única de `reverses_entry_id` — duplo estorno retorna `409` ou resposta idempotente sem nova entrada). **Nunca** executar `UPDATE` em valores de `ledger_entries` nem `DELETE`.
  - `GET /api/teams/{teamId}/ledger` (todas as membros do time): retorna `balanceCents` calculado por `COALESCE(SUM(signed_amount_cents), 0)` das entradas daquele `team_id` (projeção pura do SQL) e lista paginada/limitada do extrato ordenada por `created_at DESC` com tipo e referências. Rotular claramente como saldo interno do racha (sem qualquer campo somando saldo Stripe).
- **Fora de escopo:**
  - Não editar `main.go`, `migrations/002_mvp_slice.sql` nem pacotes `booking`/`tasks`/`team`/`auth`.
  - Não criar Stripe Checkout, Payment Links, webhooks, tabelas de Stripe ou Pix Automático; não gerar chave Pix dinâmica nem custodiar dinheiro; não permitir baixa por papel diferente de `tesoureira`.
- **Arquivos permitidos:** `gateway/internal/ledger/**`
- **Critérios de Aceite verificáveis:**
  - Com aluguel de R$ 200,00 (20000 centavos) e 9 confirmadas, gera 9 cobranças cuja soma é exatamente 20000 (2 cobranças de 2223 e 7 de 2222, determinístico); chamar a geração de novo retorna as mesmas 9 cobranças e `COUNT(*) = 9`.
  - `membro` e `presidente` (que não seja `tesoureira`) recebem `403` ao chamar geração de rateio, `settle` e `reverse`; `tesoureira` consegue dar baixa numa cobrança `PENDING` e recebe resposta de sucesso com status `PAID`.
  - Dupla baixa sequencial e concorrente da mesma `charge_id` resulta em **exatamente 1** entrada `charge_payment` em `ledger_entries` para ela (teste unitário de idempotência no service/repositório e teste SQL com `TEST_DATABASE_URL` rodando 2 goroutines simultâneas quando Postgres estiver disponível).
  - Estorno de baixa válida insere linha `reversal` com `reverses_entry_id` preenchido e valor negativo correspondente, faz `balanceCents` voltar ao valor anterior à baixa (sem alterar/apagar o lançamento original) e um segundo estorno da mesma entrada não cria lançamento duplicado.
  - Teste de acesso cross-team: usuária de outro time recebe `403`/`404` em gerar/listar charges, dar baixa, estornar e consultar `GET /api/teams/{teamId}/ledger` do time alvo (inclusive passando `chargeId` pertencente ao time B no path do time A).
- **Comando de teste:** `cd gateway && go vet ./... && go test ./...` (foco adicional: `cd gateway && go test ./internal/ledger/...`; com Postgres local via compose: `TEST_DATABASE_URL=... go test ./internal/ledger/...`)
- **Depende de:** FUT-01
- **Pode rodar em paralelo com quais IDs:** FUT-02, FUT-03, FUT-07

---

## FUT-06 — Tela de Caixa/Racha com rateio, extrato e baixa manual Pix

- **ID:** `FUT-06`
- **Título:** Feature `caixa`: saldo interno transparente, rateio do jogo, extrato e baixa/estorno para tesoureira
- **Agente responsável:** `frontend-angular`
- **Contexto (2 linhas):**
  Mostrar saldo e cobranças sem constrangimento é uma das três dores centrais do ICP, e só a tesoureira pode lançar baixa manual de Pix.
  A tela consome endpoints de `ledger` e `charges` com `TeamContext`; não enfileira mutação financeira offline nem guarda estado otimista não confirmado.
- **Escopo:**
  - Criar `app/src/app/features/caixa/` com cliente HTTP tipado local (`caixa-api.service.ts`) para `GET .../ledger`, `POST .../charges`, `GET .../charges` e `POST .../settle` / `.../reverse`, usando `TeamContext` para `activeTeamId` e `activeRole`.
  - Componente `Caixa` (`caixa.ts`, `caixa.html`, `caixa.css`, `caixa.spec.ts`, selector `app-caixa`): exibir destaque "Saldo interno do racha" formatado em BRL (a partir de `balanceCents`, sem misturar com nenhum saldo Stripe), seletor do jogo/data para ver o rateio e lista do extrato (`ledger_entries`) com data, tipo ("Pagamento Pix" / "Estorno"), nome da jogadora/convidada e sinal do valor em centavos (+/-).
  - Lista de cobranças do rateio do jogo mostrando cada confirmada (nome ou convidada), valor da parcela em BRL e badge `Pendente` ou `Paga`.
  - Permissões de papel na UI: botões "Gerar rateio", "Dar baixa Pix" e "Estornar" renderizados **somente quando `activeRole() === 'tesoureira'`**; para `presidente` e `membro`, mostrar aviso curto "Somente a tesoureira registra baixas do aluguel" junto às cobranças (a UI nunca substitui a checagem do backend, mas evita convidar ao erro).
  - Fluxos de confirmação e envio: "Dar baixa Pix" e "Estornar" abrem confirmação simples acessível (modal fechável com Esc ou bloco de confirmação inline com dois botões — manter nativo e simples, sem dependência nova); botão de confirmar fica desabilitado com spinner/indicador enquanto a requisição HTTP estiver em voo (proteção contra duplo clique). Após resposta de sucesso, recarregar do servidor (`charges` + `ledger` saldo/extrato) antes de exibir o novo estado. Em caso de erro (ex.: `403` de papel ou `409` de estado), exibir `<p role="alert">` com mensagem PT-BR e recarregar dados reais do servidor.
  - Indicador de conexão/offline (`navigator.onLine` lido de forma reativa via eventos atualizando Signals) desabilita os botões de baixa/gerar rateio quando offline com mensagem "Sem conexão: confirme o caixa quando estiver online" — nunca enfileira a baixa localmente.
- **Fora de escopo:**
  - Não editar `app.ts`, `app.html`, `core/team/**` nem pastas de outras features; não integrar navegação do shell (fica para FUT-10).
  - Não exibir checkout Stripe, link de pagamento Stripe, QR Code dinâmico de terceiros nem campo "saldo Stripe"; não permitir edição manual do saldo.
- **Arquivos permitidos:** `app/src/app/features/caixa/**`
- **Critérios de Aceite verificáveis:**
  - Com `activeRole` igual a `'membro'` ou `'presidente'`, o DOM não contém botões habilitados de baixa/estorno/gerar rateio e exibe o aviso de permissão; com `'tesoureira'`, os botões aparecem habilitados quando há cobrança `PENDING`.
  - Ao confirmar baixa Pix como tesoureira, a requisição POST é disparada 1 vez mesmo com duplo clique rápido durante a requisição pendente (segundo clique bloqueado pelo estado `submitting`); após 200 OK, `GET` de ledger e charges é reexecutado e saldo/badge refletem a resposta do servidor.
  - Fluxo de estorno exige passo de confirmação explícita e, após sucesso, exibe nova linha de estorno (valor negativo) no extrato sem remover visualmente o histórico original.
  - Erro `403` ou `500` da API ao dar baixa exibe `<p role="alert">` e mantém a cobrança com o status retornado pelo servidor (não marca como paga localmente).
  - Formatação BRL correta (`10000` centavos → `R$ 100,00`, negativos como `-R$ 50,00`) testada em unit test; testes Vitest com `provideHttpClientTesting` passam junto com `npm run build`, sem `any` e com touch targets ≥44px.
- **Comando de teste:** `cd app && npm run test:run` (foco em `src/app/features/caixa`) e `cd app && npm run build`
- **Depende de:** FUT-02, FUT-05
- **Pode rodar em paralelo com quais IDs:** FUT-04, FUT-08, FUT-09

---

## FUT-07 — Tarefas rotativas por jogo no backend (separadas de RBAC)

- **ID:** `FUT-07`
- **Título:** Domínio `tasks` em Go: 5 tarefas padrão por jogo com `assigneeId` e ciclo `open → done → confirmed`
- **Agente responsável:** `go-developer`
- **Contexto (2 linhas):**
  Quem leva bola, coletes ou chave muda toda semana e não deve virar papel de governança no RBAC (`memberships.role`).
  As ocorrências ficam em `task_occurrences` (criada em FUT-01) e exigem `assignee` membro do mesmo racha.
- **Escopo:**
  - Criar `gateway/internal/tasks/` com acesso SQL `pgx` a `task_occurrences`, `game_sessions` e `memberships` (sem importar pacotes `booking`/`ledger`/`team` e sem editá-los).
  - `POST /api/teams/{teamId}/games/{gameId}/tasks` (ou idempotente em `GET` + `POST` conforme OpenAPI de FUT-01 — manter consistente com `openapi-slice1.yaml`): gera as 5 tarefas padrão (`bola`, `coletes`, `pagar_aluguel`, `levar_caixa`, `sumula`) para a `game_id` com `due_date` derivado de `game_sessions.starts_at::date`, status `open` e `assignee_id` NULL, usando `ON CONFLICT (game_id, kind) DO NOTHING` para ser totalmente idempotente. Resposta retorna a lista das 5 tarefas (criadas ou já existentes).
  - `GET /api/teams/{teamId}/games/{gameId}/tasks` (membros do time): retorna as tarefas do jogo com `id`, `kind`, `status`, `assigneeId`, `assigneeName` (join em `users` quando atribuído) e `dueDate` (auto-gerar tarefas ausentes no primeiro `GET` ou orientar o front a chamar o POST idempotente — escolher e documentar no handler de forma consistente com OpenAPI; garantir que `GET` de jogo válido nunca quebre quando ainda vazio).
  - `PATCH /api/teams/{teamId}/tasks/{taskId}` com `{ "assigneeId"?: string | null, "status"?: "open" | "done" | "confirmed" }` (qualquer `membro` ativo do time pode assumir/trocar/avançar tarefa — papéis de governança não restringem tarefas):
    - Validar que `assigneeId` (quando não NULL) possui linha em `memberships` para o mesmo `team_id` da tarefa; caso contrário responder `422` (ou `400`) com código `ASSIGNEE_NOT_MEMBER`.
    - Máquina de estados simples: `open → done` (exige `assignee_id` definido — ao concluir sem responsável, rejeitar com `422`), `done → confirmed`, e permitir reabertura `done → open` ou `confirmed → open` limpando ou mantendo `assignee` conforme especificado de forma determinística (manter `assignee_id` na reabertura); qualquer outra transição arbitrária documentada como inválida é testada (ex.: transição desconhecida no JSON → `400`).
- **Fora de escopo:**
  - Não editar `main.go`, migration `002` nem pacotes `auth`, `team`, `booking`, `ledger`.
  - Não criar `PermissionRole`, RBAC granular por tarefa, quórum, lembretes push/WhatsApp automáticos nem comissão/financeiro atrelado a tarefa.
- **Arquivos permitidos:** `gateway/internal/tasks/**`
- **Critérios de Aceite verificáveis:**
  - Chamar geração das tarefas padrão 2 vezes para o mesmo jogo resulta em exatamente 5 registros (1 por `kind` de `bola`, `coletes`, `pagar_aluguel`, `levar_caixa`, `sumula`) sem erro de constraint.
  - Uma usuária com papel `membro` (sem ser `presidente`/`tesoureira`) consegue assumir uma tarefa para si (`assigneeId` = seu ID) e o ciclo `open → done → confirmed` persiste e retorna `assigneeName` correto.
  - Passar `assigneeId` de usuária que não pertence ao time da tarefa retorna `400` ou `422` com código de erro estável e não grava a atribuição; concluir tarefa sem responsável (`assignee_id` NULL) é rejeitado com `422`.
  - Teste de acesso cross-team: usuária sem membership no time alvo recebe `403`/`404` ao listar tarefas, gerar tarefas ou fazer `PATCH` numa `taskId` de outro time (inclusive chamando sob o `teamId` do time do qual ela participa, mas com `taskId` de outro time — query SQL filtra por `team_id`).
  - Nenhuma chamada de tarefa altera `memberships.role` (testado verificando papel da usuária antes e depois).
- **Comando de teste:** `cd gateway && go vet ./... && go test ./...` (foco adicional: `cd gateway && go test ./internal/tasks/...`)
- **Depende de:** FUT-01
- **Pode rodar em paralelo com quais IDs:** FUT-02, FUT-03, FUT-05

---

## FUT-08 — Tela de Tarefas da semana no Angular

- **ID:** `FUT-08`
- **Título:** Feature `tarefas`: escala rotativa das 5 tarefas do jogo com "Eu levo" e concluir/confirmar
- **Agente responsável:** `frontend-angular`
- **Contexto (2 linhas):**
  A organizadora sofre distribuindo tarefas repetitivas da pelada, mas responsabilidade do dia precisa ser simples e rotativa.
  A UI consome endpoints `/tasks` de FUT-07 e mostra claramente que tarefa não é papel fixo no grupo.
- **Escopo:**
  - Criar `app/src/app/features/tarefas/` com cliente HTTP tipado (`tarefas-api.service.ts`), store local da feature com signal privado + `asReadonly()` e `computed()` (`pendingCount`, `confirmedCount`, listas agrupadas por status) e componente `Tarefas` (`tarefas.ts`, `tarefas.html`, `tarefas.css`, `tarefas.spec.ts`, selector `app-tarefas`, classe `Tarefas`).
  - Carregar tarefas do jogo selecionado/recebido (input `gameId` via `input()` ou busca do próximo jogo ativo — definir interface simples: `input<string | null>()` para `gameId` com fallback para carregar o próximo jogo via API de games tipada local à feature quando input ausente, para o componente funcionar tanto isolado quanto embutido pelo shell em FUT-10).
  - Exibir as 5 tarefas traduzidas em PT-BR amigável ("Levar a bola", "Levar coletes", "Pagar/entregar o aluguel no campo", "Levar o caixa do racha", "Fazer a lista/súmula de presença"), responsável atual (`assigneeName` ou "Ninguém assumiu ainda") e badge de status (`Em aberto`, `Concluído`, `Confirmado`).
  - Botão "Eu levo" em tarefas ainda não assumidas (ou atribuídas a outra pessoa, permitindo troca voluntária) chama `PATCH` com `assigneeId` = `userId` da usuária autenticada (obtido do `AuthService` existente — `user()`/signal público do auth, sem ler `localStorage` manualmente) e status `open`. Botão de avançar status ("Marquei como feito" para `done`, "Confirmar" para `confirmed`) conforme status atual.
  - Select de troca de responsável alimentado pela lista de membros do time (carregada via `GET /api/teams/{teamId}/members`) usando Signal Forms (sem `[ngModel]`/`FormsModule`), além de opção "Liberar tarefa" (`assigneeId: null`, status `open`).
  - Texto de apoio visível: "Tarefas mudam toda semana: assumir uma tarefa não muda seu papel no racha." Estados vazio (jogo sem tarefas geradas → botão "Preparar tarefas deste jogo" chamando POST idempotente), carregando, erro com retry e sucesso; tratamento de `422 ASSIGNEE_NOT_MEMBER` com mensagem curta.
- **Fora de escopo:**
  - Não editar `app.ts`, `app.html`, `core/auth/**`, `core/team/**` nem outras features; não criar `provideRouter`.
  - Não criar notificações push/WhatsApp, gamificação/ranking público de quem trabalha mais nem permissões de RBAC novas.
- **Arquivos permitidos:** `app/src/app/features/tarefas/**`
- **Critérios de Aceite verificáveis:**
  - Clicar em "Eu levo" em uma tarefa `open` dispara `PATCH` com `assigneeId` igual ao `user.id` autenticado e atualiza a store imutavelmente com o item retornado pelo servidor (sem `.push()` em array de signal nem mutação de objeto).
  - Botões de status aparecem de acordo com o estado atual e fazem a transição `open → done → confirmed`, refletindo o badge e os `computed()` de contagem após sucesso do HTTP.
  - Estado sem tarefas mostra explicação e botão "Preparar tarefas deste jogo" que chama a geração idempotente e passa a exibir as 5 tarefas na tela; estado sem jogo ativo (`null`/404 de games) mostra mensagem orientando criar o jogo da semana sem quebrar o componente.
  - Erro `422`/`500` da API exibe mensagem em `<p role="alert">` e mantém a tarefa no estado anterior confirmado pelo servidor (testado com `provideHttpClientTesting`).
  - Testes Vitest passam com zero `any`, zero `ngModel`, labels associados a inputs/selects, `type="button"` em botões de ação, touch targets ≥44px e ícones (se houver) importados literalmente do Lucide.
- **Comando de teste:** `cd app && npm run test:run` (foco em `src/app/features/tarefas`) e `cd app && npm run build`
- **Depende de:** FUT-02, FUT-07
- **Pode rodar em paralelo com quais IDs:** FUT-04, FUT-06, FUT-09

---

## FUT-09 — Montagem final no `main.go` e teste de integração da jornada em Go

- **ID:** `FUT-09`
- **Título:** Integração das rotas de `booking`, `ledger` e `tasks` no servidor Go real e teste ponta a ponta da API
- **Agente responsável:** `go-developer`
- **Contexto (2 linhas):**
  FUT-03, FUT-05 e FUT-07 entregam handlers autocontidos em pacotes próprios para não brigarem por `main.go`.
  Esta issue monta todos no servidor real sob o middleware JWT existente e prova a jornada completa na mux de produção.
- **Escopo:**
  - Editar `gateway/cmd/api/main.go` apenas para instanciar os handlers de `internal/booking`, `internal/ledger` e `internal/tasks` com o `pgxpool` existente e chamá-los (`RegisterRoutes(mux, ...)` ou equivalente exportado por cada pacote), garantindo que todas as rotas `/api/...` passem por `authMiddleware` e checagem de membership de cada pacote.
  - Conferir se nenhuma rota nova sobrescreve ou captura rotas `/auth/...` (manter padrões `http.ServeMux` com método e path específicos, ex.: `"GET /api/teams/{teamId}/games"`).
  - Criar `gateway/cmd/api/main_test.go` montando o mesmo grafo de handlers (ou helper `newMux(deps)` extraído em `main.go` para que `main()` e o teste usem a exata mesma montagem de `http.ServeMux`, evitando testar um mux diferente do real) com repositórios/serviços mockados ou pool de teste quando `TEST_DATABASE_URL` estiver definido, testando via `httptest`:
    - Todas as rotas `/api/...` documentadas no OpenAPI retornam `401` quando chamadas sem `Authorization: Bearer`.
    - Fluxo feliz ponta a ponta da jornada principal (via mux real com camadas de domínio reais sobre store/repositório de teste ou Postgres de teste): autenticar usuário (mock do emissor/validador JWT ou token de teste válido via `token.NewManager` com secret de teste ≥32 chars) → criar time → segundo usuário entra por `inviteCode` → promover segundo usuário a `tesoureira` pelo `presidente` → criar jogo com `startsAt` → RSVP confirmado → gerar rateio → baixa manual Pix pela `tesoureira` → verificar `ledger` (`balanceCents`) → assumir/concluir tarefa → tentar acesso cross-team de um terceiro usuário alheio ao time e receber 403/404.
    - Verificação de não regressão nas rotas de auth existentes montadas (`/auth/...`) no mux.
- **Fora de escopo:**
  - Não editar arquivos de `gateway/internal/` fora de `gateway/cmd/api/**` (se houver incompatibilidade de interface ou bug de compilação em `booking`/`ledger`/`tasks`, parar e reportar o ajuste exato para execução serializada após o merge destas issues).
  - Não alterar `internal/auth`, `internal/token` ou chaves/segredos reais; não adicionar Stripe nem `goose`/dependência nova de framework.
- **Arquivos permitidos:** `gateway/cmd/api/main.go`, `gateway/cmd/api/main_test.go`
- **Critérios de Aceite verificáveis:**
  - Requisições `httptest` para todas as rotas `/api/...` do OpenAPI sem `Authorization: Bearer` recebem `401` na mux real montada em `main_test.go`.
  - Teste da jornada completa (criar time → entrar por código → promover tesoureira → jogo → RSVP → rateio com soma exata → baixa Pix da tesoureira → saldo do ledger correto → ciclo de tarefa) passa ponta a ponta contra a mux de produção montada por helper compartilhado.
  - Teste cross-team executado diretamente contra a mux montada confirma que um usuário autenticado fora do time recebe `403` ou `404` em rotas de jogo, cobrança/ledger e tarefa.
  - Rotas `/auth/email/register`, `/auth/email/login`, `/auth/me` e `/auth/refresh` continuam registradas e respondendo conforme comportamento anterior (sem conflito de padrão do `ServeMux`).
  - `cd gateway && go vet ./... && go test ./...` e `gofmt -l` nos arquivos alterados limpos.
- **Comando de teste:** `cd gateway && go vet ./... && go test ./...` (foco adicional: `cd gateway && go test ./cmd/api/... -v`)
- **Depende de:** FUT-03, FUT-05, FUT-07
- **Pode rodar em paralelo com quais IDs:** FUT-04, FUT-06, FUT-08

---

## FUT-10 — Navegação por abas no shell autenticado e validação final da jornada

- **ID:** `FUT-10`
- **Título:** Integração de Jogo, Caixa e Tarefas no shell Angular por Signals e aceite ponta a ponta da jornada
- **Agente responsável:** `frontend-angular`
- **Contexto (2 linhas):**
  FUT-02 ligou `Rachas` ao shell e FUT-04, FUT-06 e FUT-08 entregaram os componentes isolados e testados.
  Fecha-se aqui a casca única do MVP por signals (sem `provideRouter`), com validação visual/mobile e smoke da jornada principal.
- **Escopo:**
  - Editar `app/src/app/app.ts` e `app/src/app/app.html` para criar um shell do MVP autenticado por signals com view state explícito (`signal<'rachas' | 'jogo' | 'caixa' | 'tarefas'>()` no componente `App`, sem criar router). Estilos de layout do shell podem ficar em `styles` encapsulados de `app.ts` ou no `app/src/app/app.css` (opcional: criar somente se referenciado via `styleUrl`/`styleUrls` em `app.ts`).
  - Quando autenticada e com racha ativo em `TeamContext`: renderizar barra de navegação (`<nav aria-label="Navegação do racha">` com botões `type="button"` e estado ativo exposto por `[class.active]` + `aria-current`/`aria-pressed` adequado ao padrão botões) com as opções "Racha" (membros/convite — `<app-rachas/>`), "Jogo" (`<app-jogo/>`), "Caixa" (`<app-caixa/>`) e "Tarefas" (`<app-tarefas/>`), incluindo apenas identificadores literais no array `imports` do componente e Lucide icons importados literalmente se usados.
  - Quando autenticada e ainda **sem** racha ativo: exibir diretamente `<app-rachas/>` para criar ou entrar por código antes de mostrar as abas de jogo/caixa/tarefas (evitar abas quebradas sem `teamId`). Manter o botão de sair (`AuthService.logout()` ou método exposto pelo `AuthService` existente) acessível no topo/cabeçalho sem criar tela nova de settings.
  - Preservar integralmente o comportamento pré-existente: splash/initializing enquanto `auth.initializing()` for true, `<app-login/>` quando `!auth.isAuthenticated()` e lógica de `onboarding.completed()` que já estiver em `app.ts`/`app.html` (se o onboarding prévio bloquear o MVP após login, garantir que a transição do onboarding conduza ao shell do MVP em vez de tela vazia — sem reescrever `features/onboarding`).
  - Garantir layout responsivo 375px e 1440px sem scroll horizontal, abas com touch targets ≥44px e foco `:focus-visible` visível; atualizar/criar testes em `app/src/app/app.spec.ts` (se o arquivo não existir, criá-lo — cobre o glob de `app/src/app/app.spec.ts`) para os estados da casca.
  - Executar verificação integrada local (`go run ./cmd/api` com Postgres do compose e `npm start` em `app/`) do fluxo manual assistido: login por e-mail → criar racha → copiar código → segunda conta entra por código → criar jogo → RSVP → lista/rateio → baixa manual pela tesoureira → saldo/extrato atualizado → tarefa "Eu levo". Registrar evidências separando **executado e testado**, **escrito mas não executado** e **bloqueado por dependência externa**.
- **Fora de escopo:**
  - Não adicionar `provideRouter` nem rotas de URL; não modificar componentes internos de `features/jogo`, `features/caixa`, `features/tarefas` (se algo quebrar na integração de seletores/inputs, corrigir exclusivamente o mapeamento em `app.ts`/`app.html` ou reportar bloqueio de interface).
  - Não alterar backend Go; não incluir placar ao vivo, Stripe, marketplace ou push notifications.
- **Arquivos permitidos:** `app/src/app/app.ts`, `app/src/app/app.html`, `app/src/app/app.spec.ts`, `app/src/app/app.css`
- **Critérios de Aceite verificáveis:**
  - Usuária autenticada com racha ativo navega pelas 4 abas (`Racha`, `Jogo`, `Caixa`, `Tarefas`) por signal (`@if`) sem recarregar a página, sem `provideRouter` e com indicador visual/acessível da aba ativa (`app.spec.ts` clicando nos botões reais do DOM e aguardando `fixture.whenStable()`).
  - Usuária autenticada sem racha selecionado vê apenas o fluxo `<app-rachas/>` para criar/entrar em um racha (não vê telas de caixa/jogo quebradas) e passa a ter as abas disponíveis após selecionar/criar um racha.
  - Logout chama o método do `AuthService` e a casca volta a renderizar `<app-login/>` sem erro de console; gates de `auth.initializing()` e onboarding existente continuam cobertos por teste.
  - `npm run build` e `npm run test:run` passam integralmente sem erros; estrutura HTML balanceada, botões com `type` e `aria-label`/texto acessível, ícones sem emoji e zero uso de `any`.
  - Smoke manual local da jornada principal ("organizar o jogo desta semana e fechar o rateio do aluguel") executado e reportado com evidências, ou explicitamente reportado com causa e bloqueio caso credenciais/ambiente local impeçam (OAuth externo Google/Apple sem Client ID pode ser testado apenas por e-mail/senha, conforme `FEATURE_LOGIN.md`).
- **Comando de teste:** `cd app && npm run test:run` (foco em `src/app/app.spec.ts`) e `cd app && npm run build`
- **Depende de:** FUT-02, FUT-04, FUT-06, FUT-08, FUT-09
- **Pode rodar em paralelo com quais IDs:** nenhuma
