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


---

# Incremento Lote 4 — Home / Racha (FUT-13 a FUT-18)

Incremento definido em sessão de **brainstorm e planejamento em 2026-12-28** (sem implementação de código nesta sessão), posterior a FUT-01..FUT-12 já mergeadas.

- **Spike / plano para o Tech Lead:** `docs/arch/PLANO-LOTE4.md` (contrato detalhado, fórmulas, portões de merge e worktrees).
- **Prompts completos autocontidos por história:** `docs/arch/issues/fut-13-*.md` a `fut-18-*.md` (cada história abaixo referencia seu arquivo de prompt completo). Use em sessão nova com `kimi -w <worktree> --agent <agente>`, `/model` = K3.2 Flash e `/effort` = `high`.

## Dúvidas do brainstorm respondidas (decisões do usuário)

Todas as perguntas obrigatórias foram feitas ao usuário antes de gerar as histórias, após verificação do código real de `app/` e `gateway/`:

1. **Itens por página na lista de membros:** **5** por página, paginação no cliente (o `GET .../members` não pagina no servidor). Botões Anterior/Próxima, indicador `Página X de Y` e página resetada para 1 ao trocar de racha ativo.
2. **Mensagem WhatsApp (fixa ou personalizável + texto exato):** **template fixo** (não editável na tela): `Olá, {nome}! Sua cota da quadra ({data}) é de R$ {valor}. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!`
   - `{valor}` = valor numérico em PT-BR com 2 casas e **sem** símbolo `R$` (ex.: `22,22` → `R$ 22,22`).
   - `{data}` = `dd/MM/yyyy` (data do próximo jogo no modo `diaria`; data de vencimento do mês corrente no modo `mensal`).
3. **Como calcular "quanto falta para pagar a quadra":** **aluguel − pagos**. No diário: `max(0, rentAmountCents do próximo jogo − soma de amountCents das charges PAID do jogo)`. No mensal: `max(0, monthlyTargetCents − paidCents)` (`remainingCents` do resumo mensal). Sempre formatado em BRL com centavos.
4. **Quem vê/aciona o botão de cobrança e histórico:** visível **somente** quando a role da usuária logada **no racha ativo** (`TeamContext.activeRole()`) for `'presidente'` ou `'tesoureira'`, e apenas nas linhas de membros com pagamento **pendente** (`PENDING`). O usuário reforçou: *"a role é específica para cada racha; se a pessoa for presidente em um racha e membro em outro, as visões devem ser diferentes"*. **Sem histórico de cobranças.** Complemento definido no brainstorm: botão **"Dar baixa"** da mensalidade mensal na Home **exclusivo da `tesoureira`** (presidente cobra, não dá baixa).
5. **Backend já possui endpoints ou precisa criar?** Verificado no código e confirmado pelo usuário: **já possui** racha (`GET /api/teams/{teamId}`), membros (`GET .../members`), próximos jogos (`GET .../games?upcoming=true`) e cobranças por jogo (`GET .../games/{gameId}/charges`) — **reutilizados** no modo diário. Backend **novo** só foi necessário para a periodicidade mensal decidida na pergunta 6 (colunas em `teams`, tabela `monthly_fees` e endpoints `/monthly-fees`).
6. **Regra de negócio do rateio (correção de rota):** ao criar o racha não existia periodicidade; passa a ser obrigatória na criação:
   - **"diária"** = reserva por um dia / por pelada: rateio com o valor da diária dividido pelos participantes na hora (por jogo; regra atual do backend por confirmados).
   - **"mensal"** = mensalista: rateio feito durante o mês com **dia fixo de pagamento** (`paymentDueDay` inteiro de 1 a 28 informado na criação). Fórmula: **custo mensal ÷ membros do racha** (`rent_amount_cents` do racha × ocorrências do `weekday` no mês corrente; fallback determinístico de 4 jogos se `weekday` vazio), divisão igualitária em centavos com resto de R$0,01 distribuído por `user_id ASC`. **Geração automática e idempotente** na consulta; select na criação com **default `diaria`**; rachas antigos recebem `diaria` via migration.
7. **Ambiente sem WhatsApp (desktop sem app, etc.):** abre o link `https://wa.me/?text=<encodeURIComponent(texto)>` em nova aba (`window.open(url, '_blank', 'noopener')`, deixando o SO/WhatsApp Web resolver) **e oferece fallback com botão "Copiar mensagem"** (`navigator.clipboard.writeText`, com feedback `role="status"` e exibição do texto completo na tela caso a Clipboard API falhe ou esteja indisponível). O número de telefone nunca é buscado, exibido nem incluído no link — o contato é escolhido manualmente dentro do WhatsApp.
8. **Extra (impacto em quem tem 0 rachas):** `app.html` renderiza `<app-rachas/>` quando `activeTeamId()` é `null`. Decisão: **com racha ativo**, remover todas as 4 seções antigas e mostrar só a nova seção (seletor de racha já está no topo da Home); **sem racha ativo (0 rachas)**, manter estado vazio + criar racha + entrar por código em `<app-rachas/>` para não travar onboarding/entrada.
9. **Papéis/funções exibidos (suposição registrada):** o texto citou "limitar a 5 funções: membro, presidente, tesoureiro". Como `memberships.role` tem exatamente 3 valores (`presidente`, `tesoureira`, `membro`), o backlog interpreta como limitar aos papéis do domínio sem criar roles novas, exibindo `Presidente`, `Tesoureira` e `Membro`. Isolamento contábil também assumido: mensalidade (`monthly_fees`) tem baixa própria e não altera `ledger_entries`/`charges` da aba Caixa.

## Regras globais específicas do Lote 4 (adicionais às regras gerais do projeto)

- **Contrato OpenAPI único primeiro:** FUT-13 atualiza `docs/arch/openapi-slice1.yaml` com os novos campos de `Team`/`CreateTeamRequest` e as rotas `/monthly-fees` **antes** das demais issues de Go/Angular que consomem esse contrato. Depois de FUT-13 mergeada, `openapi-slice1.yaml` fica congelado para FUT-14, FUT-15, FUT-16 e FUT-18 (divergências reais são reportadas como bloqueio para o Tech Lead).
- **Migration `002_mvp_slice.sql` intocada:** toda mudança de banco do Lote 4 vai na nova `gateway/internal/team/migrations/003_payment_periodicity.sql`, idempotente (rodada 2x seguidas sem erro, com `ADD COLUMN IF NOT EXISTS`, `CREATE TABLE IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS` e constraints adicionadas via blocos `DO $$ ... pg_constraint ... $$`). Total de tabelas do schema passa de 7 para 8 (`monthly_fees`), dentro do teto ≤9.
- **Retrocompatibilidade:** `POST /api/teams` sem `paymentFrequency` continua criando racha (assume `'diaria'`, `paymentDueDay` `null`), mantendo testes E2E e clientes anteriores verdes. Em TS, `paymentFrequency?`/`paymentDueDay?` são opcionais em `Team` para não quebrar factories literais existentes.
- **Privacidade por não utilização (telefone):** proibido buscar, modelar, exibir, logar ou concatenar número de telefone em qualquer fluxo de cobrança. Links do WhatsApp são sempre `https://wa.me/?text=<texto>` (sem telefone no path).
- **RBAC financeiro:** baixa manual de mensalidade (`POST .../monthly-fees/{userId}/settle` e botão "Dar baixa") é exclusiva de `tesoureira`. Cobrança WhatsApp na UI (`presidente` ou `tesoureira`) usa `TeamContext.activeRole()` do **racha ativo**, nunca papel global. Backend continua checando membership e papel por SQL em `memberships`; toda rota `/api/...` passa por `AuthMiddleware` existente e `auth.UserIDFromContext`, retornando `403`/`404` em cross-team e `{ "error": { "code", "message" } }` em erros.
- **Stack e padrões travados:** zero dependências novas (`go.mod`/`go.sum` e `package.json`/`package-lock.json` congelados). Go stdlib `net/http` + `pgx` com SQL parametrizado; testes unitários rodam sem Postgres (`TEST_DATABASE_URL` só habilita testes SQL adicionais com `t.Skip` quando ausente). Angular 22.3 zoneless, OnPush implícito, classes sem sufixo `Component`, padrão 2025 (`nome.ts`/`.html`/`.css`), `@Service()` + `inject()`, signals imutáveis, Signal Forms `[formField]` sem `name`/`maxlength` manual (NG8022), sem `provideRouter`, sem editar `app.ts`/`app.html`/`core/auth/**`, zero `any`/`ngModel`/`emoji`, Lucide literal, touch targets ≥44px e `:focus-visible` visível.
- **Doutrina de tamanho e git:** funções ≤ 80 linhas e arquivos de produção ≤ 250 linhas quando viável (specs podem exceder com helpers/testes pequenos). Proibido `git push`, merge em main ou commit em main por agentes; worktrees limpas com `git add` explícito (nunca `git add -A` com `node_modules` symlinkado).

## Tabela de lotes paralelizáveis e Sessões A/B/C

| Lote | Histórias (agentes) | Depende de (merge na `main` local) | Arquivos permitidos são disjuntos? | Mapeamento Sessões A/B/C |
|---|---|---|---|---|
| **Lote 1** (2 em paralelo) | **FUT-13** (`go-developer`), **FUT-17** (`frontend-angular`) | Nenhuma (após commitar plano/backlog na `main` limpa) | **Sim:** FUT-13 só toca `openapi-slice1.yaml`, `gateway/**` (`team` e `main.go`); FUT-17 só toca `app/.../rachas/charge-button/**` | **Sessão B (base Go/contrato):** FUT-13. **Sessão A (UI Angular/WhatsApp):** FUT-17. |
| **Lote 2** (3 em paralelo) | **FUT-14** (`go-developer`), **FUT-15** (`frontend-angular`), **FUT-16** (`frontend-angular`) | **FUT-13** mergeada na `main` | **Sim:** FUT-14 só toca `gateway/internal/fees/**` + `main.go`/`main_test.go`; FUT-15 só `core/team/team.model.ts` + `create-racha-form/**`; FUT-16 só `rachas.ts/html/css`, `rachas*.spec.ts`, `summary/**` e (só mocks HTTP) `app.spec.ts` | **Sessão B (Backend Go — só mensalidade):** FUT-14. **Sessão A (UI Angular):** FUT-15 e FUT-16. |
| **Lote 3** (serial) | **FUT-18** (`frontend-angular`) | **FUT-14, FUT-15, FUT-16 e FUT-17** mergeadas na `main` | N/A (única em execução) | **Sessão A (integração UI e aceite):** FUT-18. |

- **O que foi abolido:** não existe mais "Lote B — Backend Go de cobrança WhatsApp" nem histórico de cobrança no servidor. WhatsApp é só deep link + clipboard em Angular.
- **Sessão C (server-side para WhatsApp):** **não necessária** e fora do escopo.

---

## FUT-13 — Contrato OpenAPI do Lote 4, migration 003 e periodicidade no domínio `team` Go

- **ID:** `FUT-13`
- **Título:** Periodicidade de pagamento em `teams` (migration 003 idempotente + CRUD `team`), contrato OpenAPI das mensalidades e retrocompatibilidade de criação
- **Agente responsável:** `go-developer`
- **História:** Como organizadora ou tesoureira de um racha, quero definir na criação do racha a periodicidade do pagamento da quadra (`diaria` ou `mensal`) e o dia de vencimento quando mensal, para que o rateio da Home use a regra certa desde o início.
- **Contexto (2 linhas):**
  `team` em Go já faz CRUD de rachas (`teams` com `rent_amount_cents`, `weekday` etc.) e migrations embutidas via `team.MigrationSQL` executada em `newPool` (`gateway/cmd/api/main.go`).
  FUT-14 (backend mensalidades) e FUT-15/FUT-16 (Angular) precisam de contrato OpenAPI único e schema prontos para trabalhar em paralelo.
- **Escopo:**
  - Atualizar `docs/arch/openapi-slice1.yaml` sem renomear/remover rotas ou campos anteriores:
    - Enum `PaymentFrequency` (`[diaria, mensal]`); em `Team` adicionar `paymentFrequency` (obrigatório na resposta) e `paymentDueDay` (integer `minimum: 1`, `maximum: 28`, `nullable: true`); em `CreateTeamRequest` adicionar `paymentFrequency` (opcional, default documentado `diaria`) e `paymentDueDay` (opcional, nullable).
    - Documentar `GET /api/teams/{teamId}/monthly-fees` (query `month` opcional `YYYY-MM`, resposta `200` `MonthlyFeesResponse`: `month`, `paymentFrequency`, `dueDay` nullable, `dueDate` string `YYYY-MM-DD` nullable, `monthlyTargetCents`, `baseAmountCents`, `paidCents`, `remainingCents`, `fees: MonthlyFeeItem[]` onde item tem `userId`, `name`, `role` enum `presidente|tesoureira|membro`, `amountCents`, `status` `PENDING|PAID`, `paidAt` date-time nullable) e `POST /api/teams/{teamId}/monthly-fees/{userId}/settle` (body opcional `{ month?: "YYYY-MM" }`, `200` com `userId`, `month`, `amountCents`, `status: "PAID"`, `paidAt`). Documentar 400/401/403/404/422 aplicáveis com erro JSON `{ "error": { "code", "message" } }`, descrição de geração automática idempotente no GET e baixa exclusiva de `tesoureira` no settle, e ausência de telefone nos schemas.
  - Criar `gateway/internal/team/migrations/003_payment_periodicity.sql` (idempotente):
    - `ALTER TABLE teams ADD COLUMN IF NOT EXISTS payment_frequency text NOT NULL DEFAULT 'diaria';` e `payment_due_day integer`.
    - Constraints via blocos `DO $$ ... pg_constraint ... $$` (Postgres não tem `ADD CONSTRAINT IF NOT EXISTS`): CHECK `payment_frequency IN ('diaria','mensal')`, CHECK `payment_due_day IS NULL OR payment_due_day BETWEEN 1 AND 28` e CHECK `payment_frequency <> 'mensal' OR payment_due_day IS NOT NULL`.
    - `CREATE TABLE IF NOT EXISTS monthly_fees` (`id uuid PK DEFAULT gen_random_uuid()`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `reference_month date NOT NULL`, `user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `amount_cents integer NOT NULL CHECK (amount_cents >= 0)`, `status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','PAID'))`, `paid_at timestamptz NULL`, `paid_by uuid NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`) + `CREATE UNIQUE INDEX IF NOT EXISTS` em `(team_id, reference_month, user_id)` e índice de apoio.
    - Exportar `team.PaymentMigrationSQL` via `//go:embed` em `migrations.go` (sem alterar `MigrationSQL`). Em `main.go`, apenas em `newPool`, executar `pool.Exec(ctx, team.PaymentMigrationSQL)` logo após `team.MigrationSQL` com erro `fmt.Errorf(...)` contextualizado.
  - Em `gateway/internal/team/`:
    - Constantes `PaymentFrequencyDiaria = "diaria"`, `PaymentFrequencyMensal = "mensal"`. Campos `PaymentFrequency string \`json:"paymentFrequency"\`` e `PaymentDueDay *int \`json:"paymentDueDay"\`` em `Team` e `CreateTeamInput`.
    - `createTeamRequest` com `PaymentFrequency string` e `PaymentDueDay *int`. Validação no `CreateTeam` do service: `paymentFrequency == ""` vira `'diaria'`; valor diferente de `diaria`/`mensal` → `400 VALIDATION_ERROR`; `mensal` exige `paymentDueDay` não-nulo em `1..28` (`400` caso contrário); `diaria` rejeita com `400` se `paymentDueDay` preenchido fora de `1..28` e normaliza `paymentDueDay` para `nil`.
    - Atualizar `teamColumns`, `scanTeam`, `CreateTeam` (`INSERT ... RETURNING` ou query pós-insert) e todas as queries de leitura (`ListByUser`, `GetForMember`, `FindByInviteCode`/`Join` conforme implementação) para selecionar/gravar e devolver `payment_frequency` e `payment_due_day` com SQL parametrizado, garantindo ordem de colunas consistente.
- **Fora de escopo:**
  - Não implementar handlers de `monthly-fees` nem pacote `gateway/internal/fees/**` (fica para FUT-14; FUT-13 só escreve o OpenAPI e a tabela).
  - Não alterar `002_mvp_slice.sql`, `auth/**`, `token/**`, `ledger/**`, `booking/**`, `tasks/**`, `go.mod`/`go.sum` nem `app/**`; não criar campo telefone; não adicionar rotas novas em `team.RegisterRoutes`; não editar `domainRegistrars` em `main.go`.
- **Arquivos permitidos:** `docs/arch/openapi-slice1.yaml`, `gateway/internal/team/**` (incluindo `migrations/003_payment_periodicity.sql`), `gateway/cmd/api/main.go` (apenas `newPool`), `gateway/cmd/api/main_test.go` (apenas se indispensável para ajustar subida de migrations sem alterar asserções de negócio).
- **Critérios de Aceite verificáveis:**
  - `docs/arch/openapi-slice1.yaml` é YAML válido, contém todas as rotas anteriores de FUT-01..09 inalteradas e documenta campos e 2 endpoints novos exatamente com os tipos/nullables/envelopes especificados.
  - Rodar `002` e `003` **duas vezes seguidas** em Postgres (`TEST_DATABASE_URL`) não gera erro; rachas inseridos antes da `003` ficam com `payment_frequency = 'diaria'` e `payment_due_day NULL`; `monthly_fees` existe (total de tabelas do schema = 8) com unicidade de `(team_id, reference_month, user_id)` funcionando.
  - `POST /api/teams` sem `paymentFrequency` retorna `201` com `"diaria"` e `paymentDueDay: null`; com `{ "paymentFrequency": "mensal", "paymentDueDay": 10 }` persiste e retorna `mensal`/`10` (também presentes em `GET /api/teams` e `GET /api/teams/{teamId}`); `mensal` sem dia ou com dia `0`/`29` e `paymentFrequency: "semanal"` retornam `400` `VALIDATION_ERROR`; `diaria` retorna `paymentDueDay: null`.
  - `cd gateway && gofmt -l internal/team cmd/api` vazio, `go vet ./...` limpo e `go test ./...` verde (com `TEST_DATABASE_URL` quando disponível, inclusive `TestJornadaCompletaE2E` sem regressão).
- **Comando de teste:** `cd gateway && go vet ./... && go test ./...` (e com Postgres local: `cd gateway && TEST_DATABASE_URL=<url> go test ./internal/team/... ./cmd/api/... -count=1`)
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-17
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-13-periodicidade-contrato-migration-team.md`. Resumo: implementar somente FUT-13 em `kimi -w fut-13-periodicidade-base --agent go-developer`, lendo `BACKLOG.md` (seção FUT-13), `PLANO-LOTE4.md` (§0–§3) e `gateway/internal/team/**`; entregar OpenAPI delta (`PaymentFrequency`, `paymentDueDay`, schemas/rotas `/monthly-fees` com array `fees`), migration 003 idempotente (`PaymentMigrationSQL` aplicada em `newPool`), CRUD `team` retornando/validando periodicidade com default `'diaria'`; testes unitários + SQL `TEST_DATABASE_URL` (`t.Skip` sem banco), `go vet ./... && go test ./...` verdes, sem editar `002` nem fora dos arquivos permitidos.

---

## FUT-14 — Domínio `fees` em Go: resumo mensal auto-gerado idempotente, listagem com papéis e baixa manual exclusiva da tesoureira

- **ID:** `FUT-14`
- **Título:** Backend mensalidades em pacote isolado `gateway/internal/fees` (`GET` resumo mensal auto-idempotente e `POST` baixa da tesoureira) montado no `main.go`
- **Agente responsável:** `go-developer`
- **História:** Como membro de um racha mensalista, quero ver a meta do mês, a parcela por membro em centavos, quanto falta e quem está pendente, e como tesoureira quero dar baixa manual na mensalidade paga para acompanhar o fechamento da quadra no mês.
- **Contexto (2 linhas):**
  FUT-13 já criou as colunas `payment_frequency`/`payment_due_day` em `teams` (via migration 003 aplicada em `newPool`) e a tabela `monthly_fees`, e fixou o contrato no OpenAPI.
  `charges` existente é amarrada a `(game_id, rsvp_id)` e não atende mensalidade por membro; por isso `fees` usa tabela e pacote próprios isolados de `ledger` para não regredir Caixa.
- **Escopo:**
  - Criar `gateway/internal/fees/` (`model.go`, `repository.go`/`repo.go`, `service.go`, `handler.go` e testes) com acesso `pgx` SQL parametrizado (`$1...`) direto a `teams`, `memberships`, `users` e `monthly_fees` — **sem importar** `ledger`, `team`, `booking` ou `tasks`, usando apenas `auth.UserIDFromContext` para o ID da usuária. Assinaturas no estilo de `tasks`: `NewPgRepository(pool)`, `Repository` interface, `NewService(repo)` com relógio injetável (`now func() time.Time` default `time.Now` para testar virada de mês sem `Sleep`) e `NewHandler(repo)` + `RegisterRoutes(mux *http.ServeMux, h *Handler)`.
  - Rotas registradas: `GET /api/teams/{teamId}/monthly-fees` (query `month` opcional `YYYY-MM`, default ano/mês de `now()`; formato inválido → `400` `VALIDATION_ERROR`) e `POST /api/teams/{teamId}/monthly-fees/{userId}/settle` (body JSON opcional `{ "month"?: "YYYY-MM" }` aceitando body vazio/EOF sem erro; `month` inválido → `400`).
  - **RBAC por SQL em `memberships`:** checar `role` de `(team_id, userID)`; sem membership no time → `403` `FORBIDDEN` (ou `404` sem vazar existência, conforme OpenAPI); `GET` permitido a `presidente`, `tesoureira` e `membro`; `POST .../settle` permitido **somente** a `tesoureira` (`presidente`/`membro` recebem `403` código `FORBIDDEN_ROLE`). `userId` alvo precisa ter membership no mesmo `team_id` (`404` conforme OpenAPI — não alterar fee de outro time). Sem `userID` no contexto → `401`.
  - **Função pura `GamesInMonth(weekday, year, month)`:** mapeia `'segunda-feira'`, `'terça-feira'`, `'quarta-feira'`, `'quinta-feira'`, `'sexta-feira'`, `'sábado'`, `'domingo'` para `time.Weekday` e conta ocorrências exatas no mês (4 ou 5); `weekday` vazio/desconhecido retorna fallback **`4`**.
  - **`GET` resumo mensal (auto-geração idempotente em transação `BEGIN`/`COMMIT`/`ROLLBACK`):**
    - `monthlyTargetCents = rent_amount_cents * GamesInMonth(...)` quando `payment_frequency = 'mensal'` e `rent_amount_cents > 0` e `n = COUNT(memberships do time) > 0`. `baseAmountCents = floor(monthlyTargetCents / n)`, resto `rem = monthlyTargetCents % n`.
    - Se mês ainda não tem nenhuma linha em `monthly_fees` (geração inicial): inserir 1 linha por membro ativo com `base` (ou `base + 1` para os primeiros `rem` em `ORDER BY user_id ASC`), garantindo `SUM(amount_cents) == monthlyTargetCents` exato, com `ON CONFLICT (team_id, reference_month, user_id) DO NOTHING`.
    - Se mês já tem linhas: inserir apenas membros ativos sem linha (ex.: recém-entrada) com `amountCents = baseAmountCents` e `ON CONFLICT DO NOTHING`, **sem alterar linhas existentes** (nem `PENDING` nem `PAID`).
    - Casos sem geração (`payment_frequency != 'mensal'`, ou `rent_amount_cents == 0` ou `n == 0`): não inserir nada e retornar `200` com `paymentFrequency` real do racha, `dueDay`/`dueDate` coerentes (`dueDate` em `YYYY-MM-DD` calculado de `month`+`dueDay` quando mensal com `dueDay` não-nulo, senão `null`), totais (`monthlyTargetCents`, `baseAmountCents`, `paidCents`, `remainingCents`) zerados e `fees: []`.
    - Caso mensal elegível: `fees` lista 1 item por membro com `userId`, `name` (de `users.name`), `role` (de `memberships.role`), `amountCents`, `status` (`PENDING`/`PAID`) e `paidAt` (`null` quando pendente), ordenados por `name ASC, userId ASC`; `paidCents` = `COALESCE(SUM(amount_cents), 0)` das `PAID` do mês; `remainingCents` = `max(0, monthlyTargetCents - paidCents)` (nunca negativo). **Nunca** retornar telefone nem e-mail em `MonthlyFeesResponse`/`fees`.
  - **`POST .../settle` transacional e idempotente:** após checar `tesoureira` e membership do alvo, garantir linha do mês (reutilizando rotina idempotente de geração do mês em `tx` se racha mensal com aluguel > 0; se não houver linha elegível responder `404` `NOT_FOUND` conforme OpenAPI) e executar `UPDATE monthly_fees SET status='PAID', paid_at=COALESCE(paid_at, $now), paid_by=$user WHERE team_id=$team AND user_id=$target AND reference_month=$ref` passando `now()` injetado como parâmetro SQL (não depender de `now()` do banco). Retorna `200` com `userId`, `month`, `amountCents`, `status: 'PAID'` e `paidAt` original — repetida/concorrente preserva o `paidAt` da primeira baixa. **Não** escreve em `ledger_entries` nem altera `charges`.
  - **Montagem em `main.go`:** editar somente `domainRegistrars(pool)` (instanciar `fees.NewHandler(fees.NewPgRepository(pool))` e adicionar registrar `fees.RegisterRoutes`) sem alterar `newMux`, `newPool` ou CORS, mantendo `main.go` ≤ 250 linhas. Garantir também que testes de `401` sem Bearer de `main_test.go` (ou novo teste em `main_test.go`/`fees`) cobrem as 2 rotas na mux real.
  - **Testes:**
    - Unitários com repo fake em memória (`go test` passando sem Postgres): `GamesInMonth` provando mês de 4 e mês de 5 ocorrências + fallback 4 para `weekday` `""`; soma exata de centavos com resto (`base`/`base+1`); chamar `GET` 2x não duplica nem reescreve; novo membro depois recebe linha sem alterar antigas; `remainingCents` nunca negativo; `fees` com `name`/`role` e sem `email`/telefone; `401` sem userID, `403` cross-team (inclusive path `teamId` de time onde tem membership passando `userId` alvo de outro time no `settle` → sem efeito na mensalidade do outro time), `presidente`/`membro` → `403 FORBIDDEN_ROLE` no settle mas `200` no GET, `tesoureira` baixa 2x mantém mesmo `paidAt`; aluguel 0 não gera fee; nada vai para `ledger_entries`/`charges` (fake apenas expõe método de `monthly_fees`).
    - Integração SQL com `TEST_DATABASE_URL` (`t.Skip` apenas quando ausente): aplica `auth.MigrationSQL`, `team.MigrationSQL` e `team.PaymentMigrationSQL`; prova `COUNT` único sob geração repetida/concorrente, soma exata e baixa concorrente de 2 goroutines preservando `paid_at` único.
- **Fora de escopo:**
  - Não editar `internal/ledger/**`, `team/**`, `booking/**`, `tasks/**`, `auth/**`, `token/**`, migrations existentes (nem criar migration nova — `003` é de FUT-13), `docs/arch/openapi-slice1.yaml` (contrato congelado — divergência é reportada como bloqueio), `go.mod`/`go.sum` nem `app/**`.
  - Não criar estorno de mensalidade, job cron externo, envio WhatsApp server-side, histórico de cobranças ou integração com `ledger_entries`/saldo do Caixa.
- **Arquivos permitidos:** `gateway/internal/fees/**`, `gateway/cmd/api/main.go` (apenas `domainRegistrars` e import de `fees`), `gateway/cmd/api/main_test.go` (apenas adicionar rotas ao teste de `401` e/ou smoke adicional sem remover testes existentes).
- **Critérios de Aceite verificáveis:**
  - Na mux real montada (`domainRegistrars`), as 2 rotas retornam `401` sem Bearer, `403`/`404` para quem não é membro do `teamId` e respostas `200` conformes ao OpenAPI para membros.
  - Geração mensal é automática, idempotente e com soma exata: `rent = 20000` (R$ 200,00), 4 jogos no mês e 4 membros → `monthlyTargetCents = 80000` (R$ 800,00), `baseAmountCents = 20000` e 4 `fees` de `20000`; após baixa da mensalidade de 1 membro pela tesoureira → `paidCents = 20000` e `remainingCents = 60000` (R$ 600,00). Mês de 5 ocorrências usa meta `5 × rent`; `weekday` vazio usa 4.
  - Baixa repetida e concorrente não duplica efeito (`paidAt` original preservado, `paidCents` soma o valor 1 vez); `presidente` e `membro` recebem `403 FORBIDDEN_ROLE` no settle; cross-team retorna `403`/`404`; nenhuma chamada de `fees` grava em `ledger_entries` ou altera `charges`/`game_sessions`.
  - `cd gateway && gofmt -l internal/fees cmd/api` vazio e `go vet ./... && go test ./...` passam **sem** `TEST_DATABASE_URL` e também passam com Postgres real quando `TEST_DATABASE_URL` está definido.
- **Comando de teste:** `cd gateway && go vet ./... && go test ./...` (foco adicional: `cd gateway && go test ./internal/fees/...`; com Postgres: `TEST_DATABASE_URL=<url> go test ./internal/fees/... ./cmd/api/... -count=1`)
- **Depende de:** FUT-13
- **Pode rodar em paralelo com quais IDs:** FUT-15, FUT-16 (e não tem overlap com FUT-17 caso ainda esteja aberta)
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-14-backend-monthly-fees.md`. Resumo: implementar FUT-14 em `kimi -w fut-14-monthly-fees --agent go-developer` após FUT-13 mergeada; ler contrato exato de `/monthly-fees` em `openapi-slice1.yaml` e segui-lo à risca (envelope `fees`, campos e códigos); criar `gateway/internal/fees/` isolado sem importar `ledger`/`team`/`booking`/`tasks`, relógio injetável, SQL `pgx` parametrizado e transacional, RBAC `tesoureira` no settle, `GamesInMonth` com fallback 4, auto-geração `ON CONFLICT DO NOTHING` preservando `paid_at` com `COALESCE(paid_at, $now)`; montar apenas em `domainRegistrars` e rodar `go vet`/`go test` offline e com `TEST_DATABASE_URL` quando disponível.

---

## FUT-15 — Periodicidade e dia de vencimento no formulário de criação de racha (Angular)

- **ID:** `FUT-15`
- **Título:** Select obrigatório de periodicidade (`diaria`/`mensal`, default `diaria`) e dia de vencimento condicional 1–28 em `CreateRachaForm` e tipos TS
- **Agente responsável:** `frontend-angular`
- **História:** Como organizadora de um racha, quero escolher a periodicidade do pagamento da quadra (por pelada ou mensal) e o dia de vencimento quando mensal ao criar o racha, para que o cálculo do rateio da Home siga essa periodicidade.
- **Contexto (2 linhas):**
  `CreateRachaForm` já usa Signal Forms com `[formField]` e é reutilizado em Ajustes ("Criar novo racha") e no estado de 0 rachas da Home — basta estendê-lo para que todos esses pontos enviem a periodicidade.
  Specs legados de `app.spec.ts` e `settings.spec.ts` usam `toMatchObject` no body do POST e toleram campos extras.
- **Escopo:**
  - Em `app/src/app/core/team/team.model.ts`: exportar `type PaymentFrequency = 'diaria' | 'mensal'`; adicionar `paymentFrequency?: PaymentFrequency` e `paymentDueDay?: number | null` (opcionais) em `Team` e `CreateTeamRequest`. Não editar `team-api.service.ts` (já envia `CreateTeamRequest` no POST).
  - Em `create-racha-form.ts`:
    - Adicionar ao model `paymentFrequency: PaymentFrequency` (inicial `'diaria'`) e `paymentDueDay: string` (inicial `'10'`), restaurados no reset pós-sucesso via `{ ...INITIAL_CREATE_MODEL }`.
    - Validação Signal Forms: `required` em `paymentFrequency` e validação condicional de `paymentDueDay` — quando `paymentFrequency === 'mensal'`, aceitar apenas inteiro de `1` a `28` (`/^\d{1,2}$/` após `.trim()` e faixa `1..28`), retornando `{ kind: 'paymentDueDay', message: 'Informe um dia de vencimento entre 1 e 28.' }` quando inválido; quando não mensal, sempre válido. Usar validação cross-field no schema de forma que reaja à mudança de `paymentFrequency` e faça `createForm().invalid()` bloquear `submit`. Sem `name`/`maxlength` manual com `[formField]` (NG8022).
    - Body do `submit` (`action`) envia os campos atuais (incluindo `rentAmountCents` convertido por `parseRentAmountToCents` com `rentAmount` default `'0,00'` preservado) mais `paymentFrequency: value.paymentFrequency` e `paymentDueDay: value.paymentFrequency === 'mensal' ? Number(value.paymentDueDay.trim()) : null`.
  - Em `create-racha-form.html`:
    - Label associada `<label for="team-payment-frequency">Periodicidade do pagamento</label>` + `<select id="team-payment-frequency" [formField]="createForm.paymentFrequency">` com `<option value="diaria">Por pelada (diária)</option>` e `<option value="mensal">Mensal</option>`.
    - Bloco com `@if` renderizado somente quando `paymentFrequency === 'mensal'`: `<label for="team-payment-due-day">Dia de vencimento</label>` e `<input id="team-payment-due-day" type="text" inputmode="numeric" placeholder="Ex.: 10" [formField]="createForm.paymentDueDay">` com mensagem `<p class="field-error">` padrão do form.
    - Preservar todos os `id`s antigos (`team-name`, `team-kind`, `team-weekday`, `team-start-time`, `team-venue`, `team-rent`, `team-welcome`), labels, textos de botão `Criar racha`/`Criando...` (`type="submit"`), saída `created` com `Team`, `teamContext.addTeam(team)`, `parseRentAmountToCents` exportado e mensagens de erro em `<p role="alert">`.
  - Criar `create-racha-form/create-racha-form.spec.ts` (Vitest 5 + JSDOM zoneless, `provideHttpClientTesting`, DOM real com `fixture.whenStable()` e `httpMock.verify()` no `afterEach`, mock de `AuthService`/`TeamContext` seguindo padrão dos specs vizinhos) cobrindo: default `'diaria'` sem campo de vencimento visível; submit em diária envia `paymentFrequency: 'diaria'`, `paymentDueDay: null` e `rentAmountCents` convertido; alternar para `'mensal'` mostra input de vencimento e bloqueia submit (sem POST) com `''`, `'0'`, `'29'` ou não-numérico; com `'10'` envia `paymentDueDay: 10` (number) e após `201` emite `created`, chama `addTeam` e reseta form para `'diaria'`; erro `400` exibe `role="alert"` sem limpar form.
- **Fora de escopo:**
  - Não editar `rachas.ts`/`rachas.html`/`rachas.css`/`rachas.spec.ts`/`rachas-app.spec.ts`, `app.ts`/`app.html`/`app.spec.ts`, `settings.ts`/`settings.spec.ts` nem `team-api.service.ts`.
  - Não permitir editar periodicidade de racha já existente (sem `PATCH` de team), não usar `FormsModule`/`ngModel`/`any`, não criar `provideRouter`.
- **Arquivos permitidos:** `app/src/app/core/team/team.model.ts` e `app/src/app/features/rachas/create-racha-form/**`.
- **Critérios de Aceite verificáveis:**
  - `CreateRachaForm` exibe select obrigatório com default `'diaria'` ("Por pelada (diária)") e só mostra "Dia de vencimento" quando `'mensal'`; dias fora de 1–28 ou não inteiros bloqueiam o submit sem enviar HTTP.
  - POST de criação envia `paymentFrequency` e `paymentDueDay` corretos nos dois modos (`null` em diária, inteiro 1–28 em mensal), mantém `parseRentAmountToCents` e todos os campos/ids anteriores, emite `created` após `201` e reseta os valores iniciais do modelo.
  - `team.model.ts` não quebra objetos literais `Team` existentes em outros testes (campos novos opcionais); specs legados de `settings`, `app` e `rachas` passam sem alteração.
  - `cd app && npm run test:run` passa 100% e `cd app && npm run build` passa, sem `any`/`ngModel`/`name` manual com `[formField]`, labels associados, touch targets ≥44px e sem overflow a 375px.
- **Comando de teste:** `cd app && npm run test:run` (foco em `create-racha-form`, `settings` e `app`) e `cd app && npm run build`
- **Depende de:** FUT-13 (contrato OpenAPI)
- **Pode rodar em paralelo com quais IDs:** FUT-14, FUT-16
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-15-form-criacao-periodicidade.md`. Resumo: implementar FUT-15 em `kimi -w fut-15-form-periodicidade --agent frontend-angular` após FUT-13 mergeada (ler `app/AGENTS.md`); editar só `team.model.ts` (tipos opcionais) e `create-racha-form/**`; select `#team-payment-frequency` (`diaria` default/`mensal`) + input `#team-payment-due-day` com `validate` condicional inteiro 1–28 e body `{ ..., paymentFrequency, paymentDueDay: mensal ? Number(...) : null }`; cobrir com spec Vitest via DOM real e confirmar `npm run test:run` + `npm run build` sem editar specs legados.

---

## FUT-16 — Limpeza da sub-aba Racha e nova seção de resumo do racha com lista paginada (Angular)

- **ID:** `FUT-16`
- **Título:** `Rachas` com racha ativo mostra apenas resumo da quadra (próximo jogo/mês, rateio por membro em centavos, quanto falta e lista de membros 5/pág) e mantém criar/entrar só em 0 rachas
- **Agente responsável:** `frontend-angular`
- **História:** Como membra de um racha, quero abrir a aba Racha da Home e ver direto a data do próximo jogo (ou mês de vencimento), quanto custa minha cota, quanto falta para pagar a quadra e a lista paginada dos membros com suas funções, sem seções repetidas de listar/criar/entrar em rachas.
- **Contexto (2 linhas):**
  A Home (`app.html`) já tem o seletor minimalista de racha no topo e renderiza `<app-rachas/>` tanto na sub-aba `rachas` (com racha ativo) quanto quando `activeTeamId()` é `null` (0 rachas).
  Trocar o racha no seletor chama `TeamContext.selectTeam(id)` mantendo `Rachas` montado — por isso o componente precisa reagir à mudança de `activeTeamId()` recarregando dados e resetando a página.
- **Escopo:**
  - Criar em `app/src/app/features/rachas/summary/` (sem editar `core/team/**`):
    - `summary.model.ts`: interfaces tipadas e sem telefone/e-mail nos view models de exibição (`GameSummaryItem` com `id`, `startsAt`, `venueName`, `rentAmountCents`, `confirmedCount`; `GameChargeItem` com `id`, `userId?: string | null`, `amountCents`, `status: 'PENDING' | 'PAID' | 'VOID'`; `ChargesSummaryResponse` com `gameId`, `rentAmountCents`, `charges`; `RachaMemberSummary` com `userId`, `name`, `role` e opcionais `amountCents`/`paymentStatus`; `MonthlyFeeSummaryItem` e `MonthlyFeesSummaryResponse` com `fees` alinhados ao OpenAPI; view model local com modo `'diaria'|'mensal'`, labels e `remainingCents`). Para ler `paymentFrequency` do `activeTeam()` mesmo com FUT-15 rodando em paralelo, usar helper de leitura tipado local com fallback `'diaria'` e sem `any` (não editar `team.model.ts`).
    - `summary-calc.ts` (funções puras exportadas + `summary-calc.spec.ts` unit test):
      - `formatBrlCents(amountCents: number): string` via `Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })` (`amountCents / 100`).
      - `formatDateBr(value: string): string` → `dd/MM/yyyy`: para `YYYY-MM-DD` puro (`dueDate`) converter por split de `-` (sem `new Date` UTC que pode virar dia em fuso negativo); para `startsAt` ISO usar `Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric' })`.
      - `roleLabel(role)` exaustivo: `presidente` → `Presidente`, `tesoureira` → `Tesoureira`, `membro` → `Membro` (limitado a esses papéis do domínio).
      - `computeRemainingDailyCents(rentAmountCents, charges)` = `Math.max(0, rentAmountCents - soma dos amountCents com status === 'PAID')` (ignora `PENDING` e `VOID` na parte paga).
      - Parcela base por membro diária: com charges válidas (`PENDING`/`PAID`) usa `min(amountCents)` (`isEstimate: false`) e detecta `hasCentAdjustment` se houver parcelas maiores; sem charges válidas e aluguel > 0, usa `floor(rentAmountCents / confirmedCount)` quando `confirmedCount > 0` senão `floor(rentAmountCents / memberCount)` quando houver membros, com `isEstimate: true` (`null` só se aluguel > 0 e zero membros/confirmados — exibido como `'—'` com nota).
    - `racha-summary-api.service.ts` (`@Service()` + `inject(HttpClient)`, Bearer via `AuthService.getAccessToken()` seguindo padrão de `CaixaApiService`/`TeamApiService`, sem `any`): `listUpcomingGames(teamId)` (`GET /api/teams/${teamId}/games` com `upcoming=true`, retornando `games`), `listCharges(teamId, gameId)` (`GET .../games/${gameId}/charges` com tolerância via `catchError` para fallback de charges vazias em erro 404/500), `listMembers(teamId)` (`GET .../members`, mapeando para `{ userId, name, role }` e **descartando `email`**), `getMonthlyFees(teamId, month?)` (`GET .../monthly-fees`, query param `month` apenas quando informado).
  - **Limpeza condicional em `Rachas` (`rachas.ts`, `rachas.html`, `rachas.css`):**
    - Quando `teamContext.activeTeamId()` for **não-nulo**: renderizar **apenas** a nova seção de resumo/lista (pode manter o bloco discreto de `loading`/`loadError` geral de `TeamContext`). Remover do DOM nesse estado as seções "Rachas que participo" (cards de seleção), painel "Racha ativo" (código de convite, botão "Copiar código", lista antiga de membros com e-mail), `<app-create-racha-form>` e a seção/form "Entrar por código". Textos `'Rachas que participo'`, `'Racha ativo'`, `'Entrar por código'` e o form `#team-name` não existem no DOM nesse estado.
    - Quando `teamContext.activeTeamId()` for **`null`** (0 rachas): manter estado vazio + `<app-create-racha-form (created)="onRachaCreated($event)"/>` + seção **"Entrar por código"** com Signal Forms (`#invite-code`, `api.joinTeam`, `teamContext.addTeam`, erro em `<p role="alert">`) funcionais. Preservar em `rachas.ts` a linha `export { parseRentAmountToCents } from './create-racha-form/create-racha-form';` e `CreateRachaForm` em `imports`.
  - **Nova seção (pode viver no próprio `Rachas` com helpers em `summary/` para manter arquivos pequenos e funções ≤80 linhas):**
    - Recarga reativa a `activeTeamId()` e `paymentFrequency` preferencialmente via `resource()` do Angular 22 (ou loader explícito com guarda de corrida `requestId` sem `effect` copiando signals), zerando a página para **1** ao mudar o racha ativo.
    - **Modo `diaria`** (`paymentFrequency` ausente ou `'diaria'`): carrega `listUpcomingGames` e `listMembers` (e `listCharges` do 1º jogo quando houver jogo). Exibe:
      - **Data do próximo jogo** em `dd/MM/yyyy` (`formatDateBr(game.startsAt)`) sob rótulo `'Próximo jogo'`/`'Data do próximo jogo'`. Sem jogo futuro (`games: []`): mensagem amigável `'Nenhum jogo futuro agendado para este racha.'` orientando abrir a aba Jogo, mantendo a lista de membros visível.
      - **Valor do rateio por membro (centavos):** `formatBrlCents(perMemberCents)` + tag/texto `'Estimativa'` quando estimado + nota curta mencionando `R$ 0,01` quando `hasCentAdjustment`.
      - **Quanto falta para pagar a quadra:** rótulo `'Quanto falta para pagar a quadra'` e valor `formatBrlCents(computeRemainingDailyCents(...))` (nunca negativo).
      - **Lista de membros:** unindo `members` com a charge do jogo cujo `charge.userId === member.userId` (priorizando `PENDING` se múltiplas) para preencher `paymentStatus` (`PENDING`/`PAID`/`VOID` ou `null` quando sem charge). Exibe nome (`<strong>`), badge de função (`Presidente`/`Tesoureira`/`Membro`) e badge de status quando houver (`Pendente`/`Pago`/`Estornado`). Sem e-mail nem telefone no DOM.
    - **Modo `mensal`** (`paymentFrequency === 'mensal'`): carrega **somente** `getMonthlyFees(teamId)` (sem chamar `/games`, `/charges` nem `/members` — `httpMock.expectNone` nos testes). Exibe mês de referência legível em PT-BR (montado do `YYYY-MM` por array local de meses, sem bug de fuso), vencimento (`dueDate` via `formatDateBr` exibido junto a `dueDay`/rótulo `'Vencimento'` → ex. `'10/01/2027'`), valor do rateio por membro com `formatBrlCents(summary.baseAmountCents)` (e nota de `R$ 0,01` se os `amountCents` de `fees` variarem) e `'Quanto falta para pagar a quadra'` com `formatBrlCents(summary.remainingCents)`. Lista a partir de `summary.fees` exibindo nome, função, parcela individual em BRL (`fee.amountCents`) e badge `'Pendente'` (`PENDING`) ou `'Pago'` (`PAID`).
    - **Paginação fixa de 5 por página:** signal privado `pageState` (ou `linkedSignal` sobrescrevível) + `computed()` `totalPages` (`Math.max(1, Math.ceil(len / 5))`) e `pagedMembers` (slice da página corrente) renderizados com `@for (...; track member.userId)` em `<ul><li>`; controles `<button type="button">` **Anterior** e **Próxima** com `aria-label="Página anterior"`/`"Próxima página"`, `[disabled]` nas pontas, `min-height: 44px` e indicador visível `'Página X de Y'`. Estado vazio sem membros mostra mensagem curta. Trocar `activeTeamId` reseta para `'Página 1 de ...'` e carrega os membros do novo racha (sem vazar nomes do racha anterior).
    - **Estados:** loading com `role="status"`, erro principal em `<p role="alert">` com botão `'Tentar novamente'` que recarrega (via `.reload()` do `resource` ou método de reload) e renderiza com sucesso no teste.
  - **Testes:** reescrever `rachas.spec.ts` para o novo comportamento (criar/entrar no estado de 0 rachas; limpeza do DOM com racha ativo; data e cálculos diários; ausência de jogo; paginação de 12 itens 5/5/2 e reset ao trocar de racha; labels de função; modo mensal com mocks HTTP sem chamar games/charges; troca de racha e loading/erro/retry) e ajustar **somente** mocks/flush HTTP em `rachas-app.spec.ts` e `app.spec.ts` para responderem às novas chamadas GET de `Rachas` (`{ games: [] }`, `{ members: [] }` etc.) preservando 100% das asserções de navegação do shell.
- **Fora de escopo:**
  - **Não** incluir ainda botão de cobrança WhatsApp, `ChargeButton` nem botão de baixa (entram na FUT-18).
  - Proibido editar `app.ts`, `app.html`, `app.css`, `core/**`, `create-racha-form/**`, `charge-button/**`, `styles.css`, outras features, `gateway/**` ou `docs/**`.
  - Não buscar/exibir telefone ou e-mail na lista, não criar `provideRouter`, não usar `any`/`ngModel`/`FormsModule`/emoji.
- **Arquivos permitidos:** `app/src/app/features/rachas/rachas.ts`, `rachas.html`, `rachas.css`, `rachas.spec.ts`, `rachas-app.spec.ts`, `app/src/app/features/rachas/summary/**` e `app/src/app/app.spec.ts` (APENAS ajustar mocks/flush HTTP existentes, preservando asserções do shell).
- **Critérios de Aceite verificáveis:**
  - Com racha ativo, `<app-rachas>` não contém "Rachas que participo", "Racha ativo" (convite/copiar código), `CreateRachaForm` nem "Entrar por código" — apenas a nova seção; o seletor no topo (`app.html`, intocado) continua trocando de racha e a lista recarrega na página 1 com os membros do racha escolhido.
  - Com `activeTeamId()` null (0 rachas), `<app-rachas>` mantém criar racha e entrar por código funcionais (testados via POST e fluxo de `TeamContext`).
  - Modo diário mostra data do próximo jogo `dd/MM/yyyy`, parcela por membro em BRL com centavos (`R$ 22,22` etc. com nota de ajuste `0,01` quando houver resto, e `'Estimativa'` quando rateio do jogo ainda não gerado) e `quantoFalta = max(0, aluguel − Σ PAID)` formatado; lista de 5 por página exibindo nome e função (`Presidente`, `Tesoureira`, `Membro`) sem e-mail/telefone e controles Anterior/Próxima com disabled/indicador `'Página X de Y'` corretos.
  - Modo mensal consome apenas `GET /monthly-fees`, mostra vencimento `dd/MM/yyyy`, `baseAmountCents` formatado, `remainingCents` formatado e linhas de `fees` com valor individual em BRL e badges `'Pendente'`/`'Pago'` (sem chamar `/games` nem `/charges`).
  - `summary-calc.spec.ts` cobre centavos e fórmulas (inclusive `'2027-01-10'` → `'10/01/2027'` sem shift de timezone e clamp em zero); `app.spec.ts`, `rachas-app.spec.ts` e `settings.spec.ts` seguem verdes; `npm run test:run` e `npm run build` passam sem `any`/`ngModel`, com touch targets ≥44px e sem scroll horizontal a 375px.
- **Comando de teste:** `cd app && npm run test:run` (foco em `features/rachas`, `summary` e `app.spec.ts`) e `cd app && npm run build`
- **Depende de:** FUT-13 (contrato OpenAPI — não exige FUT-14 implementado, pois testes Angular usam `HttpTestingController`)
- **Pode rodar em paralelo com quais IDs:** FUT-14, FUT-15
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-16-home-racha-limpeza-e-resumo.md`. Resumo: implementar FUT-16 em `kimi -w fut-16-racha-resumo-limpeza --agent frontend-angular` (ler `app/AGENTS.md` e `openapi-slice1.yaml`); criar `summary/` com modelos/cálculos puros/service `@Service()` e reformular `Rachas` para mostrar só a nova seção quando `activeTeamId()` existe e manter criar/entrar quando null; paginação 5/pág com reset na troca de `activeTeamId()`; diário usa games/upcoming + charges + members e mensal usa só monthly-fees; ajustar só mocks HTTP em `app.spec.ts`/`rachas-app.spec.ts` e não adicionar botões de cobrança/baixa.

---

## FUT-17 — Componente isolado de cobrança via WhatsApp (deep link sem telefone + copiar mensagem)

- **ID:** `FUT-17`
- **Título:** `ChargeButton` (`app-charge-button`) puramente client-side: texto fixo PT-BR, link `https://wa.me/?text=` sem telefone em nova aba e fallback copiar mensagem
- **Agente responsável:** `frontend-angular`
- **História:** Como presidente ou tesoureira de um racha, quero um botão que abra o WhatsApp com a mensagem padrão preenchida sem usar telefone do membro (para eu escolher o contato dentro do WhatsApp) e poder copiar a mensagem, para cobrar de forma rápida e privada também em computadores sem WhatsApp instalado.
- **Contexto (2 linhas):**
  O botão é 100% Angular client-side: monta o texto com dados já disponíveis na tela e abre deep link; zero backend, zero HTTP e zero autorização de envio.
  FUT-18 fará a integração na lista decidindo quem vê o botão (`activeRole()`) e em quais linhas (`PENDING`); aqui construímos o componente puro e isolado.
- **Escopo:**
  - Criar pasta `app/src/app/features/rachas/charge-button/` com `charge-button.ts` (classe `ChargeButton`, selector `app-charge-button`, `templateUrl`/`styleUrl`, OnPush implícito, imports literais se usar `Lucide*`, zero emoji), `charge-button.html`, `charge-button.css` e `charge-button.spec.ts` (podendo separar funções puras em `whatsapp-message.ts` na mesma pasta se re-exportadas).
  - Funções puras exportadas:
    - `ChargeMessageParams { memberName: string; referenceDate: string; amountCents: number }` — **apenas** essas 3 propriedades (sem telefone, sem userId).
    - Formatação de valor sem prefixo via `Intl.NumberFormat('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(amountCents / 100)` (`2222` → `'22,22'`).
    - `buildChargeMessage(params): string` retornando **exatamente**: `Olá, {nome}! Sua cota da quadra ({data}) é de R$ {valor}. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!` com `nome` trimado (ex.: `'Ana'`, `'09/01/2027'`, `2222` → `'Olá, Ana! Sua cota da quadra (09/01/2027) é de R$ 22,22. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!'`).
    - `buildWhatsappUrl(message: string): string` retornando `'https://wa.me/?text=' + encodeURIComponent(message)` (sem número no path — string antes de `?text=` é `'https://wa.me/'`).
  - Inputs `input.required` via signals: `memberName: string`, `referenceDate: string` (já formatada `dd/MM/yyyy`), `amountCents: number`. Signal `computed()` com `message`. Nenhum input de telefone nem serviço (`TeamContext`, `HttpClient` etc.) injetado — só renderiza e executa ações de browser.
  - Template com dois `<button type="button">`:
    - Principal com texto **`Cobrar pagamento da quadra`** (pode ter `aria-label` com nome do membro): método `openWhatsapp()` chamando `globalThis.open(buildWhatsappUrl(this.message()), '_blank', 'noopener')` (equivale a `window.open` no browser/JSDOM, abrindo nova aba).
    - Secundário discreto com texto **`Copiar mensagem`** (`copyMessage(): Promise<void>`): tenta `navigator.clipboard.writeText(this.message())` e em sucesso mostra `<p role="status">` com `'Mensagem copiada'`; se clipboard ausente ou promise rejeitada, usa `try/catch` e exibe `copyFallback` com a mensagem completa `{{ message() }}` legível na tela (com orientação de copiar manualmente e seleção segura sem lançar exceção), sem deixar promise rejeitada não tratada.
  - CSS encapsulado com botões `min-height: 44px`, `:focus-visible` visível, layout empilhável/compacto sem largura fixa e sem scroll horizontal a 375px.
  - Testes Vitest + JSDOM: funções puras (texto exato, casos `0`→`0,00`, `5`→`0,05`, `2222`→`22,22` e URL com prefixo exato `https://wa.me/?text=` e round-trip `decodeURIComponent`); via DOM real (`fixture.componentRef.setInput` + `whenStable`): clique no botão chama `window.open` mockado (`vi.spyOn(window, 'open').mockImplementation(() => null)`) 1 vez com `(url, '_blank', 'noopener')` e URL contendo exatamente a mensagem esperada; clique em copiar chama `navigator.clipboard.writeText` (mockado via `Object.defineProperty` restaurado em `afterEach`) e exibe `'Mensagem copiada'`; `writeText` rejeitando ou `clipboard` `undefined` mostra o fallback com a mensagem visível no DOM sem erro.
- **Fora de escopo:**
  - Não integrar em `rachas.ts`/`rachas.html`/`summary/**` (fica para FUT-18). Não editar `app.ts`, `app.html`, `core/**`, `styles.css`, `gateway/**` nem `docs/**`.
  - Proibido fazer HTTP, usar `HttpClient`/`TeamContext`, ler contatos da agenda, receber telefone em input/props, usar `navigator.contacts`, `ngModel`/`FormsModule`, `any` ou emoji.
- **Arquivos permitidos:** apenas `app/src/app/features/rachas/charge-button/**`.
- **Critérios de Aceite verificáveis:**
  - `ChargeButton` existe no padrão 2025, sem HTTP nem serviço de domínio; o único caminho de deep link é `https://wa.me/?text=<encodeURIComponent(mensagem)>` aberto via `window.open` em nova aba com `'noopener'`.
  - A mensagem tem o texto fixo exato (nome, data e valor com centavos com exatamente um `R$`) e **nenhum telefone** aparece em inputs, estado, DOM ou URL.
  - "Copiar mensagem" copia e mostra feedback em `role="status"` e, quando Clipboard falha/indisponível, exibe a mensagem completa no fallback visível sem lançar exceção.
  - `cd app && npm run test:run` passa com todos os testes novos e os legados existentes, e `cd app && npm run build` passa, com botões `type="button"`, ≥44px e sem `any`/emoji.
- **Comando de teste:** `cd app && npm run test:run` (foco em `charge-button`) e `cd app && npm run build`
- **Depende de:** nenhuma (independe de contrato OpenAPI e de backend)
- **Pode rodar em paralelo com quais IDs:** FUT-13 (e também não sobrepõe arquivos de FUT-14/15/16 caso ainda esteja aberta quando elas rodarem)
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-17-cobranca-whatsapp-componente.md`. Resumo: implementar FUT-17 em `kimi -w fut-17-cobranca-whatsapp --agent frontend-angular` (ler `app/AGENTS.md`); criar apenas `charge-button/**` com funções puras `buildChargeMessage`/`buildWhatsappUrl` (template fixo exato, valor PT-BR de 2 casas sem repetir `R$`) e `ChargeButton` com 3 inputs obrigatórios (`memberName`, `referenceDate`, `amountCents`), `window.open('https://wa.me/?text=...', '_blank', 'noopener')` e "Copiar mensagem" com fallback; testar com mocks de `window.open` e `navigator.clipboard` e validar `npm run test:run` e `npm run build`.

---

## FUT-18 — Integração de cobrança WhatsApp por papel no racha ativo e baixa de mensalidade na Home (Angular)

- **ID:** `FUT-18`
- **Título:** Exibir `ChargeButton` nas linhas `PENDING` conforme `activeRole()` do racha ativo, adicionar baixa mensal exclusiva da tesoureira e fechar validação integrada
- **Agente responsável:** `frontend-angular`
- **História:** Como presidente ou tesoureira de um racha específico, quero ver "Cobrar pagamento da quadra" apenas nas linhas de devedores daquele racha (e, só como tesoureira no modo mensal, dar baixa manual), para cobrar as pessoas certas respeitando meu papel em cada racha.
- **Contexto (2 linhas):**
  FUT-16 entregou a nova seção de resumo e lista paginada; FUT-17 entregou `ChargeButton` isolado com inputs `memberName`, `referenceDate` (`dd/MM/yyyy`) e `amountCents`; FUT-14 entregou `POST /api/teams/{teamId}/monthly-fees/{userId}/settle` (só `tesoureira`).
  `TeamContext.activeRole()` já deriva `activeTeam()?.role` do racha selecionado — o mesmo usuário pode ser `presidente` em A e `membro` em B.
- **Escopo:**
  - Importar `ChargeButton` (identificador literal no `imports` do `@Component`) e renderizar `<app-charge-button>` dentro de cada `<li>` da página atual **somente quando**:
    - `teamContext.activeRole()` for `'presidente'` ou `'tesoureira'` (derivado via `computed()`), **e**
    - a linha for pendente (`PENDING`): no diário, somente se houver `charge` `PENDING` do próximo jogo com `charge.userId === member.userId`; no mensal, `status === 'PENDING'` do resumo `monthly-fees`.
  - Inputs passados ao `ChargeButton` (sem tocar em `charge-button/**`):
    - `[memberName]="member.name"`
    - `[amountCents]` = valor **exato da pendência da pessoa**: no mensal, `fee.amountCents` individual; no diário, `charge.amountCents` da `charge` `PENDING` daquele `userId` (via `computed` mapa `userId -> amountCents` ou `paymentAmountCents` adicionado ao view model local — permite centavo `22,23` vs `22,22` correto).
    - `[referenceDate]` = `formatDateBr(...)` → `dd/MM/yyyy` do `startsAt` do próximo jogo (diário) ou do `dueDate` do resumo mensal (vencimento do mês, `'2027-01-10'` → `'10/01/2027'`).
  - **Botão "Dar baixa" da mensalidade na Home:**
    - Adicionar em `summary/racha-summary-api.service.ts` método tipado `settleMonthlyFee(teamId, userId, month)` fazendo `POST /api/teams/${teamId}/monthly-fees/${userId}/settle` com body `{ month }` (mês do resumo carregado), modelo de resposta em `summary.model.ts` conforme OpenAPI e sem `any`.
    - No template, `<button type="button">` com texto **`Dar baixa`** renderizado **somente** no modo `mensal`, quando `activeRole() === 'tesoureira'` e a linha está `PENDING` (`presidente` **não** vê esse botão). CSS com `min-height: 44px` e `:focus-visible`.
    - Proteção contra duplo clique: signal privado `settlingUserIdState` (leitura `settlingUserId`) que, se já não-nulo, faz handler retornar imediatamente e mantém todos os botões "Dar baixa" com `[disabled]="settlingUserId() !== null"`.
    - Fluxo sem estado otimista: após sucesso do `POST`, recarregar `GET /api/teams/{teamId}/monthly-fees` real do servidor (`reload` do resumo da FUT-16); só então a linha reflete `'Pago'` e `quantoFalta` atualizado, e os botões dela somem. Em `finally`, limpar `settlingUserIdState`.
    - Em erro (`403`/`500`/rede): exibir `<p role="alert">` com mensagem curta PT-BR (mensagem da API ou fallback `'Não foi possível dar baixa. Tente novamente.'`), reabilitar os botões e manter a linha `'Pendente'` (respondendo qualquer reload disparado nos testes).
  - **Testes obrigatórios** (em `rachas.spec.ts` e/ou spec novo em `summary/`, DOM real + `provideHttpClientTesting` + `httpMock.verify()` no `afterEach`):
    - **Cenário por racha ativo (obrigatório):** `TeamContext` real carregado via `/api/teams` com `teamA` (`role: 'presidente'`, `paymentFrequency: 'diaria'`) e `teamB` (`role: 'membro'`, `paymentFrequency: 'diaria'`). Em A, com charges `PENDING` para "Ana" (`2223`) e "Bia" (`2222`) e `PAID` para "Caio": exatamente 2 botões "Cobrar pagamento da quadra" (nas linhas de Ana e Bia). Clicar em Ana (`window.open` mockado) chama 1 vez URL `https://wa.me/?text=` cuja mensagem decodificada é exatamente `'Olá, Ana! Sua cota da quadra (<dd/MM/yyyy do jogo>) é de R$ 22,23. Pode me passar quando conseguir acertar via Pix? Obrigado(a)!'`. Chamar `teamContext.selectTeam('team-b')` (respondendo GETs de B com `PENDING` também) → **0** botões de cobrança no DOM; voltar para A faz reaparecerem.
    - **Matriz de papéis no mensal:** com `monthly-fees` tendo 3 `PENDING` e 1 `PAID`: `presidente` vê 3 botões cobrar e **0** "Dar baixa"; `tesoureira` vê 3 cobrar e 3 "Dar baixa"; `membro` não vê nenhum dos dois. Mensal de `PENDING` passa `dueDate` em `dd/MM/yyyy` (`'10/01/2027'`) e `amountCents` individual para a mensagem. Com >5 `PENDING`, só aparecem botões nas 5 linhas da página exibida.
    - **Baixa com duplo clique e reload:** como `tesoureira`, clicar em "Dar baixa" envia 1 POST e desabilita os botões; segundo clique imediato não envia outro POST (`expectOne`/contagem = 1); após flush do POST `200`, verificar que o componente pede `GET .../monthly-fees` e que a linha continua `'Pendente'` até responder esse GET atualizado com `PAID`/`remainingCents` menor — só após o GET ela vira `'Pago'`, sem botão de cobrar nem baixa naquela linha.
    - **Erro `403`/`500` na baixa:** exibe `<p role="alert">`, mantém `'Pendente'` e reabilita botão (sem deixar requests pendentes no `httpMock.verify()`).
    - **Privacidade:** DOM da lista não contém e-mail nem telefone; URL aberta não contém nenhum número de telefone (apenas `https://wa.me/?text=` + mensagem com data/valor).
    - **Smoke e verificação final:** atualizar apenas mocks HTTP em `rachas-app.spec.ts`/`app.spec.ts` se necessário e rodar a suite completa + build; tentar smoke local real (Postgres + `go run ./cmd/api` + `npm start`, fluxo de racha mensal e diário com tesoureira e membro) e reportar evidências nas 3 categorias (**executado e testado**, **escrito mas não executado**, **bloqueado por dependência externa/ambiente**) sem inventar execução.
- **Fora de escopo:**
  - Não editar `charge-button/**` (reutilizar pronto — bug encontrado ali deve ser reportado como bloqueio), `app.ts`, `app.html`, `app.css`, `core/**`, `create-racha-form/**`, outras features, `styles.css`, `gateway/**` nem `docs/**`.
  - Não criar histórico de cobranças, envio automático de WhatsApp, campo telefone, baixa de diário na Home (baixa diária continua na aba Caixa), `provideRouter` ou `package.json` novas deps.
- **Arquivos permitidos:** `app/src/app/features/rachas/rachas.ts`, `rachas.html`, `rachas.css`, `rachas.spec.ts`, `rachas-app.spec.ts`, `app/src/app/features/rachas/summary/**` e `app/src/app/app.spec.ts` (apenas mocks/flush HTTP, preservando asserções existentes).
- **Critérios de Aceite verificáveis:**
  - Botão "Cobrar pagamento da quadra" aparece apenas em linhas `PENDING` e apenas quando `TeamContext.activeRole()` (no racha ativo) é `'presidente'` ou `'tesoureira'`; pessoa `presidente` no racha A e `membro` no racha B só vê os botões em A, inclusive trocando o racha ativo sem reload. Quem está `PAID` não tem botão de cobrança.
  - Link aberto tem formato `https://wa.me/?text=<mensagem>` com nome, data `dd/MM/yyyy` e valor exato da pendência individual em centavos, sem telefone algum e sem backend de cobrança.
  - Botão "Dar baixa" existe só no modo mensal, em linhas `PENDING` e apenas para `activeRole() === 'tesoureira'`; duplo clique gera 1 POST; UI só reflete `Pago`/`quantoFalta` após `GET /monthly-fees` recarregado do servidor; erro `403`/`500` mostra `role="alert"` e mantém `PENDING`.
  - Touch targets ≥44px, `type="button"`, `:focus-visible` visível, HTML balanceado, zero `any`/`ngModel`/`provideRouter`/emoji; `cd app && npm run test:run` (100% verde) e `cd app && npm run build` passam; smoke local registrado com honestidade nas 3 categorias exigidas.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build` (e validação backend completa junto na integração do lote: `cd gateway && go vet ./... && go test ./...`)
- **Depende de:** FUT-14, FUT-15, FUT-16, FUT-17
- **Pode rodar em paralelo com quais IDs:** nenhuma
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-18-integracao-cobranca-e-baixa-home.md`. Resumo: implementar FUT-18 em `kimi -w fut-18-cobranca-integracao-home --agent frontend-angular` apenas com FUT-14/15/16/17 já mergeadas (ler `app/AGENTS.md`); ligar `ChargeButton` por `activeRole()` + linha `PENDING` passando valor exato da pendência individual e data `dd/MM/yyyy`; adicionar "Dar baixa" só `tesoureira` mensal com bloqueio de duplo clique, reload do GET `monthly-fees` sem otimismo e `role="alert"` em erro; cobrir cenário presidente-em-A/membro-em-B e rodar `npm run test:run`, `npm run build` + smoke honesto nas 3 categorias.
