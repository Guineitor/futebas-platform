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
4. **Quem vê/aciona o botão de cobrança e histórico:** visível **somente** quando a role da usuária logada **no racha ativo** (`TeamContext.activeRole()`) for `'presidente'` ou `'tesoureira'`, e apenas nas linhas de membros com pagamento **pendente** (`PENDING`). O usuário reforçou: *"a role é específica para cada racha; se a pessoa for presidente em um racha e membro em outro, as visões devem ser diferentes"*. **Sem histórico de cobranças.** Complemento definido no brainstorm: botão **"Dar baixa"** da mensalidade mensal na Home **exclusivo da `tesoureira`** (presidente cobra, não dá baixa). *(Nota Lote 6 — regra superada: conforme decisão do usuário no Lote 6, baixa e estorno de mensalidades de membros/externos e da conta mensal da quadra passam a ser de **presidente e tesoureiro**, implementado em FUT-40, FUT-41 e FUT-50; o código atual de `fees` já permite `presidente` e `tesoureira` na baixa, e o Lote 6 adiciona estorno.)*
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
- **RBAC financeiro:** baixa manual de mensalidade (`POST .../monthly-fees/{userId}/settle` e botão "Dar baixa") é exclusiva de `tesoureira`. *(Nota Lote 6 — regra superada: a partir do Lote 6, baixa e estorno de mensalidades e da conta mensal da quadra são de **presidente e tesoureiro** — ver FUT-40, FUT-41 e FUT-50.)* Cobrança WhatsApp na UI (`presidente` ou `tesoureira`) usa `TeamContext.activeRole()` do **racha ativo**, nunca papel global. Backend continua checando membership e papel por SQL em `memberships`; toda rota `/api/...` passa por `AuthMiddleware` existente e `auth.UserIDFromContext`, retornando `403`/`404` em cross-team e `{ "error": { "code", "message" } }` em erros.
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

---

# Incremento Lote 5 — Home / Racha e Jogos (FUT-19 a FUT-36) e Issues P3

Incremento definido em sessão de **brainstorm e planejamento em 2026-12-29** (sem implementação de código nesta sessão), posterior a FUT-01..FUT-18 já mergeadas (`main` em `87c14c6` no momento da definição).

- **Spike / plano para o Tech Lead:** `docs/arch/PLANO-LOTE5.md` (portões, contrato OpenAPI exato, schema da migration 004, fórmulas, matriz RBAC, validações técnicas, lotes e P3 validados em logs).
- **Prompts completos autocontidos por história:** `docs/arch/issues/fut-19-*.md` a `fut-36-*.md` (1 por história). Use em sessão nova com `kimi -w <worktree> --agent <agente>`, `/model` = K3.2 Flash e `/effort` = `high`.
- **Issues P3 individuais:** `docs/arch/issues/p3-01-*.md` a `p3-05-*.md` (5 achados P3 confirmados presentes no código; formato e evidências na seção "Issues de P3" abaixo).

---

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

## Regras globais específicas do Lote 5 (adicionais às regras gerais do projeto)

- **Contrato OpenAPI único primeiro e congelado:** **FUT-19** atualiza `docs/arch/openapi-slice1.yaml` com TODO o delta do Lote 5 (`Team`, `BallHolder`, `/externals`, `monthly-fees` externos, `/games/ensure-next`, `/games/confirm-date`, `/avulsos` e `/payment-tasks`) e também ajusta a descrição de `expiresIn` para `3600` (C2). Depois de FUT-19 mergeada, `openapi-slice1.yaml` fica **congelado** para todas as demais issues (FUT-20..36 e P3-05) — divergência real de contrato é reportada como bloqueio para o Tech Lead, nunca editada em paralelo.
- **Migrations intocadas após FUT-19:** `002_mvp_slice.sql` e `003_payment_periodicity.sql` nunca são alteradas. A única migration nova é `gateway/internal/team/migrations/004_lote5_home_racha_jogos.sql` (criada e aplicada por **FUT-19** em `newPool`, idempotente rodando 2x). FUT-24..32 não criam nem editam migrations. Total de tabelas de domínio passa de 8 para 11 (`team_externals`, `game_avulsos`, `payment_task_settlements`), excedendo a convenção antiga de ≤9 tabelas do MVP — item sinalizado na spike para aprovação formal do Tech Lead.
- **Teto de arquivos por issue e congelados/descongelados:**
  - `gateway/internal/auth/**` e `gateway/internal/token/**` continuam intocados em produção, EXCETO `gateway/internal/token/token.go` (e testes de `token`) em **FUT-22** apenas para TTL do access (1h/3600s).
  - `app/src/app/core/auth/**` e `app/src/app/features/login/**` ficam descongelados **SOMENTE para FUT-23** (interceptor `/api` + aviso de sessão expirada). Nenhuma outra issue toca `core/auth`.
  - `app/src/app/app.ts` e `app/src/app/app.html` só recebem ajuste pontual de rótulo da sub-aba `'Jogo'` → `'Jogos'` em **FUT-20** (e `app.spec.ts` só ajuste correspondente). `provideRouter` continua proibido em todas as issues; `homeSubTab` continua com valor interno `'jogo'` e `<app-jogo>`/`features/jogo` mantidos.
- **Privacidade por não utilização (telefone):** proibido buscar, modelar, salvar, exibir, logar ou concatenar número de telefone em qualquer fluxo (inclusive externos A3 e avulsos B5). Todo link de WhatsApp é sempre `https://wa.me/?text=<encodeURIComponent(texto)>` (sem número no path), aberto com `window.open(url, '_blank', 'noopener')`.
- **RBAC por racha ativo e backend:** visibilidade de botões usa `TeamContext.activeRole()` do **racha ativo**; backend confere role por SQL em `memberships` para aquele `team_id`. `memberships.role` real é `'presidente' | 'tesoureira' | 'membro'` (label `'Tesoureira'`).
- **Isolamento contábil da quitação por tarefa (A4) e avulsos (B5):**
  - `payment_task_settlements` não grava nem altera `monthly_fees`, `charges` ou `ledger_entries`; linha com quitação por tarefa é exibida no frontend como `'Pago via tarefa'` por overlay (sem mudar `paidCents`/`remainingCents`/`quantoFalta` nem recalcular cotas).
  - `game_avulsos` tem `amount_cents` snapshot de `teams.valor_avulso_cents` e `status` próprios; não entra em `game_rsvps` nem em `monthly_fees`/`charges`/`ledger_entries`. Externo fixo A3, por outro lado, entra como RSVP confirmado em `game_rsvps` (com `guest_name = nickname` e `external_participant_id`) e linha própria em `monthly_fees`.
- **Stack e padrões travados:** zero dependências novas (`go.mod`/`go.sum` e `package.json`/`package-lock.json` congelados). Go stdlib `net/http` + `pgx` com SQL parametrizado; testes unitários passam sem Postgres (`TEST_DATABASE_URL` só habilita testes SQL adicionais com `t.Skip` quando ausente). Angular 22.3 zoneless, OnPush implícito, classes sem sufixo `Component`, `fileNameStyleGuide: "2025"`, `@Service()` + `inject()`, signals imutáveis, Signal Forms `[formField]` sem `name`/`maxlength` manual (NG8022), sem `FormsModule`/`ngModel`, sem `any`, sem emoji, Lucide importado literalmente de `@lucide/angular`, touch targets ≥44px e `:focus-visible` visível.
- **Doutrina de tamanho, worktrees e git:** funções ≤80 linhas e arquivos de produção ≤250 linhas quando viável. Agentes trabalham em `kimi -w <worktree> --agent <agente>` partindo da `main` local commitada; em worktrees Angular, symlink de `app/node_modules` e Node 22.22.3+ (`nvm use`). Proibido `git push`, merge em main ou commit em main por agentes de implementação; `git add` sempre explícito (nunca `-A` com `node_modules` symlinkado). `Cronograma-Futebas-14-dias.md` estava modificado na árvore antes desta definição — não é deste lote e não deve ser incluído nos commits/staging dos agentes.


## Tabela de lotes paralelizáveis e mapeamento dos lotes do escopo

### Mapeamento dos agrupamentos sugeridos no escopo (A–F) para os lotes executáveis

| Sugestão do escopo original | Onde ficou no Lote 5 | Observação de divisão |
|---|---|---|
| Lote A — Frontend rápido (B1, A4 ícones, C2 front) | **Lote 1:** FUT-20 (B1), FUT-21 (A4 ícones), FUT-23 (C2 front) | Rodam em paralelo com FUT-19 (OpenAPI/Go) e FUT-22 (TTL Go) por não compartilhar arquivos. |
| Lote B — Backend Go regras (A1, C1, C2 token) | **Lote 1:** FUT-22 (C2 TTL); **Lote 2:** FUT-24 (A1 backend); **Lote 3:** FUT-33 (C1 front — C1 backend/schema está em FUT-19); **Lote 3:** FUT-32 (A4 backend, que precisou de contrato antes) | Contrato/schema unificado em FUT-19 para liberar paralelismo seguro. |
| Lote C — Full-stack novas features (A2, B5) | **Lote 2:** FUT-25 (externos Go), FUT-27 (avulsos Go), FUT-28 (`RachaDetail`); **Lote 3:** FUT-34 (integração A2/A3); **Lote 4:** FUT-36 (`JogoAvulsos` + integração Jogos) | A3 (externos fixos) foi desdobrada de C para backend+UI acopladas e tem backend próprio. |
| Lote D — Full-stack complexas dependentes de tech lead (B2/B3, B4) | **Lote 2:** FUT-26 (booking Go), FUT-30 (`ProximosJogos`), FUT-31 (`SortearTimes`); **Lote 4:** FUT-36 (integração) | Spike valida estratégia de geração idempotente e Fisher–Yates local; B4/B2/B3 ficam prontos para implementação direta. |
| Lote E — Brainstorm + formatação (A3 membro não cadastrado) | **Concluído no brainstorm desta sessão** → especificado em FUT-25 (backend) e FUT-28/FUT-34 (UI) | Não ficou bloqueado: todas as dúvidas de A3 foram respondidas pelo usuário. |
| Lote F — Issues P3 (C3) | P3-01..04 documentadas em arquivo individual e absorvidas em FUT-23/FUT-24/FUT-19/FUT-33; **P3-05** independente no **Lote 5** | Evita executar duas vezes a mesma correção nem disputar arquivos em paralelo. |


### Lotes efetivos com IDs e dependências

| Lote | Histórias (agentes) | Depende de (merge na `main` local antes de abrir worktrees do lote) | Paralelismo e segurança de arquivos |
|---|---|---|---|
| **Lote 1** | **FUT-19** (`go-developer`), **FUT-20** (`frontend-angular`), **FUT-21** (`frontend-angular`), **FUT-22** (`go-developer`), **FUT-23** (`frontend-angular`) | Nenhuma (após commitar os docs deste plano e a seção do BACKLOG na `main` local, com `git add` explícito e sem incluir `Cronograma-Futebas-14-dias.md`). | 5 em paralelo (todos disjuntos) |
| **Lote 2** | **FUT-24** (`go-developer`), **FUT-25** (`go-developer`), **FUT-26** (`go-developer`), **FUT-27** (`go-developer`), **FUT-28** (`frontend-angular`), **FUT-29** (`frontend-angular`), **FUT-30** (`frontend-angular`), **FUT-31** (`frontend-angular`) | **FUT-19** mergeada (contrato OpenAPI e migration 004 na base). Sub-pastas Angular novas de FUT-28..31 são independentes das integrações. | 8 elegíveis entre si — arquivos disjuntos (recomendação operacional de teto de 4–5 worktrees simultâneas por CPU/RAM; rodar em sub-ondas dentro do lote apenas na mesma base com FUT-19 mergeada). |
| **Lote 3** | **FUT-32** (`go-developer`), **FUT-33** (`frontend-angular`), **FUT-34** (`frontend-angular`) | **FUT-32:** FUT-19, FUT-27. **FUT-33:** FUT-19. **FUT-34:** FUT-19, FUT-21, FUT-24, FUT-25, FUT-28 (e recomendado FUT-20 já mergeada como baseline). | 3 em paralelo (arquivos disjuntos; só FUT-32 toca `main.go` neste lote). |
| **Lote 4** | **FUT-35** (`frontend-angular`), **FUT-36** (`frontend-angular`) | **FUT-35:** FUT-19, FUT-29, FUT-32, FUT-34 mergeadas. **FUT-36:** FUT-20, FUT-27, FUT-30, FUT-31, FUT-34 mergeadas (FUT-34 garante `app.spec.ts` já ajustado antes). | 2 em paralelo (FUT-35 proibida de tocar `app.spec.ts`/`jogo`; FUT-36 proibida de tocar `rachas/*`). |
| **Lote 5 (final serial)** | **P3-05** (`frontend-angular`, arquivo `p3-05-trava-settling-reload.md`) | **FUT-34 e FUT-35** mergeadas (arquivo `rachas.ts` estável; recomendado também após merge da integração Jogos FUT-36 para smoke final completo). | Nenhuma (serial final em `rachas.ts`). Sessão/worktree própria usando o prompt de `docs/arch/issues/p3-05-trava-settling-reload.md` com `--agent frontend-angular`. |

---

## FUT-19 — Contrato OpenAPI único do Lote 5, migration 004 idempotente e campos `valorAvulsoCents`/`ballHolder` em `team`

- **ID:** `FUT-19`
- **Título:** Contrato OpenAPI único do Lote 5, migration 004 idempotente e campos `valorAvulsoCents`/`ballHolder` em `team`
- **Agente responsável:** `go-developer`
- **História:** Como Tech Lead e time de implementação, quero um contrato OpenAPI único e o schema SQL idempotente do Lote 5 prontos antes do paralelismo, para que backend Go e frontend Angular trabalhem em worktrees isoladas sem divergência de contrato ou conflito de schema.
- **Contexto (2 linhas):**
  `docs/arch/openapi-slice1.yaml` já documenta `/auth/*`, `/api/teams`, `/games`, `/charges`, `/ledger`, `/tasks` e `/monthly-fees` no estilo OpenAPI 3.0 com `nullable: true`.
  FUT-19 replica a doutrina de FUT-13: fixa todo o contrato do Lote 5 e a migration 004 antes de qualquer outra issue de domínio; absorve P3-03.
- **Escopo:**
  - Ler `docs/arch/openapi-slice1.yaml` completo nas seções existentes de `Team`/`CreateTeamRequest`/`MonthlyFeeItem`/`Game`/`AuthResult` para preservar 100% do que já existe e inserir apenas o delta abaixo.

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

  - Criar `gateway/internal/team/migrations/004_lote5_home_racha_jogos.sql` 100% idempotente (segundo EXEC consecutivo sem erro nem objetos duplicados), usando `ADD COLUMN IF NOT EXISTS`, `CREATE TABLE IF NOT EXISTS`, `CREATE [UNIQUE] INDEX IF NOT EXISTS` e constraints adicionadas via blocos `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = ...) THEN ALTER TABLE ... ADD CONSTRAINT ...; END IF; END $$;` (escolher `conname` único e filtrar `conrelid` quando apropriado). Conteúdo exato:
  - (a) Em `teams`: `valor_avulso_cents integer NOT NULL DEFAULT 0` com CHECK `valor_avulso_cents >= 0`; `ball_holder_user_id uuid NULL REFERENCES users(id)`; `ball_holder_external_id uuid NULL` (FK para `team_externals(id)` adicionada DEPOIS de criar `team_externals`, via bloco `DO $$` usando `REFERENCES team_externals(id)` ou constraint nomeada — garantir que re-execução funcione); CHECK nomeado garantindo no máximo 1 não-nulo: `(ball_holder_user_id IS NOT NULL)::int + (ball_holder_external_id IS NOT NULL)::int <= 1`.
  - (b) Tabela `team_externals`: `id uuid PRIMARY KEY DEFAULT gen_random_uuid()`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `nickname text NOT NULL`, `active boolean NOT NULL DEFAULT true`, `created_by uuid NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`, `removed_at timestamptz NULL`. Criar `CREATE UNIQUE INDEX IF NOT EXISTS team_externals_active_nickname_idx ON team_externals (team_id, lower(nickname)) WHERE active;` e índice de consulta por `(team_id)` ativo.
  - (c) FK de `teams.ball_holder_external_id REFERENCES team_externals(id)` via bloco `DO $$` idempotente (ou referência adicionada após criação da tabela na mesma migration, usando `ALTER TABLE ... ADD CONSTRAINT ... FOREIGN KEY ...` dentro do guard `pg_constraint`).
  - (d) Em `game_rsvps`: `ADD COLUMN IF NOT EXISTS external_participant_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE` e índice único parcial `CREATE UNIQUE INDEX IF NOT EXISTS game_rsvps_game_external_idx ON game_rsvps (game_id, external_participant_id) WHERE external_participant_id IS NOT NULL;`. NÃO remover nem alterar o CHECK existente `(user_id IS NULL) <> (guest_name IS NULL)` nem os índices únicos atuais de RSVP (externos serão gravados com `user_id=NULL`, `guest_name=nickname`, `external_participant_id` preenchido — passam no CHECK atual).
  - (e) Em `monthly_fees`: `ALTER TABLE monthly_fees ALTER COLUMN user_id DROP NOT NULL;` (idempotente por natureza no Postgres), `ADD COLUMN IF NOT EXISTS external_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE`; CHECK nomeado `((user_id IS NOT NULL) AND (external_id IS NULL)) OR ((user_id IS NULL) AND (external_id IS NOT NULL))` (compatível com todas as linhas antigas que têm `user_id` não-nulo); índice único parcial `CREATE UNIQUE INDEX IF NOT EXISTS monthly_fees_team_month_external_idx ON monthly_fees (team_id, reference_month, external_id) WHERE external_id IS NOT NULL;`. Manter índice único existente de `(team_id, reference_month, user_id)` (linhas com `user_id NULL` não colidem nesse índice no Postgres).
  - (f) Tabela `game_avulsos`: `id uuid PRIMARY KEY DEFAULT gen_random_uuid()`, `game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE`, `name text NOT NULL`, `is_first_time boolean NOT NULL DEFAULT false`, `amount_cents integer NOT NULL CHECK (amount_cents >= 0)` (adicionar check via DO block nomeado em vez de inline se preferir uniformidade — inline em CREATE TABLE IF NOT EXISTS também é idempotente), `status text NOT NULL DEFAULT 'PENDING'` (CHECK `status IN ('PENDING','PAID')`), `paid_at timestamptz NULL`, `paid_by uuid NULL REFERENCES users(id)`, `created_by uuid NOT NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`. Índice único por expressão `CREATE UNIQUE INDEX IF NOT EXISTS game_avulsos_game_lower_name_idx ON game_avulsos (game_id, lower(name));` e índice por `(game_id)`.
  - (g) Tabela `payment_task_settlements`: `id uuid PRIMARY KEY DEFAULT gen_random_uuid()`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `reference_month date NULL`, `game_id uuid NULL REFERENCES game_sessions(id) ON DELETE CASCADE`, `target_user_id uuid NULL REFERENCES users(id) ON DELETE CASCADE`, `target_external_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE`, `task_key text NOT NULL` (CHECK `task_key IN ('lavar_coletes','costurar_coletes','levar_bola','sumula_caixa','outros')`), `task_label text NOT NULL`, `note text NOT NULL DEFAULT ''`, `confirmed_by uuid NOT NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`. CHECKs nomeados via DO block: exatamente um período (`(reference_month IS NOT NULL)::int + (game_id IS NOT NULL)::int = 1`), exatamente um alvo (`(target_user_id IS NOT NULL)::int + (target_external_id IS NOT NULL)::int = 1`). Criar 4 índices únicos parciais garantindo 1 linha por alvo+período: `(team_id, reference_month, target_user_id) WHERE game_id IS NULL AND target_user_id IS NOT NULL`, idem para `target_external_id`, e `(game_id, target_user_id) WHERE reference_month IS NULL AND target_user_id IS NOT NULL`, idem para `target_external_id`.
  - Em `migrations.go` (ou novo `migrations_lote5.go` em `gateway/internal/team/`): exportar `Lote5MigrationSQL` embutido via `//go:embed migrations/004_lote5_home_racha_jogos.sql` sem alterar `MigrationSQL` nem `PaymentMigrationSQL`. Em `gateway/cmd/api/main.go`, editar SOMENTE `newPool` para executar `pool.Exec(ctx, team.Lote5MigrationSQL)` imediatamente após `team.PaymentMigrationSQL`, com mensagem de erro `fmt.Errorf(...)` contextualizada e fechando pool em caso de erro como as migrations anteriores fazem.
  - Em `gateway/internal/team/` (Go): adicionar `ValorAvulsoCents int64` (json `valorAvulsoCents`) em `Team` e `CreateTeamInput`, validar `>= 0` em `CreateTeam` (`400 VALIDATION_ERROR` se negativo, default `0` quando omitido) e persistir/devolver em `INSERT` e todas as leituras (`GetForMember`, `ListByUser`, `FindByInviteCode`/`Join` e equivalentes — localizar todos os pontos que montam `Team` para não deixar `0` falso ou scan desalinhado).
  - Em `Team` adicionar `BallHolder *BallHolderInfo` com `type BallHolderInfo struct { Kind string `json:"kind"`; ID string `json:"id"`; Name string `json:"name"` }` (json `ballHolder`, retorna `null` quando nenhum responsável). Preencher de forma consistente em todas as leituras de `Team` (ex.: subqueries escalares ou helper de hidratação que busque `users.name` quando `ball_holder_user_id` não-nulo e `team_externals.nickname` quando `ball_holder_external_id` não-nulo — cuidado para externo removido: se `active=false` ou inexistente, pode continuar exibindo nome histórico ou limpar; recomendado buscar `nickname` independentemente de `active` para exibição histórica e validar `active=true` só na escrita do PATCH).
  - Implementar em `team` handler/service/rota `PATCH /api/teams/{teamId}/ball-holder` (já registrado via `team.RegisterRoutes` — não criar novo registrar em `domainRegistrars`): body `{ userId?: string|null, externalId?: string|null }`. Regras: exige membership e role `presidente` ou `tesoureira` naquele `team_id` (`403 FORBIDDEN_ROLE` para `membro`, `401` sem Bearer, `403`/`404` cross-team); ambos `userId` e `externalId` preenchidos → `400 VALIDATION_ERROR`; ambos nulos/omitidos limpa (`SET ball_holder_user_id=NULL, ball_holder_external_id=NULL`); `userId` preenchido exige membership desse usuário no `team_id` (`422` com código `BALL_HOLDER_NOT_IN_TEAM` quando inválido) e grava `ball_holder_user_id`/`external_id=NULL`; `externalId` preenchido exige linha em `team_externals` com mesmo `team_id` e `active=true` (`422` caso contrário) e grava `ball_holder_external_id`/`user_id=NULL`. Retorna `200` com o `Team` completo atualizado (`Team` já deve conter `role` do solicitante para esse time — conferir como `GetForMember` preenche `role`).
  - Testes: unitários com fake repository (ou `httptest` com handler/service de repo fake) passando sem Postgres cobrindo `valorAvulsoCents` default/negativo, PATCH ball-holder por papel (`presidente` e `tesoureira` passam, `membro` 403, cross-team 403/404, ambos preenchidos 400, limpeza null, alvo de outro time 422, externo ativo aceito), e testes SQL de migration/CRUD com `TEST_DATABASE_URL` (`t.Skip` sem banco) provando 2x seguidas da migration 004 (após 001/002/003), defaults de rachas antigos, unicidade parcial de externo ativo, CHECK de `monthly_fees` XOR e `paid_at` não afetado. Garantir que o E2E existente `main_test.go` continua passando.
  - *(O texto canônico linha a linha do delta OpenAPI está reproduzido integralmente no prompt completo `docs/arch/issues/fut-19-contrato-openapi-migration004-team.md` e na seção 3 de `docs/arch/PLANO-LOTE5.md` — seguir exatamente nomes de schemas, campos e envelopes definidos lá.)*
- **Fora de escopo:**
  - Não implementar CRUD de `/externals` (FUT-25), lógica de `fees` (FUT-24), rotas novas de `booking` (FUT-26), `avulsos` (FUT-27) nem `paymenttasks` (FUT-32) — FUT-19 entrega OpenAPI + migration 004 + `valorAvulsoCents`/`ballHolder` em `team`.
  - Não editar `002` nem `003`, `gateway/internal/fees/**`, `booking/**`, `ledger/**`, `token/**`, `auth/**`, `go.mod`/`go.sum` nem qualquer arquivo em `app/`.
  - Não montar novos registros em `domainRegistrars` em `main.go` (novas rotas desta issue ficam em `team.RegisterRoutes`; `main.go` só muda em `newPool`).
- **Arquivos permitidos:** `docs/arch/openapi-slice1.yaml`; `gateway/internal/team/**` (incluindo `migrations/004_lote5_home_racha_jogos.sql` e `migrations.go`/novo arquivo de embed); `gateway/cmd/api/main.go` (SOMENTE função `newPool`); `gateway/cmd/api/main_test.go` (SOMENTE se indispensável para subida/isolamento da nova migration nos testes, sem alterar asserções de negócio existentes)
- **Critérios de Aceite verificáveis:**
  - `docs/arch/openapi-slice1.yaml` é YAML válido e contém todas as rotas/schemas anteriores inalterados (exceto o delta explícito de `Team`, `CreateTeamRequest`, `MonthlyFeeItem`, `expiresIn` e remoção do `422` em `/monthly-fees/{userId}/settle`) e exatamente as 11 novas rotas e schemas desta spec com envelopes/campos/códigos conforme `PLANO-LOTE5.md`.
  - Aplicar `001`/`002`/`003` e rodar `004` **duas vezes seguidas** não gera erro nem objetos duplicados; rachas pré-existentes recebem `valor_avulso_cents=0` e `ballHolder=null`; constraints XOR de `monthly_fees` e `payment_task_settlements` e unicidade parcial funcionam em Postgres real.
  - `POST /api/teams` sem `valorAvulsoCents` retorna `valorAvulsoCents: 0` (retrocompatível) e com `valorAvulsoCents: 2500` persiste/retorna `2500` (negativo → `400`); PATCH `/api/teams/{teamId}/ball-holder` aceita membro e externo ativo, limpa com null, bloqueia `membro` com `403` e rejeita alvo de outro time sem alterar o racha.
  - Testes novos rodam sem Postgres (fakes/httptest) e os de integração SQL são pulados apenas com `t.Skip` quando `TEST_DATABASE_URL` está ausente; suíte completa Go passa (`go vet ./... && go test ./...`) e build Go passa.
- **Comando de teste:** `cd gateway && gofmt -l internal/team cmd/api (vazio) && go vet ./... && go build ./... && go test ./... (e com TEST_DATABASE_URL local quando disponível)`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-20, FUT-21, FUT-22, FUT-23
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-19-contrato-openapi-migration004-team.md`. Resumo: Implementar somente FUT-19 em `kimi -w fut-19-contrato-lote5 --agent go-developer` (pode abrir direto da `main` após commit dos docs). Arquivos permitidos: `docs/arch/openapi-slice1.yaml` (e demais listados em Arquivos permitidos). Escopo central: Contrato OpenAPI único do Lote 5, migration 004 idempotente e campos `valorAvulsoCents`/`ballHolder` em `team`. Critérios de aceite e comandos de teste completos estão na seção FUT-19 acima e no arquivo de prompt.

---

## FUT-20 — Renomear sub-aba para "Jogos" e suprimir/remover sections conforme periodicidade (mensal vs diário)

- **ID:** `FUT-20`
- **Título:** Renomear sub-aba para "Jogos" e suprimir/remover sections conforme periodicidade (mensal vs diário)
- **Agente responsável:** `frontend-angular`
- **História:** Como pessoa que usa a Home, quero abrir a guia Jogos sem seções redundantes de boas-vindas ou criação manual indevida no modo mensal, e ainda poder usar o formulário de criação no modo diário.
- **Contexto (2 linhas):**
  A sub-aba aparece como `'Jogo'` na Home (`app.html`) e renderiza `<app-jogo/>` (`features/jogo/jogo.html`), cujos blocos são: card do jogo, `'Sua presença'`, `'Confirmadas'` (com form `'Levar convidada (sem conta)'`), form `'Criar jogo da semana'`/`'Nova data'` e `'Primeira vez jogando com a gente?'`.
  Não há router: o label visível é texto no template do shell (`app.html`), mantendo `homeSubTab = 'jogo'` e `<app-jogo>` inalterados.
- **Escopo:**
  - Mudar o texto visível da sub-aba de navegação da Home de `"Jogo"` para `"Jogos"` em `app/src/app/app.html` (e em `app.ts` apenas se houver label string da aba lá — localizar a ocorrência exata antes de editar; **não renomear** a união de `homeSubTab` `'jogo'`, o seletor `<app-jogo>` nem a pasta `features/jogo`).
  - Em `app/src/app/features/jogo/jogo.html` e `jogo.ts`/`jogo.css`:
  - - Remover INCONDICIONALMENTE (para mensal e diário) a section `.welcome-block` cujo `<h2>` é `'Primeira vez jogando com a gente?'` (incluindo `<svg lucideHeart>` se não usado em outro ponto — limpar import `LucideHeart` em `jogo.ts` se ficar sem uso para não quebrar TS/lint). Remover classes CSS órfãs exclusivas dela (`.welcome-block`, `.welcome-text` etc., sem apagar classes compartilhadas como `.panel`).
  - - Suprimir a section `'Criar jogo da semana'` (`#create-game-title`) **quando `activeTeam()?.paymentFrequency === 'mensal'`**, incluindo o botão externo `'Nova data'` (`openCreateForm`) que a abriria. Para `'diaria'` (ou `paymentFrequency` undefined/null — fallback `'diaria'`) manter o formulário e `'Nova data'` funcionando exatamente como hoje.
  - - No estado vazio quando não há jogo futuro e `paymentFrequency === 'mensal'`: NÃO renderizar texto `'Crie o jogo da semana para começar a lista de presença.'` nem CTA de abrir criação manual — mostrar mensagem amigável curta como `'Nenhum jogo futuro agendado para este racha mensal no momento.'` (a criação automática chega na integração posterior; aqui não implementar chamadas novas).
  - - Preservar intactos nesta issue: card do próximo jogo existente, painel `'Sua presença'`, `'Confirmadas'` com `'Levar convidada (sem conta)'` (inclusive em mensal nesta etapa — a substituição por `proximos-jogos` e avulsos só acontece na integração FUT-36), e toda lógica HTTP/RSVP/create existente.
  - Atualizar `jogo.spec.ts` e `jogo-create.spec.ts` (e demais specs exclusivos da pasta `features/jogo` que já existam) para o comportamento novo: cobrir `paymentFrequency: 'mensal'` (sem `'Criar jogo da semana'`, sem botão `'Nova data'`, sem `'Primeira vez jogando com a gente'`, mesmo quando `game()` é null ou `showCreateForm()` true) e `paymentFrequency: 'diaria'`/undefined (form `'Criar jogo da semana'` e `'Nova data'` continuam funcionais e fazem POST `/games` como antes; section de boas-vindas ausente nos dois).
  - Em `app/src/app/app.spec.ts`, ajustar SOMENTE asserções que verificam o texto exato do botão da sub-aba (`'Jogo'` → `'Jogos'`), mantendo as demais asserções de navegação/HTTP intactas.
- **Fora de escopo:**
  - Não criar componentes novos de `proximos-jogos`, `sortear-times` ou `avulsos` (ficam em outras pastas em FUT-30/31 e são integrados em FUT-36).
  - Não remover ainda o painel `'Sua presença'` nem o form `'Levar convidada'` nem o card antigo — essa limpeza é da integração FUT-36 para não conflitar.
  - Não editar `app.ts` para trocar tipos/signals (`'jogo'` permanece), `core/**`, `gateway/**`, `docs/**` nem `features/rachas/**`.
- **Arquivos permitidos:** `app/src/app/app.html` (apenas label visível `"Jogo"` → `"Jogos"` da sub-aba); `app/src/app/app.ts` (apenas se houver label string `'Jogo'` da sub-aba — nunca tipo/valor `'jogo'` do signal); `app/src/app/app.spec.ts` (apenas asserções do rótulo `'Jogos'`); `app/src/app/features/jogo/jogo.ts`, `jogo.html`, `jogo.css`, `jogo.spec.ts`, `jogo-create.spec.ts` (e outros specs já existentes dentro de `app/src/app/features/jogo/` diretamente, sem subpastas)
- **Critérios de Aceite verificáveis:**
  - O botão da sub-aba no shell exibe `'Jogos'` e continua alternando `homeSubTab` para `'jogo'` renderizando `<app-jogo>` (testado em `app.spec.ts`).
  - Com `paymentFrequency: 'mensal'`, `<app-jogo>` não contém `'Criar jogo da semana'`, `'Nova data'` nem `'Primeira vez jogando com a gente'` (inclusive sem jogo agendado e com `showCreateForm`); com `'diaria'` (ou campo ausente), o form de criação e `'Nova data'` aparecem e o submit cria o jogo via POST como antes, enquanto `'Primeira vez jogando com a gente'` nunca aparece.
  - `lucideHeart` não fica importado sem uso; testes legados de RSVP, convidada e criação no diário seguem passando; `cd app && npm run test:run` e `cd app && npm run build` passam 100% sem `any`/`ngModel`.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-19, FUT-21, FUT-22, FUT-23
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-20-b1-rename-jogos-e-limpeza-sections.md`. Resumo: Implementar somente FUT-20 em `kimi -w fut-20-jogos-limpeza-b1 --agent frontend-angular` (pode abrir direto da `main` após commit dos docs). Arquivos permitidos: `app/src/app/app.html` (apenas label visível `"Jogo"` → `"Jogos"` da sub-aba) (e demais listados em Arquivos permitidos). Escopo central: Renomear sub-aba para "Jogos" e suprimir/remover sections conforme periodicidade (mensal vs diário). Critérios de aceite e comandos de teste completos estão na seção FUT-20 acima e no arquivo de prompt.

---

## FUT-21 — `ChargeButton` com ícones Lucide `HandCoins` (cobrar) e `Copy` (copiar) lado a lado à direita

- **ID:** `FUT-21`
- **Título:** `ChargeButton` com ícones Lucide `HandCoins` (cobrar) e `Copy` (copiar) lado a lado à direita
- **Agente responsável:** `frontend-angular`
- **História:** Como presidente ou tesoureira, quero ver ícones compactos e claros de cobrar e copiar lado a lado na linha do membro devedor para economizar espaço sem perder a função nem a acessibilidade.
- **Contexto (2 linhas):**
  `ChargeButton` (`app/src/app/features/rachas/charge-button/`) hoje renderiza dois botões de texto (`Cobrar pagamento da quadra` e `Copiar mensagem`) com deep link `wa.me/?text=` sem telefone e fallback de clipboard.
  A integração na lista (`rachas.html`) já decide a visibilidade (`presidente|tesoureira` e linha `PENDING`), e não será editada nesta história.
- **Escopo:**
  - Editar apenas `app/src/app/features/rachas/charge-button/**`: `charge-button.ts`, `charge-button.html`, `charge-button.css` e `charge-button.spec.ts` (manter `whatsapp-message.ts` e seu teste se existirem, sem mudar o texto do template nem a URL).
  - Importar literalmente `LucideHandCoins` e `LucideCopy` de `@lucide/angular` (ambos confirmados existentes na versão instalada `1.96.0`) e declarar diretamente no array `imports` do `@Component` (sem spread de arrays compartilhados, sem emoji).
  - Substituir o conteúdo visual dos dois `<button>` por ícones `<svg lucideHandCoins ...>` e `<svg lucideCopy ...>`: remover os textos visíveis `'Cobrar pagamento da quadra'` e `'Copiar mensagem'` de dentro dos botões (usar ícone apenas com `aria-label` descritivo e `title` nativo).
  - Botão 1 (cobrar WhatsApp, continua chamando `openWhatsapp()`): `aria-label` dinâmico `"Cobrar pagamento de " + memberName()` (ou `'Cobrar pagamento da quadra'` + nome — conter `'Cobrar pagamento'` e o nome), `title="Cobrar pagamento da quadra"`, ícone `LucideHandCoins`.
  - Botão 2 (copiar mensagem, continua chamando `copyMessage()`): `aria-label` dinâmico `"Copiar mensagem de cobrança de " + memberName()` (contendo `'Copiar mensagem'`), `title="Copiar mensagem"`, ícone `LucideCopy`.
  - Layout: container dos botões com `display: inline-flex; flex-direction: row; align-items: center; justify-content: flex-end; gap: ...` para ficarem **lado a lado, nesta ordem (`HandCoins` depois `Copy`), alinhados à direita**; ambos com `type="button"`, `min-width: 44px`, `min-height: 44px` (44x44px), `:focus-visible` visível e sem quebrar linha/scroll horizontal a 375px.
  - Manter exatamente os inputs existentes (`memberName`, `referenceDate`, `amountCents`), `message` computed, `buildChargeMessage`, `buildWhatsappUrl`, `window.open(..., '_blank', 'noopener')` e toda a lógica de `copyFeedback` (`role="status"`, texto `'Mensagem copiada'`) e `copyFallback` (texto completo visível quando clipboard falha/indisponível) — pode renderizar feedback/fallback abaixo do grupo dos ícones.
  - Reescrever/atualizar `charge-button.spec.ts`: localizar botões por `aria-label`/`button` (não mais por texto visível), testar ordem dos 2 botões no DOM (primeiro cobrar, segundo copiar), presença de `svg[lucideHandCoins]` e `svg[lucideCopy]`, atributos `title`, dimensões/classe, clique no cobrar abrindo `window.open` 1x com URL `https://wa.me/?text=` exata e sem telefone, clique no copiar chamando `writeText` com a mensagem exata e exibindo `'Mensagem copiada'`, e fallback visível sem promise rejection não tratada quando `writeText` rejeita ou `clipboard` é undefined.
- **Fora de escopo:**
  - Não editar `rachas.ts`, `rachas.html`, `rachas.css`, `rachas.spec.ts`, `summary/**` nem qualquer arquivo fora de `charge-button/`.
  - Não alterar o texto da mensagem de cobrança (`buildChargeMessage`) nem adicionar telefone, papel/RBAC ou HTTP ao componente.
  - Não adicionar o modal/ação de pagamento por tarefa aqui (fica em `task-payment/**` e na integração FUT-35).
- **Arquivos permitidos:** `app/src/app/features/rachas/charge-button/**` (somente esta pasta)
- **Critérios de Aceite verificáveis:**
  - Os botões de cobrar e copiar renderizam apenas os ícones Lucide `LucideHandCoins` e `LucideCopy` (na ordem cobrar → copiar) num grupo lado a lado alinhado à direita, com `title`, `aria-label` acessível contendo a ação e ≥44x44px, sem emoji.
  - Clicar no ícone cobrar abre `https://wa.me/?text=<encodeURIComponent(mensagem fixa)>` em nova aba (`'_blank'`, `'noopener'`) sem número de telefone na URL; clicar no copiar copia a mesma mensagem e mostra `'Mensagem copiada'` em `role="status"` (ou fallback legível quando clipboard falha).
  - Props públicas (`memberName`, `referenceDate`, `amountCents`) e seletor `app-charge-button` permanecem compatíveis com `rachas.html` sem precisar editar o pai.
  - `cd app && npm run test:run` passa 100% (incluindo specs legados de `rachas` que usam `ChargeButton` — se algum spec legado fora de `charge-button/` consultar pelo texto antigo do botão, NÃO editar o spec legado fora da pasta: ver seção de nota no prompt e reportar/implementar compatibilidade apenas se necessário — ver `prompt_extra`).
  - `cd app && npm run build` passa, sem `any`/`ngModel` e com CSS encapsulado sem overflow a 375px.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-19, FUT-20, FUT-22, FUT-23
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-21-a4-icones-charge-button.md`. Resumo: Implementar somente FUT-21 em `kimi -w fut-21-icones-charge-button --agent frontend-angular` (pode abrir direto da `main` após commit dos docs). Arquivos permitidos: `app/src/app/features/rachas/charge-button/**` (somente esta pasta). Escopo central: `ChargeButton` com ícones Lucide `HandCoins` (cobrar) e `Copy` (copiar) lado a lado à direita. Critérios de aceite e comandos de teste completos estão na seção FUT-21 acima e no arquivo de prompt.

---

## FUT-22 — Validade do access token JWT de 1 hora (`AccessTTL = time.Hour`, `ExpiresIn = 3600`) mantendo refresh de 7 dias

- **ID:** `FUT-22`
- **Título:** Validade do access token JWT de 1 hora (`AccessTTL = time.Hour`, `ExpiresIn = 3600`) mantendo refresh de 7 dias
- **Agente responsável:** `go-developer`
- **História:** Como pessoa logada no aplicativo, quero que minha sessão de acesso dure 1 hora em vez de 15 minutos sem reduzir a duração do token de renovação, para ser interrompido menos vezes durante o uso do racha.
- **Contexto (2 linhas):**
  `gateway/internal/token/token.go` define `AccessTTL = 15 * time.Minute`, `RefreshTTL = 7 * 24 * time.Hour` e preenche `Pair.ExpiresIn` como `int64(AccessTTL / time.Second)` (logo muda automaticamente para 3600 ao mudar `AccessTTL`).
  `docs/arch/openapi-slice1.yaml` está congelado nesta história e já terá a descrição de `expiresIn` atualizada por FUT-19 (não tocar nele).
- **Escopo:**
  - Em `gateway/internal/token/token.go` (e onde `AccessTTL` for referenciado): alterar `AccessTTL` para `1 * time.Hour` (ou `time.Hour`), mantendo `RefreshTTL = 7 * 24 * time.Hour`, algoritmo HS256, `iss`/`aud`, tipos `access`/`refresh`, JTI aleatório e rotação de refresh inalterados. Conferir que `Pair.ExpiresIn` resultante seja exatamente `3600` (`int64(AccessTTL / time.Second)` = 3600) e `ExpiresAt` do access = `now + 1h`, enquanto `RefreshExp` = `now + 7 dias`.
  - Buscar com `grep -rn "900\|15 \* time.Minute\|15m" gateway/` referências a 15 min/900 nos pacotes de token/auth (sem editar lógica de auth): ajustar SOMENTE literais esperados de teste em `gateway/internal/auth/*_test.go` que falharem por esperar `expiresIn: 900` (esperar `3600`), sem alterar handlers/services de `auth` nem testes de rotação/revogação.
  - Atualizar em `docs/AI_CONTEXT.md` APENAS as linhas que especificam `AccessTTL = 15 * time.Minute` e `ExpiresIn ... // 900` para `AccessTTL = 1 * time.Hour` e `3600` (não reescrever nenhum outro trecho de `AI_CONTEXT.md`).
  - Testes em `gateway/internal/token/`: provar que `IssuePair` emite access com `exp - iat == 3600s` (`AccessTTL == time.Hour`), `ExpiresIn == 3600`, refresh com `7 dias`, e que `ValidateAccess` aceita token com 59min59s de idade e rejeita (`ErrInvalidToken`) token de access expirado (ex.: com relógio/manager injetado ou assinando claims de teste com `ExpiresAt` passado usando o mesmo secret/algoritmo HS256 e validando que `ValidateAccess` rejeita expirado; não usar `time.Sleep` de minutos).
- **Fora de escopo:**
  - Não alterar `RefreshTTL`, rotação/revogação de refresh, tabela `refresh_tokens` ou migrations.
  - Não editar `docs/arch/openapi-slice1.yaml` (contrato congelado), `gateway/cmd/api/main.go`, `gateway/internal/team/**` nem qualquer arquivo de `app/`.
  - Não editar arquivos não-teste de `gateway/internal/auth/` nem adicionar variáveis de ambiente novas.
- **Arquivos permitidos:** `gateway/internal/token/**`; `gateway/internal/auth/*_test.go` (SOMENTE ajuste de literais esperados `expiresIn`/expiração de 900→3600 quando houver, sem editar lógica de teste de auth); `docs/AI_CONTEXT.md` (SOMENTE as linhas de `AccessTTL` e do comentário `ExpiresIn` 900)
- **Critérios de Aceite verificáveis:**
  - `token.AccessTTL` vale `time.Hour`; pares emitidos têm `ExpiresIn == 3600`, access `exp - iat == 3600s` e refresh `exp - iat == 7*24*3600s`.
  - `ValidateAccess` aceita access dentro de 1 hora e rejeita access com `exp` passado (teste sem `time.Sleep` real longo); refresh inválido/expirado continua rejeitado por `ValidateRefresh` e comportamento de rotação não muda.
  - `openapi-slice1.yaml` e código de produção de `internal/auth` permanecem sem alteração (apenas literais de teste em `internal/auth/*_test.go` se necessário); nenhum teste fixo com 900 continua esperando 900 indevidamente.
  - `cd gateway && gofmt -l internal/token` vazio, `go vet ./...` e `go test ./...` (e `go build ./...`) passam 100%.
- **Comando de teste:** `cd gateway && gofmt -l internal/token internal/auth (vazio) && go vet ./... && go test ./... && go build ./...`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-19, FUT-20, FUT-21, FUT-23
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-22-c2-access-token-1h-backend.md`. Resumo: Implementar somente FUT-22 em `kimi -w fut-22-token-ttl-1h --agent go-developer` (pode abrir direto da `main` após commit dos docs). Arquivos permitidos: `gateway/internal/token/**` (e demais listados em Arquivos permitidos). Escopo central: Validade do access token JWT de 1 hora (`AccessTTL = time.Hour`, `ExpiresIn = 3600`) mantendo refresh de 7 dias. Critérios de aceite e comandos de teste completos estão na seção FUT-22 acima e no arquivo de prompt.

---

## FUT-23 — Interceptor trata `/api` com Bearer + refresh single-flight em 401 e redireciona à tela de login com aviso quando sessão expira

- **ID:** `FUT-23`
- **Título:** Interceptor trata `/api` com Bearer + refresh single-flight em 401 e redireciona à tela de login com aviso quando sessão expira
- **Agente responsável:** `frontend-angular`
- **História:** Como pessoa usando o app, quero que chamadas da API renovem minha sessão automaticamente quando o access expira e só me levem de volta à tela de login quando a renovação falhar, com um aviso claro de sessão expirada.
- **Contexto (2 linhas):**
  Não há router: `<app-login/>` é renderizado pelo gate `!auth.isAuthenticated()` de `app.html`. `authInterceptor` já está registrado em `app.config.ts`, mas só trata `/auth/` não-público e ignora `/api/**` (causando o bug P3-01).
  `AuthService` já tem `refresh()` single-flight, `logout()`, `getAccessToken()`, `isAuthenticated()`, `user()` e restauração de sessão no construtor; services de domínio anexam Bearer manualmente com `setHeaders`/`headers` (`HttpRequest.clone` com `setHeaders` sobrescreve header homônimo).
- **Escopo:**
  - Absorve integralmente **P3-01** (referência: `docs/arch/issues/p3-01-401-api-sem-refresh.md`). Ler `app/src/app/core/auth/auth.service.ts`, `auth.interceptor.ts`, testes existentes em `core/auth/**`, `features/login/login.ts`/`login.html`/`login.css`/`login.spec.ts` e `app.config.ts` (leitura; `app.config.ts` já tem `provideHttpClient(withInterceptors([authInterceptor]))` e NÃO precisa editar).
  - Em `AuthService` (`core/auth/auth.service.ts`), adicionar signal público readonly para aviso de sessão expirada (ex.: private `sessionNoticeState = signal<string>('')`, public `readonly sessionNotice = this.sessionNoticeState.asReadonly()`), com constante exportada `SESSION_EXPIRED_MESSAGE = 'Sessão expirada. Faça login novamente.'`:
  - - Distinguir expiração involuntária de logout voluntário: criar/usar método público específico para sessão expirada (ex.: `expireSession()`), que limpa `authTokens` e estado de usuário/autenticação de forma segura sem disparar loop de `POST /auth/logout` e seta `sessionNoticeState.set(SESSION_EXPIRED_MESSAGE)`.
  - - `logout()` manual (botão Sair) NÃO pode deixar `sessionNotice` preenchido (limpar `sessionNoticeState` em logout manual); login/cadastro bem-sucedido e início de nova tentativa de autenticação também limpam `sessionNoticeState` para a mensagem sumir ao logar.
  - - Preservar `restoreSession` do construtor e `refresh()` single-flight funcionando (não quebrar testes existentes de `core/auth`). Se o refresh da restauração inicial falhar por refresh inválido/expirado, pode exibir a mesma mensagem de sessão expirada ou manter comportamento silencioso — escolher UM comportamento e testá-lo explicitamente (recomendado: manter restauração inicial silenciosa quando usuário ainda não estava autenticado na tela, e exibir `SESSION_EXPIRED_MESSAGE` nas expirações involuntárias durante a sessão, inclusive 401 com refresh falho após sessão ativa — documentar a escolha no código/testes sem afetar aceite do interceptor).
  - Em `core/auth/auth.interceptor.ts`:
  - - Identificar URLs da própria API por path relativo (`req.url` começando com `'/api/'` ou `'/auth/'` após remover query string `req.url.split('?')[0]`; se `environment` tiver URL absoluta de API não é o padrão atual — cobrir `startsWith('/api/')` e URLs absolutas same-origin só se necessário, sem anexar Bearer em domínio externo).
  - - Públicas que NUNCA levam Bearer nem passam por refresh em 401: `/auth/google`, `/auth/apple`, `/auth/email/register`, `/auth/email/login`, `/auth/refresh` (além de qualquer URL fora de `/api/` e `/auth/`).
  - - Demais rotas `/api/...` e `/auth/...` protegidas: anexar/atualizar `Authorization: Bearer <token>` quando houver `auth.getAccessToken()` (usando `setHeaders` para sobrescrever token manual vencido que service tenha colocado).
  - - Em `401` numa request protegida com `!req.context.get(RETRIED)`: chamar `from(auth.refresh())` (single-flight já existente em `AuthService`), dar `switchMap` para repetir a request original **1 vez** com `context` contendo `RETRIED: true` e header `Authorization: Bearer <novoToken>` via `setHeaders` (sobrescrevendo o header velho que estava em `req`).
  - - Se `auth.refresh()` rejeitar/retornar erro (ex.: `401 INVALID_REFRESH_TOKEN`) ou o retry voltar `401`: chamar o método de sessão expirada do `AuthService` (`expireSession()` ou equivalente que limpa sessão local e seta a mensagem exata) e propagar o erro via `throwError` para a feature (sem unhandled rejection no interceptor). Não acionar refresh/expire em `401` de login com senha errada (`/auth/email/login` é pública).
  - Em `features/login/login.html` e `login.css` (e `login.ts` se precisar expor `auth.sessionNotice` — `Login` já injeta `AuthService`? Verificar; expor getter/signal público readonly seguindo padrão da classe, sem mexer no `form` Signal Forms): renderizar banner visível no topo do card de login quando `sessionNotice()` não-vazio, ex.: `<p role="status" class="session-notice" data-testid="session-expired-banner">{{ sessionNotice() }}</p>` com contraste legível e sem alterar os inputs/botões de login/cadastro.
  - Testes obrigatórios em `core/auth/auth.interceptor.spec.ts` (ou spec novo na pasta `core/auth/`): (1) request GET `/api/teams` anexa Bearer atual e NÃO altera URLs públicas `/auth/refresh` nem externas `https://example.com/x`; (2) `401` em `/api/teams` dispara 1 único `POST /auth/refresh` mesmo com 2 requests concorrentes ou sequenciais não-retry, repete a original com novo Bearer sobrescrevendo Bearer antigo e conclui `200`; (3) falha do `POST /auth/refresh` com 401 limpa tokens, faz `isAuthenticated()` virar `false` (tela cai no gate `<app-login/>`), seta `sessionNotice` igual a `'Sessão expirada. Faça login novamente.'` e não repete request original indefinidamente (máx. 1 retry); (4) logout manual não exibe banner e login bem-sucedido limpa `sessionNotice`. Testes em `features/login/login.spec.ts` verificando banner renderizado com texto exato quando `sessionNotice` setado e ausente após login/limpeza. Garantir que specs existentes de `core/auth` passam (atualizar apenas expectativas que assumiam explicitamente o bug antigo de não anexar Bearer em `/api` — se existir spec fora de `core/auth`/`features/login` quebrando por isso, NÃO editá-lo: reportar no handoff).
- **Fora de escopo:**
  - Não criar `provideRouter`, rotas URL, `/login` URL nem feature `'jogo login'` (tela de login é o gate `<app-login/>` existente).
  - Não editar `app.ts`/`app.html` (gate já reage a `isAuthenticated()`), `app.config.ts` (interceptor já registrado), `core/team/**`, `gateway/**`, `package.json`.
  - Não alterar TTL no backend Go (é FUT-22) nem a duração de refresh.
- **Arquivos permitidos:** `app/src/app/core/auth/**` (incluindo `auth.interceptor.ts`, `auth.service.ts` e seus specs/novos specs na pasta); `app/src/app/features/login/**` (incluindo `login.ts`, `login.html`, `login.css`, `login.spec.ts`)
- **Critérios de Aceite verificáveis:**
  - Requests `/api/...` recebem `Authorization: Bearer` válido pelo interceptor (sem duplicar header inválido de services) e `401` em `/api/...` dispara exatamente 1 refresh compartilhado e 1 repetição com o novo token (`HttpContext` `RETRIED` impedindo loop); rotas públicas de auth e URLs externas não recebem Bearer nem refresh.
  - Quando refresh falha por sessão inválida/expirada (ou retry retorna 401 de sessão expirada), tokens/sessão são limpos (`isAuthenticated()` false → gate `<app-login/>` renderiza login sem precisar de rota) e `<app-login>` exibe banner com o texto exato `'Sessão expirada. Faça login novamente.'`; logout manual pelo botão Sair não mostra esse banner e um novo login bem-sucedido limpa o aviso.
  - `AuthService.refresh()` continua single-flight e a restauração de sessão com refresh válido continua funcionando; specs existentes de `core/auth` e `features/login` passam.
  - `cd app && npm run test:run` e `cd app && npm run build` passam 100% sem `any`/`ngModel`/`provideRouter`.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-19, FUT-20, FUT-21, FUT-22
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-23-c2-interceptor-api-e-sessao-expirada.md`. Resumo: Implementar somente FUT-23 em `kimi -w fut-23-interceptor-api-expiracao --agent frontend-angular` (pode abrir direto da `main` após commit dos docs). Arquivos permitidos: `app/src/app/core/auth/**` (incluindo `auth.interceptor.ts`, `auth.service.ts` e seus specs/novos specs na pasta) (e demais listados em Arquivos permitidos). Escopo central: Interceptor trata `/api` com Bearer + refresh single-flight em 401 e redireciona à tela de login com aviso quando sessão expira. Critérios de aceite e comandos de teste completos estão na seção FUT-23 acima e no arquivo de prompt.

---

## FUT-24 — `fees` em Go: meta mensal = valor cheio informado (sem multiplicar por jogos), linhas e baixa de externos e `paidCents` correto (P3-02)

- **ID:** `FUT-24`
- **Título:** `fees` em Go: meta mensal = valor cheio informado (sem multiplicar por jogos), linhas e baixa de externos e `paidCents` correto (P3-02)
- **Agente responsável:** `go-developer`
- **História:** Como tesoureira de um racha mensal, quero que o valor mensal informado seja dividido diretamente entre membros e externos ativos — sem ser multiplicado pelo número de dias do mês — e que mensalidades pagas nunca sumam do total pago quando alguém deixa de ser membro ativo.
- **Contexto (2 linhas):**
  Hoje `fees` calcula `monthlyTargetCents = rent_amount_cents × GamesInMonth(weekday, ano, mês)` (tratando `rent_amount_cents` como valor por jogo) e `monthly_fees.user_id` era NOT NULL.
  FUT-19 já criou a migration 004 (`monthly_fees.user_id` nullable, `external_id` + CHECK XOR + índice único parcial, `team_externals`) e atualizou `MonthlyFeeItem` no OpenAPI congelado.
- **Escopo:**
  - Trabalhar exclusivamente em `gateway/internal/fees/**` (repositório, service, model, handler e testes). Não editar OpenAPI, `main.go` nem migrations — usar exatamente os endpoints e schemas já fixados em `openapi-slice1.yaml` (ler `MonthlyFeesResponse`, `MonthlyFeeItem` novo e a nova rota `/monthly-fees/externals/{externalId}/settle`).
  - Ajustar modelos Go de resposta para refletir `MonthlyFeeItem`: `UserID *string` (json `userId`), `ExternalID *string` (json `externalId`), `IsExternal bool` (json `isExternal`), `Name string`, `Role *string` (json `role` — `nil` para externo, `'presidente'|'tesoureira'|'membro'` para membro), `AmountCents int64`, `Status string`, `PaidAt *time.Time`. Manter `MonthlyFeesResponse` com `month`, `paymentFrequency`, `dueDay`, `dueDate`, `monthlyTargetCents`, `baseAmountCents`, `paidCents`, `remainingCents`, `fees`.
  - **Nova fórmula da meta mensal (A1):** quando `payment_frequency == 'mensal'`, `rent_amount_cents > 0` e `n > 0`: `monthlyTargetCents = teams.rent_amount_cents` (o valor informado é o valor cheio TOTAL da quadra no mês — **PROIBIDO multiplicar por `GamesInMonth` ou por qualquer contagem de dias**). Pode manter ou remover `GamesInMonth` (remover chamadas/uso e testes antigos que esperavam multiplicação por 4/5; remover função morta se não for usada em nenhum lugar).
  - Definir universo `U` de participantes cobráveis do mês para geração: membros com linha em `memberships` para `team_id` (ordenados deterministicamente por `user_id ASC`) + externos ativos (`team_externals.active = true` para o mesmo `team_id`, ordenados por `external_id ASC`); ordenação global determinística para distribuição do resto de centavos: por chave estável ex.: membros primeiro por `user_id ASC` seguidos de externos por `external_id ASC` (ou chave unificada — fixar e documentar: membros por `user_id` e depois externos por `external_id` garante determinismo simples). `n = len(U)` para geração inicial.
  - Geração idempotente transacional (`BEGIN`/`COMMIT`/`ROLLBACK` com proteção contra concorrência — ex.: `pg_advisory_xact_lock` por `team_id+reference_month` ou constraint única + `ON CONFLICT DO NOTHING` corretamente configurado para os dois índices):
  - - Caso não mensal, `rent_amount_cents == 0` ou `n == 0` (sem membros nem externos ativos): não inserir linhas; devolver `200` com `paymentFrequency` real, `dueDay`/`dueDate` coerentes, totais conforme regra de `paidCents` abaixo (para mês sem elegibilidade de geração, totais zerados e `fees: []` como antes — manter comportamento atual nesses casos degenerados, testado).
  - - Se mês ainda não tem NENHUMA linha em `monthly_fees` (lote inicial): `base = floor(monthlyTargetCents / n)`, `rem = monthlyTargetCents % n`; inserir 1 linha por integrante de `U` com `base` e `+1` para os primeiros `rem` na ordem determinística, garantindo **`SUM(amount_cents das inseridas) == monthlyTargetCents`**. Linhas de membro usam `user_id` preenchido e `external_id = NULL`; linhas de externo usam `user_id = NULL` e `external_id` preenchido (`status = 'PENDING'`, `reference_month` = primeiro dia do mês, `amount_cents >= 0` — atenção: constraint antiga de `monthly_fees.amount_cents` era `>= 0`, não alterar migration).
  - - Se mês JÁ tem linhas: **nunca reescrever `amount_cents`, `status` ou `paid_at` de linhas existentes** (nem PENDING nem PAID). Inserir com segurança contra conflito apenas participantes atuais de `U` ainda sem linha no mês: novos membros/externos recebem `baseAmountCents = floor(monthlyTargetCents / n)`? **Atenção à estabilidade definida no brainstorm:** em mês já gerado, o novo participante recebe `baseAmountCents` vigente do resumo atual (`floor(monthlyTargetCents / len(U atual))`), sem alterar linhas antigas. Fixar assim e testar que soma de linhas existentes não muda.
  - - Montar `fees` da resposta listando **todas as linhas `monthly_fees` existentes daquele `(team_id, reference_month)`** (não só de membros atuais — ver P3-02 e integridade histórica): para linhas de membro (`user_id` não-nulo), buscar `name` em `users` e `role` em `memberships` via `LEFT JOIN` — se a pessoa não tem mais membership, ainda exibir a linha com `role` fallback `'membro'`? Para preservar schema e consistência: `name` vem de `users` (`LEFT JOIN users ON users.id = mf.user_id`, fallback string vazia ou nome preservado — `users` não é deletado por remoção de membership), `role` pode vir de `memberships` (`COALESCE(m.role, 'membro')` como `*string` ou manter `role` não-nulo para membro usando `COALESCE(m.role,'membro')` — escolher `COALESCE(m.role,'membro')` de forma que para membro `role` seja sempre string válida e para externo `role = NULL`, `name` do `team_externals.nickname`). Para linhas de externo (`external_id` não-nulo): `name` de `team_externals.nickname`, `isExternal = true`, `userId = null`, `externalId` preenchido, `role = null`. Ordenar `fees` por `name ASC` e desempate por ID ASC (determinístico).
  - - **`paidCents` correto (P3-02):** calcular via subquery SQL direta `SELECT COALESCE(SUM(amount_cents), 0) FROM monthly_fees WHERE team_id = $1 AND reference_month = $2 AND status = 'PAID'` — incluindo linhas `PAID` de pessoas que saíram do racha ou externos desativados. `remainingCents = max(0, monthlyTargetCents - paidCents)` (em mês elegível). `baseAmountCents = floor(monthlyTargetCents / nAtual)` quando `nAtual > 0` (base calculada pela composição atual — e em mês já gerado não reescreve parcelas existentes).
  - Implementar `POST /api/teams/{teamId}/monthly-fees/externals/{externalId}/settle` (registrar em `fees.RegisterRoutes` no `handler.go` existente — `main.go` já chama `fees.RegisterRoutes`, então **não editar `main.go`**):
  - - Somente `tesoureira` do mesmo `team_id` (`membro` e `presidente` → `403 FORBIDDEN_ROLE`; sem membership → `403`; sem Bearer → `401`; alvo externo não pertencente ao time → `404`).
  - - Body JSON opcional `{ "month"?: "YYYY-MM" }` (aceitar body vazio/EOF como mês atual de `now()` injetável; `month` mal formatado → `400 VALIDATION_ERROR`; NUNCA retornar `422` nesta rota nem no settle de membro — manter settle de membro sem `422`).
  - - Transacional: garantir que existe linha daquele externo no mês se externo estiver ativo e racha mensal elegível (rodando a mesma rotina idempotente de garantia dentro da tx quando aplicável — se o mês já tinha linhas e o externo ainda não, a regra de inserção acima pode inserir para ele com `baseAmountCents`; se externo `active=false` ou sem linha elegível, `404 NOT_FOUND`). Fazer baixa idempotente atualizando apenas linha `PENDING` (`UPDATE monthly_fees SET status='PAID', paid_at = COALESCE(paid_at, $now), paid_by = $userID WHERE team_id=$1 AND external_id=$2 AND reference_month=$3` e devolver `paid_at` original — manter `paidAt` da primeira baixa em chamadas repetidas/concorrentes). Retornar `200` com `{ externalId, month, amountCents, status: 'PAID', paidAt }`.
  - - Isolamento contábil: nenhuma operação de `fees` grava em `ledger_entries` nem em `charges` nem altera `game_sessions`.
  - Testes: atualizar todos os testes existentes de `fees` que esperavam `×4`/`×5` (agora meta = valor informado cheio; ex.: `rent = 80000` e 4 membros → meta `80000`, `base = 20000`, 4 linhas `20000`; 5 ocorrências de weekday continuam meta `80000`, nunca `100000`/`40000`). Novos testes com repo fake cobrindo: soma exata com resto entre membros+externos (`80001` com 3 → `26668, 26667, 26666` na ordem fixa e soma `80001`); mês já gerado preserva linhas antigas e dá base atual a novo membro/externo; divisão inclui externo ativo no `n`; externo inativo não recebe linha nova; `paidCents` soma `PAID` mesmo de membro que deixou de estar em `memberships` ou externo inativo (P3-02); settle de externo por `tesoureira` 200, `presidente`/`membro` 403 `FORBIDDEN_ROLE`, cross-team 403/404, repetida preserva `paidAt`, `month` inválido 400 (não 422). Testes SQL com `TEST_DATABASE_URL` (`t.Skip` sem banco) validando unicidade parcial `(team_id, reference_month, external_id)` (inclusive 2 inserts com `external_id` repetido falhando e múltiplas linhas com `user_id NULL` não colidindo entre externos diferentes).
- **Fora de escopo:**
  - Não editar `gateway/internal/team/**`, `booking/**`, `ledger/**`, `paymenttasks/**`, `avulsos/**`, `cmd/api/main.go` nem `docs/arch/openapi-slice1.yaml` nem migrations (`004` já foi criada por FUT-19).
  - Não integrar mensalidade com `ledger_entries` nem criar estorno de mensalidade.
  - Não buscar, salvar ou retornar telefone de ninguém.
- **Arquivos permitidos:** `gateway/internal/fees/**` (somente este pacote)
- **Critérios de Aceite verificáveis:**
  - Para racha mensal com `rent_amount_cents = 80000` em mês com 5 ocorrências do weekday e 4 participantes elegíveis, `monthlyTargetCents == 80000` (sem multiplicar por 5 nem 4) e as 4 parcelas somam exatamente `80000`; resto de centavos é distribuído deterministicamente preservando `SUM == monthlyTargetCents`.
  - Externos fixos ativos (`team_externals`) entram no divisor inicial e recebem linhas próprias em `monthly_fees` (`userId=null`, `externalId` preenchido, `isExternal=true`, `role=null`, `name=nickname`), com unicidade por `(team_id, reference_month, external_id)`; mês já gerado não reescreve linhas antigas.
  - `paidCents` é a soma de TODAS as `monthly_fees` `PAID` do `(team_id, month)` via SQL/subquery independente de membership atual: baixar fee de um membro, remover a membership dele no banco e consultar de novo mantém `paidCents` e `remainingCents` corretos (P3-02 resolvido).
  - `POST /monthly-fees/externals/{externalId}/settle` exige `tesoureira` (`presidente`/`membro` → `403`), é idempotente preservando `paidAt`, responde `400` a `month` inválido, e tanto ela quanto o settle de membro não emitem nem declaram necessidade de `422`; cross-team retorna `403`/`404`; nada escreve em `ledger_entries`/`charges`.
  - `cd gateway && gofmt -l internal/fees` vazio e `go vet ./... && go test ./...` passam sem `TEST_DATABASE_URL` e também com Postgres local quando `TEST_DATABASE_URL` está definido.
- **Comando de teste:** `cd gateway && gofmt -l internal/fees (vazio) && go vet ./... && go test ./... (e TEST_DATABASE_URL=<postgres local> go test ./internal/fees/... -count=1 quando banco disponível)`
- **Depende de:** FUT-19
- **Pode rodar em paralelo com quais IDs:** FUT-25, FUT-26, FUT-27, FUT-28, FUT-29, FUT-30, FUT-31
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-24-a1-fees-rateio-mensal-externos.md`. Resumo: Implementar somente FUT-24 em `kimi -w fut-24-fees-a1-externos --agent go-developer` (após merge prévio de FUT-19 na `main` local). Arquivos permitidos: `gateway/internal/fees/**` (somente este pacote). Escopo central: `fees` em Go: meta mensal = valor cheio informado (sem multiplicar por jogos), linhas e baixa de externos e `paidCents` correto (P3-02). Critérios de aceite e comandos de teste completos estão na seção FUT-24 acima e no arquivo de prompt.

---

## FUT-25 — Backend de externos fixos do racha (`/externals`): CRUD com soft-delete, apelido único e sincronização automática de presença futura

- **ID:** `FUT-25`
- **Título:** Backend de externos fixos do racha (`/externals`): CRUD com soft-delete, apelido único e sincronização automática de presença futura
- **Agente responsável:** `go-developer`
- **História:** Como membro de um racha, quero cadastrar uma pessoa recorrente que não tem conta no aplicativo na lista fixa de externos do racha para que ela apareça nas próximas listas de presença e entre na divisão do racha sem precisar ser relançada toda semana.
- **Contexto (2 linhas):**
  FUT-19 criou `team_externals` (`active`, único `lower(nickname)` por `team_id` ativo) e a coluna `game_rsvps.external_participant_id`, e documentou as rotas `/api/teams/{teamId}/externals` no OpenAPI congelado.
  `game_rsvps` já tem índice único por `lower(guest_name)` por jogo e CHECK `(user_id IS NULL) <> (guest_name IS NULL)` — externos usam `user_id=NULL`, `guest_name=nickname` e `external_participant_id` preenchido.
- **Escopo:**
  - Editar exclusivamente `gateway/internal/team/**` (novos arquivos `externals*.go` na mesma pasta `team` para aproveitar `team.RegisterRoutes` já montado em `main.go` — **não editar `main.go` nem `openapi-slice1.yaml` nem migrations**). SQL `pgx` parametrizado direto também em `game_rsvps` e `monthly_fees` (sem importar `booking`/`fees`).
  - Implementar em `team` service + handler + registro das 3 rotas em `team.RegisterRoutes` conforme OpenAPI:
  - - `GET /api/teams/{teamId}/externals` (qualquer papel com membership no `team_id`): devolve `200 { "externals": [...] }` contendo **somente `active = true`** ordenados por `nickname ASC, id ASC` (array `[]` nunca `null` quando vazio — usar slice inicializada `make([]..., 0)` para serializar `[]` e não `null`).
  - - `POST /api/teams/{teamId}/externals` (qualquer papel com membership — `presidente`, `tesoureira` e `membro` passam; sem membership/cross-team `403` ou `404`): body `{ "nickname": string }`, `.TrimSpace()`, validar comprimento de runas entre 2 e 80 (`400 VALIDATION_ERROR` fora disso). Inserir com `active=true`, `created_by` = usuário logado. Respeitar unicidade case-insensitive entre ativos: capturar violação do índice único (`pgconn.PgError` código `23505`) e responder **`409` com código `EXTERNAL_EXISTS`** (mensagem PT-BR curta, ex.: `'Já existe uma pessoa com esse apelido neste racha.'`). Retornar `201` com `ExternalParticipant` (`id, teamId, nickname, active: true, createdAt`).
  - - `DELETE /api/teams/{teamId}/externals/{externalId}` (qualquer papel com membership): soft-delete idempotente porém com `404` para alvo inválido — em transação: localizar linha em `team_externals` com `id = $externalId AND team_id = $teamId AND active = true`; se não existir (inexistente, já inativo ou de outro team), responder `404` sem alterar nada. Existindo: marcar `active = false, removed_at = now` e executar efeitos futuros abaixo dentro da MESMA transação. Responder `204`.
  - **Sincronização de presença nos jogos (regra A3: externo ativo entra confirmado automaticamente nos próximos jogos persistidos):**
  - - Ao **adicionar** externo (`POST`), dentro da mesma transação após inserir: buscar jogos futuros já persistidos do racha (`game_sessions` com `team_id` e `starts_at > $now` — usar relógio `now` injetável no service/repository com default `time.Now` para testes determinísticos) e para cada um garantir RSVP confirmado do externo: primeiro tentar `UPDATE game_rsvps SET external_participant_id = $extID, status = 'confirmed' WHERE game_id = $gameID AND lower(guest_name) = lower($nickname) AND user_id IS NULL` (vincula linha de convidada homônima já existente — cuidado: se já existir `external_participant_id` diferente não sobrescrever; adicionar `AND (external_participant_id IS NULL OR external_participant_id = $extID)`); se `UPDATE` não afetou linha, `INSERT INTO game_rsvps (game_id, user_id, guest_name, external_participant_id, status, is_first_time) VALUES ($gameID, NULL, $nickname, $extID, 'confirmed', false) ON CONFLICT DO NOTHING`.
  - - Criar função/helper exportado ou consulta SQL simples reutilizável em testes e deixar claro que `booking` fará o equivalente para jogos criados depois via SQL própria. Se apelido colidir com outro `guest_name` por causa de índice único de `lower(guest_name)` ao inserir, tratar `23505` relendo a linha existente do jogo e vinculando apenas se `user_id IS NULL` e `(external_participant_id IS NULL)` — nunca falhar toda criação de externo por conflito de convidada avulsa: nesse caso, garantir o vínculo via `UPDATE` com `external_participant_id = COALESCE(external_participant_id, $extID)` desde que não pertença a outro externo.
  - - Ao **remover** externo (`DELETE` soft-delete): na mesma transação, (i) atualizar RSVPs desse externo em jogos **futuros** (`g.starts_at > $now` e `gr.external_participant_id = $extID` com `team_id` do racha via join `game_sessions`) para `status = 'declined'` (preserva histórico e decrementa `confirmedCount` sem apagar linha; jogos passados não são tocados); (ii) `DELETE FROM monthly_fees WHERE team_id = $teamID AND external_id = $extID AND status = 'PENDING'` (remove apenas mensalidades **não pagas** — `PAID` são preservadas integralmente para `paidCents`/histórico; também apagar `PENDING` de meses futuros se houver).
  - Criar modelo Go `ExternalParticipant` com campos JSON exatos do OpenAPI (`id`, `teamId`, `nickname`, `active`, `createdAt` — sem campo `teamId` faltando). Validar todos os acessos por `team_id` + `memberships` via SQL, nunca confiar no body/path isoladamente.
  - Testes: unitários com repositório fake em memória (`go test` verde sem Postgres) cobrindo permissões (`presidente`, `tesoureira` e `membro` podem GET/POST/DELETE; não-membro 403; cross-team 403/404), trim/tamanho 2..80 (`1` char e `81` chars → 400), unicidade case-insensitive (`'Zé'` e `'zé'` → segundo retorna 409 `EXTERNAL_EXISTS`), apelido removido pode ser recadastrado (`active=false` libera índice parcial), lista devolve `[]` vazio e não `null` nem inativos. Testes SQL de integração com `TEST_DATABASE_URL` (`t.Skip` quando ausente, seguindo isolação de schema de testes do pacote `team`) provando: `POST` cria linha ativa e gera RSVP `confirmed` para os 2 jogos futuros existentes (e não para jogo passado); provar via SQL direto em `game_rsvps` (sem importar o pacote `booking`) que `guest_name`/`status`/`external_participant_id` estão corretos; `DELETE` deixa `active=false`, marca RSVPs futuros como `declined`, apaga `monthly_fees` PENDING do externo e **preserva `monthly_fees` PAID**, e remover 2x retorna `404` na segunda.
- **Fora de escopo:**
  - Não editar `main.go` (`team.RegisterRoutes` já é chamado), `openapi-slice1.yaml`, migrations `002`/`003`/`004`, `gateway/internal/fees/**`, `booking/**`, `ledger/**`, `token/**` nem `app/**`.
  - Não criar campo telefone/e-mail em `team_externals` nem juntar automaticamente externo a `users` por nome.
  - Não alterar papéis em `memberships` (somente leitura para RBAC).
- **Arquivos permitidos:** `gateway/internal/team/**` (novos arquivos de externos e edição de `RegisterRoutes`/modelos do próprio `team`; proibido `main.go`)
- **Critérios de Aceite verificáveis:**
  - `GET`, `POST` e `DELETE` `/api/teams/{teamId}/externals...` funcionam na mux real via `team.RegisterRoutes` exigindo JWT + membership; `presidente`, `tesoureira` e `membro` conseguem listar/adicionar/remover; cross-team retorna `403`/`404` sem ler/alterar externos de outro racha.
  - `nickname` é normalizado com trim, validado entre 2 e 80 caracteres, único case-insensitive entre ativos do racha (`409 EXTERNAL_EXISTS` em duplicata ativa, permitindo recadastrar após remoção soft); `GET` devolve apenas ativos e `[]` (não `null`) quando vazio; não existe telefone no payload nem no banco.
  - Criar externo persiste linha ativa e garante RSVP `confirmed` com `user_id NULL`, `guest_name = nickname` e `external_participant_id` correto nos jogos futuros já persistidos do racha (sem duplicar em repetição nem sobrescrever `user_id` de membro).
  - Remover externo faz soft-delete (`active=false`), marca seus RSVPs de jogos futuros como `declined` (preservando passados), apaga suas linhas `monthly_fees` `PENDING` do racha e preserva todas as `PAID`; responde `404` para externo inexistente/já inativo ou de outro time.
  - `cd gateway && gofmt -l internal/team` vazio, `go vet ./... && go test ./...` verdes sem banco e com `TEST_DATABASE_URL` (testes SQL rodando quando banco presente).
- **Comando de teste:** `cd gateway && gofmt -l internal/team (vazio) && go vet ./... && go test ./... (e TEST_DATABASE_URL=<postgres local> go test ./internal/team/... -count=1 quando banco disponível)`
- **Depende de:** FUT-19
- **Pode rodar em paralelo com quais IDs:** FUT-24, FUT-26, FUT-27, FUT-28, FUT-29, FUT-30, FUT-31
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-25-a3-externals-crud-e-presenca-go.md`. Resumo: Implementar somente FUT-25 em `kimi -w fut-25-externals-crud-presenca --agent go-developer` (após merge prévio de FUT-19 na `main` local). Arquivos permitidos: `gateway/internal/team/**` (novos arquivos de externos e edição de `RegisterRoutes`/modelos do próprio `team`; proibido `main.go`). Escopo central: Backend de externos fixos do racha (`/externals`): CRUD com soft-delete, apelido único e sincronização automática de presença futura. Critérios de aceite e comandos de teste completos estão na seção FUT-25 acima e no arquivo de prompt.

---

## FUT-26 — `booking` em Go: garantia idempotente das 3 próximas datas mensais (`ensure-next`) e confirmação de data diária (`confirm-date`)

- **ID:** `FUT-26`
- **Título:** `booking` em Go: garantia idempotente das 3 próximas datas mensais (`ensure-next`) e confirmação de data diária (`confirm-date`)
- **Agente responsável:** `go-developer`
- **História:** Como pessoa de um racha, quero que abrir a guia Jogos já traga os próximos jogos do meu racha no dia e horário combinados sem precisar criá-los manualmente nem correr risco de duplicar datas.
- **Contexto (2 linhas):**
  `game_sessions` hoje só nasce por `POST /games` manual, com `closes_at = starts_at - 48h`. Não existe job nem tabela de reserva.
  FUT-19 já registrou no OpenAPI `POST /api/teams/{teamId}/games/ensure-next` e `POST /api/teams/{teamId}/games/confirm-date`, e criou `team_externals` e `game_rsvps.external_participant_id`.
- **Escopo:**
  - Editar apenas `gateway/internal/booking/**` (registrar as 2 rotas novas dentro de `booking.RegisterRoutes` em `handler.go` — `main.go` já chama `booking.RegisterRoutes`, então **não editar `main.go` nem OpenAPI nem migrations**). Sem importar `team`, `fees` ou `ledger` — acessar `teams`, `team_externals` e `game_rsvps` via SQL `pgx` direto.
  - Helpers puros exportados (ou internos testados) de calendário com fuso fixo `America/Bahia` (`time.LoadLocation("America/Bahia")` — fuso Bahia sem horário de verão):
  - - `ParseRachaWeekday(s string) (time.Weekday, bool)`: mapear labels do form (`"segunda-feira"`, `"terça-feira"`, `"quarta-feira"`, `"quinta-feira"`, `"sexta-feira"`, `"sábado"` (aceitar também `"sabado"`), `"domingo"`) e curtos (`"segunda"`, `"terça"`/`"terca"`, `"quarta"`, `"quinta"`, `"sexta"`, `"sabado"`/`"sábado"`, `"domingo"`) com `strings.ToLower(strings.TrimSpace(...))`. Retornar `ok=false` para vazio/desconhecido.
  - - `ParseStartTimeHM(s string) (hour, min int, ok bool)`: aceitar estritamente `HH:MM` (`0` a `23` horas, `0` a `59` minutos, com regex/parse após trim — aceitar `9:30` ou exigir 2 dígitos? Aceitar `HH:MM` com 1 ou 2 dígitos de hora entre 0-23 e 2 de minuto ou normalizar; mais simples: validar regex `^\d{1,2}:\d{2}$` e faixas 0..23 / 0..59, devolvendo inteiros). Inválido → `ok=false`.
  - - `NextOccurrences(weekday string, startTime string, count int, now time.Time) []time.Time`: se weekday ou startTime inválidos, retornar slice vazio (NUNCA inventar datas nem fallback de 4 dias); caso válidos, converter `now` para o fuso `America/Bahia` e calcular as próximas `count` datas futuras estritas (`startsAt` em `America/Bahia` > `now` — se a ocorrência de hoje no horário ainda estiver no futuro em relação a `now`, incluí-la; se horário de hoje já passou, começar na próxima semana) na ordem crescente, retornadas como `time.Time` com local correto.
  - Rota `POST /api/teams/{teamId}/games/ensure-next` (qualquer membro com membership em `team_id`; sem Bearer `401`; cross-team `403`/`404`):
  - - Ler `payment_frequency`, `weekday`, `start_time`, `venue_name`, `rent_amount_cents` de `teams` por SQL. Se `payment_frequency != 'mensal'` (ex.: `'diaria'`): **não persistir nada** e responder `200` com `{ "games": [] }` imediatamente.
  - - Se mensal mas `NextOccurrences` devolver lista vazia (`weekday`/`startTime` vazio ou inválido): responder `200` com `{ "games": [] }` sem criar jogo.
  - - Caso mensal elegível: relógio `now` injetável no service/handler de `booking` (verificar construtor existente — se já tem `now func() time.Time` ou campo similar, reutilizar sem quebrar `main.go`; senão adicionar campo com default `time.Now` mantendo assinatura do construtor usado em `main.go`). Calcular `alvo := NextOccurrences(weekday, startTime, 3, nowInjetado)` (3 primeiras datas futuras). Abrir **transação `BEGIN`/`COMMIT`/`ROLLBACK`** e executar `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))` (ou `pg_advisory_xact_lock(hashtext($1))` — usar uma função estável disponível no Postgres 16, ex.: `pg_advisory_xact_lock(hashtext($1))`) passando `team_id` para serializar chamadas concorrentes do mesmo racha.
  - - Dentro da tx, para cada `startsAt` alvo: procurar `game_sessions` existente com `team_id = $1` e `starts_at = $startsAt` (comparar `timestamptz` exato; para evitar diferença de precisão, arredondar/truncar para segundos `startsAt.Truncate(time.Second)`). Se existir: reutilizar e não alterar `rent_amount_cents`/`closes_at` nem duplicar. Se não existir: `INSERT INTO game_sessions (team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by) VALUES (...) RETURNING ...` com `closes_at = starts_at - 48h`, `rent_amount_cents = teams.rent_amount_cents`, `venue_name = teams.venue_name` (se `teams.venue_name` vazio, string vazia — `game_sessions.venue_name` aceita texto) e `created_by = userID` do contexto (coluna `created_by` em `002` é `uuid REFERENCES users` — verificar se aceita NULL ou é NOT NULL: usar sempre o `userID` autenticado do contexto, que existe em `users`).
  - - Nas `game_sessions` criadas (e também em existentes garantidas, para cobrir externos adicionados depois que ainda não tenham RSVP naquele jogo — garantia aditiva e segura): para cada externo ativo do racha (`SELECT id, nickname FROM team_externals WHERE team_id=$1 AND active=true`), garantir RSVP `confirmed` sem duplicar: `UPDATE` vinculando `external_participant_id` em linha existente de mesmo `lower(guest_name)` com `user_id IS NULL` e `external_participant_id IS NULL` (e se já existia RSVP confirmado do próprio externo não duplicar) + `INSERT ... ON CONFLICT DO NOTHING` quando não existir (`user_id=NULL, guest_name=nickname, external_participant_id=extID, status='confirmed', is_first_time=false`). Nunca alterar `user_id` de membro nem reverter RSVP `declined` de usuário cadastrado.
  - - Commit. Responder `200` com `{ "games": [...] }` contendo **exatamente os 3 jogos alvo (criados ou reutilizados) ordenados por `starts_at ASC`** com todos os campos de `Game` do OpenAPI (`id, teamId, startsAt, closesAt, venueName, rentAmountCents, listClosed, confirmedCount, firstTimeCount, confirmed, createdBy, createdAt`, usando `listClosed = !now.Before(closesAt)` e a lista `confirmed` já carregada pelo padrão do pacote `booking` — reutilizar o método de montagem/leitura de `Game` existente do pacote passando os IDs após commit ou dentro da tx antes do commit).
  - Rota `POST /api/teams/{teamId}/games/confirm-date` (**SOMENTE `presidente` ou `tesoureira`** — checar `role` da membership via SQL e responder `403 FORBIDDEN_ROLE` para `'membro'`):
  - - Body JSON `{ "startsAt": string RFC3339 }` (`time.Parse(time.RFC3339, ...)` ou parse flexível aceitando offset — rejeitar formato inválido com `400 VALIDATION_ERROR`). Exigir `startsAt` no futuro em relação a `now` injetado (`!startsAt.After(now)` → `400`). Normalizar com `.UTC().Truncate(time.Second)` para comparação exata. (Esta rota pode ser usada no diário, mas não precisa proibir mensal — manter genérica para datas futuras, validando membership e papel.)
  - - Em transação com `pg_advisory_xact_lock(hashtext($teamID))` (ou chave `teamID+startsAt` estável): buscar `game_sessions` com mesmo `team_id` e `starts_at` exato; se existir, reutilizar (HTTP `200` com o `Game` existente, sem alterar dados nem duplicar). Se não existir, criar com `closes_at = starts_at - 48h`, `venue_name` do body se enviado? Body só tem `startsAt` → usar `venue_name` e `rent_amount_cents` atuais do `teams` do racha, `created_by` = `userID` do contexto. Garantir também RSVPs confirmados dos externos ativos nessa data (mesma rotina aditiva acima). Commit e responder `200` com o objeto `Game` (JSON direto de `Game`, não envelope `{game}` — conforme OpenAPI FUT-19).
  - Testes: unitários com repo fake em memória (passando sem Postgres) para parser de weekday (labels completos, curtos, acentos, inválido), `ParseStartTimeHM`, `NextOccurrences` (incluindo data de hoje antes/depois do horário em `America/Bahia` — ex.: `now` = `2027-01-11 10:00 UTC` vs `2027-01-11 23:30 UTC` comparando ocorrências de segunda 20:00 America/Bahia = 23:00 UTC sem horário de verão; e `count=3` retorna 3 semanas consecutivas exatas quando só há 1 dia/semana), `ensure-next` mensal idempotente chamado 2x e com datas já existentes (sem duplicar nem reescrever aluguel customizado de jogo pré-existente), `ensure-next` diário sem nenhum INSERT, `weekday=''` → `{games:[]}`, RBAC (`confirm-date` proíbe `membro` com 403, `ensure-next` permite `membro`), cross-team. Testes SQL com `TEST_DATABASE_URL` (`t.Skip` sem banco, isolação de schema do pacote) provando chamadas concorrentes (2 goroutines) a `ensure-next` geram exatamente 3 `game_sessions` para o racha, sem duplicatas por `starts_at`, e `confirm-date` repetido retorna o mesmo `id`. Garantir que os testes existentes de `booking` (48h `LIST_CLOSED` etc.) continuam 100% verdes sem alteração de comportamento.
- **Fora de escopo:**
  - Não editar `gateway/cmd/api/main.go`, `openapi-slice1.yaml`, migrations, `team/**`, `fees/**`, `ledger/**` nem `app/**`.
  - Não criar cron/job externo nem timer em goroutine de background — geração é só sob demanda na rota.
  - Não alterar a regra de fechamento de lista 48h (`closes_at`/`LIST_CLOSED`) do RSVP existente.
  - Não remover a rota antiga `POST /games` (form manual do diário continua usando-a).
- **Arquivos permitidos:** `gateway/internal/booking/**` (somente este pacote)
- **Critérios de Aceite verificáveis:**
  - Para racha mensal com `weekday='quarta-feira'` e `startTime='20:00'` válidos, qualquer membro autenticado (`presidente`, `tesoureira` ou `membro`) chama `POST .../games/ensure-next` e recebe `200` com 3 `Game` futuros nas próximas 3 quartas 20:00 (`America/Bahia`), persistidos em `game_sessions` com `closesAt = startsAt - 48h`; chamar 2x (ou concorrentemente) resulta em **exatamente 3** `game_sessions` para essas datas, reutilizando e não sobrescrevendo datas já existentes.
  - Para racha diário (`paymentFrequency='diaria'`), `ensure-next` responde `200 { games: [] }` e **não grava nenhuma linha** em `game_sessions`; com `weekday` vazio ou `startTime` inválido em mensal, responde `200 { games: [] }` sem criar jogos.
  - `POST .../games/confirm-date` aceita `presidente`/`tesoureira`, rejeita `membro` com `403` e data passada/formato inválido com `400`, e chamadas repetidas para o mesmo `startsAt` retornam `200` com o mesmo `id` sem duplicar; jogo de outro `team_id` ou usuário sem membership recebe `403`/`404`.
  - Jogos criados/garantidos por `ensure-next` e `confirm-date` têm RSVP `confirmed` dos externos ativos em `team_externals` (visíveis na lista `confirmed`/`confirmedCount` do `Game`), sem duplicar linhas nem alterar RSVP de membro com conta; regras atuais de RSVP/48h (`booking`) continuam passando.
  - `cd gateway && gofmt -l internal/booking` vazio e `go vet ./... && go test ./...` passam sem banco e com `TEST_DATABASE_URL` quando definido.
- **Comando de teste:** `cd gateway && gofmt -l internal/booking (vazio) && go vet ./... && go test ./... (e TEST_DATABASE_URL=<postgres local> go test ./internal/booking/... -count=1 quando disponível)`
- **Depende de:** FUT-19
- **Pode rodar em paralelo com quais IDs:** FUT-24, FUT-25, FUT-27, FUT-28, FUT-29, FUT-30, FUT-31
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-26-b2-b3-booking-reservas-go.md`. Resumo: Implementar somente FUT-26 em `kimi -w fut-26-booking-ensure-next --agent go-developer` (após merge prévio de FUT-19 na `main` local). Arquivos permitidos: `gateway/internal/booking/**` (somente este pacote). Escopo central: `booking` em Go: garantia idempotente das 3 próximas datas mensais (`ensure-next`) e confirmação de data diária (`confirm-date`). Critérios de aceite e comandos de teste completos estão na seção FUT-26 acima e no arquivo de prompt.

---

## FUT-27 — Backend isolado de avulsos de jogo mensal (`game_avulsos`): criar com snapshot do valor C1, listar e baixa por presidente/tesoureira

- **ID:** `FUT-27`
- **Título:** Backend isolado de avulsos de jogo mensal (`game_avulsos`): criar com snapshot do valor C1, listar e baixa por presidente/tesoureira
- **Agente responsável:** `go-developer`
- **História:** Como integrante de um racha mensal, quero adicionar uma pessoa avulsa apenas ao próximo jogo com nome, flag de primeira vez e o valor fixo de avulso definido para o racha, para cobrar e baixar o avulso sem alterar a mensalidade dos mensalistas.
- **Contexto (2 linhas):**
  FUT-19 criou a tabela `game_avulsos` e documentou as 3 rotas de avulsos no OpenAPI. O pacote `ledger`/`charges` e `monthly_fees` NÃO devem ser tocados — o avulso tem controle financeiro próprio e isolado.
  `teams.valor_avulso_cents` (coluna de FUT-19) guarda o valor fixo padrão do avulso (em centavos, `>= 0`).
- **Escopo:**
  - Criar pacote novo isolado `gateway/internal/avulsos/` (`model.go`, `repository.go`/`repo.go`, `service.go`, `handler.go` e testes `*_test.go`), seguindo o estilo de `fees`/`tasks`: interface `Repository` para fakes unitários + implementação `pgx` com `NewPgRepository(pool)`, `NewService(repo)` com relógio `now func() time.Time` injetável (default `time.Now`) e `NewHandler`/`RegisterRoutes(mux *http.ServeMux, h *Handler)`. Não importar `ledger`, `fees`, `team`, `booking` nem `tasks` — acessar via SQL `pgx` `teams`, `game_sessions`, `memberships` e `game_avulsos` diretamente; usar apenas `auth.UserIDFromContext`.
  - Implementar exatamente as 3 rotas do OpenAPI (ler schema `GameAvulso`, `GameAvulsosResponse`, `CreateGameAvulsoRequest`, `SettleGameAvulsoResponse`):
  - - `GET /api/teams/{teamId}/games/{gameId}/avulsos` (**qualquer membro do time**): checar membership em `memberships` para `team_id` (`403` sem membership, `401` sem userID no contexto) e que `gameId` pertence a `team_id` (`SELECT ... FROM game_sessions WHERE id=$1 AND team_id=$2` → `404` caso não pertença/inexistente). Retornar `200 { "avulsos": [...] }` ordenados por `created_at ASC, id ASC` (inicializar slice vazia para serializar `[]` quando não houver, nunca `null`). Funciona para qualquer jogo válido do time (inclusive diário — devolve os registros de `game_avulsos` que houverem, normalmente `[]`), permitindo ao sorteio consultar sem erro.
  - - `POST /api/teams/{teamId}/games/{gameId}/avulsos` (**qualquer membro do time**, SOMENTE em racha `mensal`): validar membership no `team_id`; buscar `payment_frequency` e `valor_avulso_cents` de `teams` e existência do jogo `(game_id, team_id)` + `closes_at`/`starts_at` via SQL. Ordem de checagens e códigos EXATOS: jogo inexistente ou de outro `team_id` → `404` (`NOT_FOUND`); `payment_frequency != 'mensal'` → **`422` código `AVULSO_ONLY_MONTHLY`**; body inválido (`name` após trim com tamanho em runas fora de `2..80` → `400 VALIDATION_ERROR`); `listClosed` do jogo (`nowInjetado >= closes_at`) → **`409` código `LIST_CLOSED`**; duplicidade de nome no mesmo jogo (`lower(name)` único pelo índice `game_avulsos_game_lower_name_idx` — capturar SQLSTATE `23505` ou checar na transação) → **`409` código `AVULSO_EXISTS`**. Insert persiste `amount_cents` = snapshot atual de `teams.valor_avulso_cents` (mesmo que `0` — permitido `amount_cents >= 0`, exibir `R$ 0,00` quando racha tem default 0), `status='PENDING'`, `paid_at=NULL`, `paid_by=NULL`, `is_first_time` do body (default `false`), `created_by` = userID do contexto. Retorna `201` com objeto `GameAvulso`. Não impor limite de quantidade de avulsos.
  - - `POST /api/teams/{teamId}/avulsos/{avulsoId}/settle` (**`presidente` OU `tesoureira`** — diferente da mensalidade que é só tesoureira; `membro` comum → `403` código `FORBIDDEN_ROLE`; sem membership no time → `403`; cross-team alvo → `404`/`403` sem vazar): aceitar body vazio/JSON vazio sem exigir campos. Transacional: localizar avulso pelo `(id, game_id pertencente a team_id)` (join `game_avulsos ga JOIN game_sessions gs ON gs.id=ga.game_id WHERE ga.id=$1 AND gs.team_id=$2`); não encontrado → `404`. Executar `UPDATE game_avulsos SET status='PAID', paid_at=COALESCE(paid_at, $now), paid_by=$userID WHERE id=$1 AND status <> 'PAID'` (ou `COALESCE` + atualização condicional simples garantindo que chamada repetida/concorrente não sobrescreve `paid_at` original nem troca valor) e responder `200` com `{ id, gameId, amountCents, status: 'PAID', paidAt }` do registro persistido (preservando o `paidAt` da primeira baixa e `amountCents` original).
  - **Isolamento financeiro absoluto (testado):** nenhum método do pacote escreve em `monthly_fees`, `charges` ou `ledger_entries`, nem altera `teams.rent_amount_cents` ou `game_sessions.rent_amount_cents`. Criar avulso NÃO adiciona linha em `game_rsvps` (evita entrar no divisor automático de `GenerateCharges` do diário; o sorteio B4 lê `avulsos` separadamente).
  - Montagem em `gateway/cmd/api/main.go`: editar **SOMENTE** a função `domainRegistrars(pool)` e os imports do topo para instanciar `avulsos.NewHandler(avulsos.NewPgRepository(pool))` (ou construtor correspondente do pacote) e incluir `avulsos.RegisterRoutes` na lista de registrars, sem mexer em `newMux`, `newPool` ou CORS (manter `main.go` ≤ 250 linhas). Em `gateway/cmd/api/main_test.go`, adicionar SOMENTE as 3 novas rotas ao teste existente de `401` sem Bearer (e/ou teste `httptest` mínimo de montagem delas na mux real, sem alterar asserções existentes).
  - Testes: unitários com repo fake em memória (`go test` sem Postgres) cobrindo lista vazia `[]`, criação em racha mensal copiando snapshot (`valor_avulso_cents=2500` grava `2500` e depois mudança do valor do racha em fake não muda avulso já lançado), nome trim/2–80, duplicidade case-insensitive (`409 AVULSO_EXISTS`), lista fechada 48h (`409 LIST_CLOSED` usando relógio injetado 48h+1s antes vs exatamente 48h), racha diário (`422 AVULSO_ONLY_MONTHLY`), `isFirstTime` true/false persistido, `GET` permitido a membro em jogo do time e 404 com `gameId` de outro time, baixa por `presidente` e por `tesoureira` (`200`) mas negada a `membro` (`403`), baixa repetida/concorrente preserva `paidAt` original e `amountCents`, cross-team 403/404, e verificação por design do fake de que nenhuma chamada toca `monthly_fees`/`charges`/`ledger`. Testes SQL com `TEST_DATABASE_URL` (`t.Skip` ausente, com isolação de schema) provando índice único `(game_id, lower(name))`, persistência de snapshot e settle concorrente idempotente em Postgres real. `go test` offline e `go build ./...` passando.
- **Fora de escopo:**
  - Não alterar `ledger/**`, `fees/**`, `booking/**`, `team/**` (excluindo `main.go`/`main_test.go` especificados), OpenAPI, migrations `002`/`003`/`004` nem `go.mod`/`go.sum`.
  - Não editar `app/**` (frontend é FUT de frontend) nem implementar estorno/remoção de avulso.
  - Não inserir avulso em `game_rsvps` nem gerar `charges`/`monthly_fees`.
- **Arquivos permitidos:** `gateway/internal/avulsos/**` (pacote novo e seus testes); `gateway/cmd/api/main.go` (SOMENTE função `domainRegistrars` e imports necessários a ela); `gateway/cmd/api/main_test.go` (SOMENTE adicionar as novas rotas ao teste de `401` sem Bearer e/ou teste de registro delas, preservando todas as asserções existentes)
- **Critérios de Aceite verificáveis:**
  - As 3 rotas respondem `401` sem Bearer na mux real montada (`domainRegistrars`) e exigem membership do `teamId`; usuário de outro time recebe `403`/`404` em todas, inclusive passando `avulsoId`/`gameId` de outro racha.
  - `POST` avulso aceita qualquer papel de membro (`presidente`, `tesoureira`, `membro`) em racha mensal, grava `name` trimado, `is_first_time`, `amount_cents` snapshot de `teams.valor_avulso_cents` e devolve `201`; devolve `422 AVULSO_ONLY_MONTHLY` em racha diário, `409 AVULSO_EXISTS` em nome duplicado case-insensitive no jogo, `409 LIST_CLOSED` a partir de 48h do início e `400` para nome fora de 2–80 chars. Não há limite de quantidade de avulsos e nenhuma linha é criada em `game_rsvps` ou `monthly_fees`/`charges`.
  - `POST .../avulsos/{avulsoId}/settle` retorna `200` `status: 'PAID'` tanto para `presidente` quanto para `tesoureira` e `403` para `membro`; chamadas repetidas/concorrentes preservam o `paidAt` original e `amountCents`; não escreve em `ledger_entries`.
  - `GET` avulsos de jogo válido do time devolve `200` com `avulsos: []` quando vazio (nunca `null`) e dados corretos após baixa (`status: 'PAID'`); tudo conforme `openapi-slice1.yaml` congelado.
  - `cd gateway && gofmt -l internal/avulsos cmd/api` vazio e `go vet ./... && go test ./...` e `go build ./...` passam sem `TEST_DATABASE_URL` e também com Postgres quando `TEST_DATABASE_URL` está definido.
- **Comando de teste:** `cd gateway && gofmt -l internal/avulsos cmd/api (vazio) && go vet ./... && go test ./... && go build ./... (e com TEST_DATABASE_URL local quando disponível)`
- **Depende de:** FUT-19
- **Pode rodar em paralelo com quais IDs:** FUT-24, FUT-25, FUT-26, FUT-28, FUT-29, FUT-30, FUT-31
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-27-b5-avulsos-backend-go.md`. Resumo: Implementar somente FUT-27 em `kimi -w fut-27-avulsos-backend --agent go-developer` (após merge prévio de FUT-19 na `main` local). Arquivos permitidos: `gateway/internal/avulsos/**` (pacote novo e seus testes) (e demais listados em Arquivos permitidos). Escopo central: Backend isolado de avulsos de jogo mensal (`game_avulsos`): criar com snapshot do valor C1, listar e baixa por presidente/tesoureira. Critérios de aceite e comandos de teste completos estão na seção FUT-27 acima e no arquivo de prompt.

---

## FUT-28 — Componente colapsável `RachaDetail` com dados do racha, edição de quem tá com a bola e gestão de externos sem conta

- **ID:** `FUT-28`
- **Título:** Componente colapsável `RachaDetail` com dados do racha, edição de quem tá com a bola e gestão de externos sem conta
- **Agente responsável:** `frontend-angular`
- **História:** Como membra do racha, quero abrir um detalhe recolhível para consultar os dados do racha e ver quem está com a bola e, como presidente ou tesoureira, escolher quem fica com a bola; e como integrante quero cadastrar pessoas recorrentes sem conta para convidá-las ao app.
- **Contexto (2 linhas):**
  Não existia section `'Detalhe do racha'` na Home Racha após a limpeza do Lote 4. Os dados cadastrais vêm de `Team` (`TeamContext.activeTeam()`) e os membros com conta de `GET /api/teams/{teamId}/members`.
  FUT-19 já definiu no OpenAPI `Team.ballHolder` (`{ kind: 'member'|'external', id, name } | null`), `PATCH /api/teams/{teamId}/ball-holder` e `/api/teams/{teamId}/externals`. Este componente fica em subpasta isolada e será montado no pai pela FUT-34.
- **Escopo:**
  - Criar tudo dentro de `app/src/app/features/rachas/racha-detail/` (pasta nova): `racha-detail.model.ts`, `racha-detail-api.service.ts` (`@Service()` + `inject(HttpClient)` anexando Bearer via `auth.getAccessToken()` no padrão de `TeamApiService` — sem usar `any`), `invite-message.ts` (funções puras exportadas), `racha-detail.ts`, `racha-detail.html`, `racha-detail.css`, `racha-detail.spec.ts` e `invite-message.spec.ts` (ou testar funções puras no spec principal).
  - Interfaces TypeScript locais (`racha-detail.model.ts`, espelhando OpenAPI): `BallHolder { kind: 'member' | 'external'; id: string; name: string }`, `ExternalParticipant { id: string; teamId: string; nickname: string; active: boolean; createdAt: string }`, `TeamMemberOption { id: string; name: string }` (para seletor — mapear `userId` do GET `/members`), e interface local mínima para dados do racha necessários (pode usar tipo `Team` importado de `core/team/team.model` com leitura segura dos campos existentes).
  - Em `invite-message.ts`, exportar funções puras e exatas (reutilizadas depois na lista principal por FUT-34 sem duplicar template):
  - - `buildExternalInviteMessage(params: { teamName: string; inviteCode: string; baseUrl: string }): string` → retorna **exatamente** `'Olá! Você foi convidado(a) para o racha ' + teamName.trim() + ' no Futebas. Acesse ' + baseUrl.replace(/\/$/, '') + ' e entre com o código do racha: ' + inviteCode` (testar com `'Meu Racha'`, `'ABC123'`, `'http://localhost:4200/'` → string exata sem barra duplicada antes de `e entre`).
  - - `buildInviteWhatsappUrl(message: string): string` → `'https://wa.me/?text=' + encodeURIComponent(message)` (sem telefone).
  - Componente `RachaDetail` (`selector: 'app-racha-detail'`, classe `RachaDetail`, padrão 2025):
  - - Inputs/output signals: `readonly team = input.required<Team>();`, `readonly canEditBall = input<boolean>(false);` (o pai FUT-34 passará `[canEditBall]="activeRole() === 'presidente' || activeRole() === 'tesoureira'"`; este componente também confere o input antes de renderizar controles de edição), `readonly externalsChanged = output<void>();` (emitido após POST/DELETE de externo com sucesso).
  - - Estado reativo à mudança de `team().id`: carregar membros do racha e externos ativos via `racha-detail-api.service.ts` (`GET /api/teams/${teamId}/members` lendo `userId`/`name` do array `members`, e `GET /api/teams/${teamId}/externals` lendo `externals`), sem chamar HTTP quando `team().id` vazio. Reagir a troca de racha (`team().id` muda) limpando estado de edição/erro anterior e recarregando listas (pode usar `resource()` com params derivados de `team().id` ou loader explícito com guarda de corrida — sem `effect` escrevendo signal arbitrário).
  - - **Section colapsável `'Detalhe do racha'`:** wrapper `<section class="racha-detail">` com `<h2>`/botão `<button type="button" aria-expanded="..." aria-controls="racha-detail-body" (click)="toggleDetail()">Detalhe do racha</button>` começando **recolhida (`false`) por padrão**; corpo com `id="racha-detail-body"` renderizado só quando expandido (`@if (expanded()) { ... }`). Botão com `min-height: 44px` e `:focus-visible`.
  - - Quando expandido, exibir lista/descrição (`<dl>` ou `<ul>` semântico com labels) com os dados cadastrais de `team()`: Nome (`name`), Tipo (`kind === 'racha_ancora' ? 'Racha âncora' : 'Coletivo'` — função pura testada), Periodicidade (`paymentFrequency === 'mensal' ? 'Mensal' : 'Por pelada (diária)'`), Dia da semana (`weekday` formatado legível — capitalizar primeira letra ou `'A definir'` quando vazio), Horário (`startTime`), Quadra/local (`venueName`), Aluguel/valor mensal ou por jogo em BRL via `Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })` a partir de `rentAmountCents / 100`, e Dia de vencimento (`paymentDueDay`) **somente quando mensal e `paymentDueDay` não-nulo**.
  - - Bloco **'Quem tá com a bola'**: mostra sempre o nome atual a partir de `team().ballHolder?.name` ou texto `'Ninguém definido'` quando `null` (ler com helper tipado local que aceite `Team` com `ballHolder` opcional/novo sem `any`). Quando `canEditBall()` for `true`: select com label associada `<label>` e `[formField]` (Signal Forms — sem `name`/`maxlength` no HTML), com opção vazia `'Ninguém definido'`, opções de **membros com conta** (`value` codificado sem ambiguidade, ex.: `'member:' + userId` ou campos separados `kind`+`id` no model do form) e **externos ativos** (`'external:' + externalId`, exibindo `nickname` + `' (sem conta)'`), além de botão `'Salvar bola'` (ou salvar ao clicar no botão após escolher). Ao submeter, chama `PATCH /api/teams/${teamId}/ball-holder` com body `{ userId: id, externalId: null }` para member, `{ userId: null, externalId: id }` para external, ou `{ userId: null, externalId: null }` para limpar. Aguardar `200`, atualizar exibição do nome atual com a resposta do servidor (ou recarregar `team` via serviço local e exibir nome salvo — melhor: atualizar signal local de override do nome do portador com `ballHolder` retornado pelo PATCH, limpando override quando `team()` muda, para refletir imediatamente sem mutar input pai), mostrar feedback `'Responsável pela bola atualizado'` em `role="status"` e emitir/recarregar conforme necessário. Bloquear duplo submit enquanto salva. Erro (`403`/`500`/rede) mostra `<p role="alert">` e mantém nome anterior confirmado. Quando `canEditBall()` false (`membro`), NÃO renderizar select nem botão salvar — só leitura do nome.
  - - Subseção **'Pessoas sem conta no app'** dentro do corpo expandido: lista os externos ativos carregados (`nickname` e botão `'Remover'` com `aria-label="Remover " + nickname` acessível — permitida a **qualquer membro**, independente de `canEditBall()`!), botão de convite com ícone **`LucideUserPlus`** ao lado de cada apelido (`aria-label="Convidar " + nickname + " para o Futebas"`, `title="Convidar para o Futebas"`, `min-width`/`min-height` 44px, chama `window.open(buildInviteWhatsappUrl(msg), '_blank', 'noopener')` com mensagem exata acima usando `team().name`, `team().inviteCode` e `globalThis.location?.origin || ''` — nunca telefone na URL), e form Signal Forms para adicionar novo externo: input `nickname` label `'Nome ou apelido da pessoa sem conta'` com validação `required` + trim `minLength(2)`/`maxLength(80)` (validar tamanho do `.trim()` no schema/submit — não deixar só espaços passar), botão `'Adicionar pessoa sem conta'` (`type="submit"`) que chama `POST .../externals` `{ nickname: trimmed }`, limpa form após `201`, recarrega lista de externos e **emite `externalsChanged`**; remover chama `DELETE .../externals/${externalId}`, aguarda `204` e recarrega + emite `externalsChanged`. Duplo clique bloqueado durante submit/remoção; `409 EXTERNAL_EXISTS` e demais erros exibem mensagem em `<p role="alert">` mantendo lista real do servidor.
  - - Estilos CSS encapsulados limpos, sem depender de classes globais de outra feature, responsivo a 375px sem overflow.
  - Testes Vitest (`racha-detail.spec.ts`) com `provideHttpClientTesting`, mock de `TeamContext` não necessário se componente usa só inputs (preferir NÃO injetar `TeamContext` — receber tudo via `input()` para componente 100% isolado e fácil de testar!). Cobrir: começa recolhido sem corpo no DOM (`aria-expanded=false`); clicar expande e mostra dados e bola (`ballHolder` nome ou `'Ninguém definido'`); com `canEditBall=false` não há select/botão salvar bola; com `true` salvar member envia `{ userId, externalId: null }`, salvar external envia `{ userId: null, externalId }` e limpar envia ambos null, exibindo nome retornado do servidor; qualquer papel (inclusive `canEditBall=false`) consegue adicionar externo válido (`POST` com apelido trimado) emitindo `externalsChanged` e recarregando lista, e remover emite `externalsChanged`; `409` exibe `role="alert"`; botão `LucideUserPlus` ao lado do apelido chama `window.open` com `https://wa.me/?text=...` contendo `inviteCode` e `origin`, sem telefone; dados mensais exibem vencimento e diários não.
- **Fora de escopo:**
  - Não editar `rachas.ts`, `rachas.html`, `rachas.css`, `rachas.spec.ts`, `summary/**`, `core/team/**` nem qualquer arquivo fora de `racha-detail/` (o componente é montado no pai pela FUT-34).
  - Não criar histórico de quem ficou com a bola nem permitir seleção de pessoa de outro racha.
  - Não incluir telefone em nenhum input, model, link ou texto.
- **Arquivos permitidos:** `app/src/app/features/rachas/racha-detail/**` (somente esta pasta nova)
- **Critérios de Aceite verificáveis:**
  - `RachaDetail` existe em `racha-detail/` com `selector: 'app-racha-detail'`, começa recolhido (`aria-expanded="false"`), expande/colapsa acessivelmente e mostra os dados cadastrais (vencimento só no mensal) e `'Quem tá com a bola'` (`name` atual ou `'Ninguém definido'`).
  - Select de bola só aparece quando `canEditBall()` true e oferece membros com conta + externos ativos + limpar; PATCH envia o par (`userId` XOR `externalId`, ambos null para limpar) correto, atualiza a exibição a partir da resposta do servidor e trata erro em `role="alert"` sem falsificar valor. Membro comum só vê leitura.
  - Subseção de externos permite a qualquer papel adicionar apelido (2–80 após trim) e remover; sucesso emite `externalsChanged` e recarrega externos do servidor; erro 409/500 mostra `role="alert"`. Ícone `LucideUserPlus` ao lado de cada apelido abre `wa.me/?text=` sem telefone com mensagem exata de convite contendo `inviteCode` e URL base.
  - Sem HTTP quando inputs inválidos/ausentes, sem `any`/`ngModel`/`name` manual com `[formField]`, botões ≥44px, labels associados e `:focus-visible`.
  - `cd app && npm run test:run` e `cd app && npm run build` passam 100% sem editar arquivos fora de `racha-detail/**`.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** FUT-19
- **Pode rodar em paralelo com quais IDs:** FUT-24, FUT-25, FUT-26, FUT-27, FUT-29, FUT-30, FUT-31
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-28-a2-racha-detail-bola-e-externos-ui.md`. Resumo: Implementar somente FUT-28 em `kimi -w fut-28-racha-detail-ui --agent frontend-angular` (após merge prévio de FUT-19 na `main` local). Arquivos permitidos: `app/src/app/features/rachas/racha-detail/**` (somente esta pasta nova). Escopo central: Componente colapsável `RachaDetail` com dados do racha, edição de quem tá com a bola e gestão de externos sem conta. Critérios de aceite e comandos de teste completos estão na seção FUT-28 acima e no arquivo de prompt.

---

## FUT-29 — Componente modal de pagamento por tarefa e serviço HTTP tipado (`PaymentTasksApiService`)

- **ID:** `FUT-29`
- **Título:** Componente modal de pagamento por tarefa e serviço HTTP tipado (`PaymentTasksApiService`)
- **Agente responsável:** `frontend-angular`
- **História:** Como presidente ou tesoureira, quero escolher uma tarefa de uma lista fixa (ou Outros com observação) para registrar que ela quitou a cota de um membro, podendo desfazer depois, sem que isso mexa no dinheiro da quadra.
- **Contexto (2 linhas):**
  O backend das rotas `/api/teams/{teamId}/payment-tasks` será implementado em FUT-32 seguindo o contrato OpenAPI já congelado em FUT-19. A integração na lista da Home Racha será feita por FUT-35.
  Esta história entrega o modal isolado e o service tipado com assinaturas fixas para o pai importar sem precisar editar esta pasta.
- **Escopo:**
  - Criar tudo em `app/src/app/features/rachas/task-payment/` (pasta nova): `task-payment.model.ts`, `payment-tasks-api.service.ts`, `task-payment-modal.ts`, `task-payment-modal.html`, `task-payment-modal.css` e `task-payment-modal.spec.ts` (e `payment-tasks-api.service.spec.ts` se preferir testar service separadamente, também dentro desta pasta).
  - Em `task-payment.model.ts`, exportar EXATAMENTE estes tipos e constante (contrato público consumido por FUT-35):
  - - `export type PaymentTaskKey = 'lavar_coletes' | 'costurar_coletes' | 'levar_bola' | 'sumula_caixa' | 'outros';`
  - - `export type PaymentTaskTargetType = 'member' | 'external';`
  - - `export interface PaymentTaskItem { id: string; targetType: PaymentTaskTargetType; targetId: string; targetName: string; taskKey: PaymentTaskKey; taskLabel: string; note: string; confirmedBy: string; createdAt: string; }`
  - - `export interface PaymentTasksListResponse { items: PaymentTaskItem[]; }`
  - - `export interface CreatePaymentTaskInput { month?: string; gameId?: string; targetType: PaymentTaskTargetType; targetId: string; taskKey: PaymentTaskKey; note?: string; }`
  - - `export interface PaymentTaskOption { key: PaymentTaskKey; label: string; }` e `export const PAYMENT_TASK_OPTIONS: readonly PaymentTaskOption[]` **nesta ordem exata**: `[{ key: 'lavar_coletes', label: 'Lavar coletes' }, { key: 'costurar_coletes', label: 'Costurar / remendar coletes' }, { key: 'levar_bola', label: 'Levar a bola' }, { key: 'sumula_caixa', label: 'Fazer a lista / súmula ou levar o caixa' }, { key: 'outros', label: 'Outros' }]` (`'Outros'` sempre último). Exportar também helper puro `paymentTaskLabel(key: PaymentTaskKey): string` que retorna o label exato da tabela.
  - Em `payment-tasks-api.service.ts`: `@Service()` (importado de `@angular/core`, conforme padrão do projeto — verificar `@Service` em `core/team/team-api.service.ts` e replicar) + `inject(HttpClient)` + `inject(AuthService)` para Bearer via `auth.getAccessToken()` (igual `RachaSummaryApiService`). Assinaturas públicas EXATAS:
  - - `list(teamId: string, period: { month: string } | { gameId: string }): Observable<PaymentTaskItem[]>` → `GET /api/teams/${teamId}/payment-tasks` passando query param `month` quando `month` no period, senão `gameId` (exatamente um — usar `HttpParams` ou `params` objeto), retornando `res.items ?? []` (sem `any` — tipar resposta `PaymentTasksListResponse`).
  - - `create(teamId: string, input: CreatePaymentTaskInput): Observable<PaymentTaskItem>` → `POST /api/teams/${teamId}/payment-tasks` com body contendo apenas campos válidos (`month` só se definido, `gameId` só se definido, `targetType`, `targetId`, `taskKey`, e `note` sempre enviado como string com `.trim()` — para tarefas fixas pode enviar `note: trimmedNote` incluindo `''` quando vazia).
  - - `remove(teamId: string, paymentTaskId: string): Observable<void>` → `DELETE /api/teams/${teamId}/payment-tasks/${paymentTaskId}` (espera `204`).
  - Componente modal `TaskPaymentModal` (`selector: 'app-task-payment-modal'`, classe `TaskPaymentModal`):
  - - Inputs/outputs signals: `readonly open = input<boolean>(false);` (controla exibição do diálogo — quando `false`, renderiza nada no DOM, ou usar `@if (open())` dentro do template); `readonly memberName = input.required<string>();` (título contextual `'Pagamento por tarefa — ' + memberName()`); `readonly targetType = input.required<PaymentTaskTargetType>();`; `readonly targetId = input.required<string>();`; `readonly month = input<string | null>(null);` e `readonly gameId = input<string | null>(null);` (exatamente um dos dois não-nulo quando aberto — o pai garante; se ambos nulos ao tentar salvar, mostrar erro e não enviar HTTP); `readonly saving = input<boolean>(false)` NÃO é necessário se o próprio modal chama o service — **escolher fluxo simples self-contained: o modal injeta `TeamContext` e `PaymentTasksApiService` (ou recebe `teamId = input.required<string>()` via input para não acoplar ao `TeamContext` — preferir `teamId = input.required<string>()` para componente puro/testável sem mock de TeamContext!)** e executa o `create` diretamente.
  - - Ajuste de inputs finais para o modal self-contained: `open = input<boolean>(false)`, `teamId = input.required<string>()`, `memberName = input.required<string>()`, `targetType = input.required<PaymentTaskTargetType>()`, `targetId = input.required<string>()`, `month = input<string | null>(null)`, `gameId = input<string | null>(null)`. Outputs: `saved = output<PaymentTaskItem>()`, `closed = output<void>()` (emitidos para o pai recarregar `list` ou fechar).
  - - Model Signal Forms (`signal` com `{ taskKey: '' as string, note: '' }` ou tipado com `taskKey: PaymentTaskKey | ''`): validação no schema `form(model, (path) => { ... })` — para `taskKey`: `required` (mensagem `'Selecione a tarefa.'`); para `note`: validação customizada cross-field dependente de `model().taskKey` (usar `validate(path.note, ({ value, field }) => ...)` conforme API do Signal Forms do Angular 22.3 instalado — verificar assinatura exata em specs/forms existentes do projeto ou `@angular/forms/signals` types; garantir reatividade a `taskKey`: lendo `model().taskKey` dentro do `validate` ou validando cross-field em `validate` da raiz conforme padrão usado em `create-racha-form` com cross-field). Regra: quando `taskKey === 'outros'`, `note.trim()` deve ter entre 3 e 200 chars; para outras `taskKey` válidas, `note.trim()` opcional com máximo 200 chars. **Nunca** usar `name`/`maxlength`/`maxLength` no HTML com `[formField]`.
  - - Template acessível: `@if (open())` → overlay/container com `role="dialog"`, `aria-modal="true"`, `aria-labelledby` apontando para `<h2>` `'Pagamento por tarefa'`, texto `'Membro: {{ memberName() }}'`, botão fechar `type="button"` `'Fechar'` (`aria-label="Fechar modal"`, chama `closed` e não salva — bloqueado enquanto `submitting()` true). `<form (submit)="onSubmit($event)">` contendo `<label for="task-payment-key">Tarefa</label>` + `<select id="task-payment-key" [formField]="form.taskKey">` com `<option value="">Selecione a tarefa</option>` (default — **'Outros' NÃO vem pré-selecionado**) e `@for (opt of taskOptions; track opt.key) { <option [value]="opt.key">{{ opt.label }}</option> }`; bloco da observação sempre visível com `<label for="task-payment-note">Observação {{ taskKey() === 'outros' ? '(obrigatória)' : '(opcional)' }}</label>` e `<textarea id="task-payment-note" [formField]="form.note"></textarea>`; mensagens `<p class="field-error">` apenas quando campo inválido e touched (ou tentativa de submit com `submitting`/`submit` marcando touched — usar `@angular/forms/signals` `submit(form, { action: ... })` conforme padrão do projeto, que já trata marcação e bloqueio por `invalid`). Texto informativo discreto e verdadeiro: `'Confirmação feita por presidente ou tesoureira. Não altera o saldo da quadra nem recalcula cotas.'`
  - - Ao submeter válido: chamar `api.create(teamId(), { targetType: targetId ... })` (passando `month` OU `gameId` recebidos via input e `note: value.note.trim()`). Enquanto em voo, signal `submitting` impede segundo clique e desabilita botão `'Confirmar tarefa'` (`[disabled]`). Em sucesso (`200` com `PaymentTaskItem`): emitir `saved(item)` e `closed()` (ou apenas `saved(item)` e deixar o pai fechar — **fixar: emitir `saved(item)` E o pai também pode fechar; para autonomia do modal, emitir `saved(item)` e deixar `open` sob controle do pai sem auto-fechar internamente, e em testes assertar `saved` emitido com item retornado; pai FUT-35 fechará e recarregará no `(saved)`** — documentar no comentário do componente/prompt e testar que emite `saved` com o item). Em erro (`400`/`403`/`422`/rede): exibir `<p role="alert">` com mensagem curta (`err.error.error.message` extraído com type guard seguro sem `any`, ou fallback `'Não foi possível registrar a tarefa. Tente novamente.'`) e NÃO emitir `saved`.
  - Testes Vitest cobrindo: `PAYMENT_TASK_OPTIONS` tem exatamente os 5 itens na ordem e labels exatos, `'Outros'` último; select inicia `''` e bloqueia submit sem POST; `'outros'` com `note` `''` ou `'ab'` (2 chars) bloqueia sem POST e exibe erro; `'outros'` com `'lavar chuteiras'` (≥3 chars após trim) libera e envia POST com `note` trimado e `month` correto; tarefa fixa `'lavar_coletes'` sem nota libera e envia `note: ''`; modo `gameId` envia `gameId` e não `month`; bloqueia duplo submit (1 POST só mesmo com 2 cliques antes do flush); emite `saved` com resposta `200`; erro `403`/`500` mostra `role="alert"` e não emite `saved`; botão fechar emite `closed` sem HTTP; labels associados e `httpMock.verify()` limpo. Testar service HTTP via `HttpTestingController` (URLs e métodos exatos).
- **Fora de escopo:**
  - Não editar `rachas.ts`/`rachas.html`/`summary/**` nem qualquer arquivo fora de `task-payment/`.
  - Não chamar `monthly-fees/settle`, `charges` ou `ledger` (essa quitação é separada e não muda saldo — feito por integração na FUT-35).
  - Não criar fluxo de auto-oferta de tarefa pelo membro (apenas gestão confirma).
- **Arquivos permitidos:** `app/src/app/features/rachas/task-payment/**` (somente esta pasta nova)
- **Critérios de Aceite verificáveis:**
  - `task-payment.model.ts` exporta exatamente `PAYMENT_TASK_OPTIONS` (4 tarefas fixas na ordem definida + `'Outros'` por último, labels exatos) e os tipos `PaymentTaskKey`, `PaymentTaskTargetType`, `PaymentTaskItem`, `CreatePaymentTaskInput`; `PaymentTasksApiService` expõe `list(teamId, period)`, `create(teamId, input)` e `remove(teamId, paymentTaskId)` com as URLs/códigos HTTP corretos.
  - Modal começa com tarefa não selecionada (`''`) e bloqueia submit sem HTTP; `'Outros'` exige `note.trim()` com 3–200 chars enquanto as tarefas fixas aceitam nota vazia (máx. 200); campo usa Signal Forms `[formField]` sem `name`/`maxlength` no HTML.
  - Submit válido envia exatamente 1 POST (duplo clique bloqueado) para `/api/teams/{teamId}/payment-tasks` com período (`month` XOR `gameId`), `targetType`, `targetId`, `taskKey` e `note` trimada, emite `saved` com o item retornado pelo servidor e não emite em erro (exibindo `<p role="alert">`). Botão fechar emite `closed` sem requisição.
  - Testes do service provam `GET` com query `month` ou `gameId` (nunca ambos), `POST` e `DELETE` nas URLs corretas com Bearer e sem `any`.
  - `cd app && npm run test:run` e `cd app && npm run build` passam 100%, sem editar nada fora de `task-payment/**`.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** FUT-19
- **Pode rodar em paralelo com quais IDs:** FUT-24, FUT-25, FUT-26, FUT-27, FUT-28, FUT-30, FUT-31
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-29-a4-modal-pagamento-por-tarefa.md`. Resumo: Implementar somente FUT-29 em `kimi -w fut-29-task-payment-modal --agent frontend-angular` (após merge prévio de FUT-19 na `main` local). Arquivos permitidos: `app/src/app/features/rachas/task-payment/**` (somente esta pasta nova). Escopo central: Componente modal de pagamento por tarefa e serviço HTTP tipado (`PaymentTasksApiService`). Critérios de aceite e comandos de teste completos estão na seção FUT-29 acima e no arquivo de prompt.

---

## FUT-30 — Componente `ProximosJogos` com 2 próximos cards, engatilhamento mensal idempotente, projeção/confirmação diária e presença só no próximo

- **ID:** `FUT-30`
- **Título:** Componente `ProximosJogos` com 2 próximos cards, engatilhamento mensal idempotente, projeção/confirmação diária e presença só no próximo
- **Agente responsável:** `frontend-angular`
- **História:** Como pessoa do racha, quero abrir a guia Jogos e ver os próximos jogos agendados automaticamente no dia e horário do racha, com botão de presença liberado apenas no próximo jogo, para organizar minha semana sem criar jogos manualmente.
- **Contexto (2 linhas):**
  Esta subpasta é nova e isolada (`features/jogo/proximos-jogos/`); FUT-36 montará `<app-proximos-jogos>` na guia Jogos substituindo o card único antigo.
  Contrato OpenAPI de FUT-19: `POST /api/teams/{teamId}/games/ensure-next` (mensal garante 3 no banco e devolve `{ games: Game[] }` com os 3 próximos; diário devolve `{ games: [] }` sem persistir) e `POST .../games/confirm-date` (`presidente|tesoureira`, body `{ startsAt }`, `200` `Game`). Jogos existentes são lidos de `GET /api/teams/{teamId}/games?upcoming=true` (`{ games: Game[] }`).
- **Escopo:**
  - Criar tudo em `app/src/app/features/jogo/proximos-jogos/`: `proximos-jogos.model.ts`, `jogos-schedule.ts` (funções puras de agenda/datas — testáveis offline), `proximos-jogos-api.service.ts`, `proximos-jogos.ts`, `proximos-jogos.html`, `proximos-jogos.css`, `jogos-schedule.spec.ts` e `proximos-jogos.spec.ts`.
  - Modelos locais tipados sem `any` (`proximos-jogos.model.ts`): interface local `NextGameInfo { id: string; startsAt: string; closesAt: string; venueName: string; rentAmountCents: number; listClosed: boolean; confirmedCount: number }` exportada (para pai FUT-36 receber `output` tipado), `GameView` alinhado ao schema `Game` do OpenAPI (com `confirmed: Array<{ rsvpId: string; name: string; isFirstTime: boolean; userId?: string | null }>` e campos necessários), e `CardItem` interno representando jogo persistido ou projeção.
  - Em `jogos-schedule.ts`, funções puras exportadas (sem `any`, testadas com datas fixas):
  - - `parseWeekdayLabel(s: string): number | null` — mapeia para índice JS `Date.getDay()` (domingo=0, segunda=1, ..., sábado=6) labels `'segunda-feira'`..`'domingo'` (com ou sem acento em sábado) e curtos `'segunda'`..`'domingo'` case-insensitive com trim; retorna `null` para vazio/desconhecido.
  - - `parseStartTimeMinutes(s: string): number | null` — aceita `HH:MM` (ou `HH:MM:SS`), valida hora `0..23` e minuto `0..59`, devolve minutos desde meia-noite ou `null`.
  - - `nextProjectedDates(weekday: string, startTime: string, count: number, now: Date = new Date()): Date[]` — usa componentes locais do `Date` (`getFullYear`, `getMonth`, `getDate`, construtor `new Date(y, m, d, h, min, 0, 0)` — local browser/fuso local, sem parse `new Date('YYYY-MM-DD')` UTC) para devolver exatamente `count` próximas ocorrências **estritamente futuras** (`date.getTime() > now.getTime()` — incluindo hoje mais tarde se `date > now` e 0 hoje se horário já passou). Se weekday/startTime inválidos, retorna `[]` (nunca inventa datas).
  - - `buildDailyCards(upcomingGames: GameView[], weekday: string, startTime: string, now: Date = new Date()): DailyCardModel[]` — devolve **até 2** cards. Regra determinística e testada em unit test: (1) gerar as próximas 2 ocorrências previstas por `nextProjectedDates(weekday, startTime, 2, now)`; (2) montar candidatos = `upcomingGames` persistidos (cada um marcado `isPersisted: true` com `gameId` e dados do `Game`) + projeções que NÃO tenham um `upcomingGame` correspondente no mesmo minuto (`Math.abs(new Date(g.startsAt).getTime() - proj.getTime()) < 60_000`) marcadas `isPersisted: false` e `startsAt: proj.toISOString()`; (3) ordenar por `startsAt` crescente e devolver `slice(0, 2)`. Assim projetos diários futuros aparecem antes de persistir e jogos persistidos manualmente também entram na ordenação cronológica.
  - Service `proximos-jogos-api.service.ts` (`@Service()` + `inject(HttpClient)` + Bearer via `auth.getAccessToken()`):
  - - `ensureNext(teamId: string): Observable<{ games: GameView[] }>` → `POST /api/teams/${teamId}/games/ensure-next` com body `{}` e Bearer.
  - - `listUpcoming(teamId: string): Observable<GameView[]>` → `GET /api/teams/${teamId}/games?upcoming=true` devolvendo `res.games` (usado no diário para mesclar persistidos com projeções e também opcionalmente para recarregar).
  - - `confirmDate(teamId: string, startsAtIso: string): Observable<GameView>` → `POST /api/teams/${teamId}/games/confirm-date` body `{ startsAt: startsAtIso }` (`200` `GameView`).
  - - `sendRsvp(teamId: string, gameId: string, status: 'confirmed' | 'declined'): Observable<unknown>` → `POST /api/teams/${teamId}/games/${gameId}/rsvp` body `{ status }` (sem `guestName`).
  - Componente `ProximosJogos` (`selector: 'app-proximos-jogos'`, classe `ProximosJogos`):
  - - Injeta `TeamContext` (`readonly teamContext = inject(TeamContext)` — expor protected/public para template seguindo padrão do projeto). Inputs nenhum obrigatório. Output `readonly nextGameChange = output<NextGameInfo | null>();` — emite o **primeiro card persistido** (`cards()[0]` quando `isPersisted` e com `gameId`, senão `null`; **em diário com primeiro card projetado ainda não persistido, emitir `null`? Cuidado: B5/B4 precisam do próximo jogo persistido. Se 1º card é projeção não persistida e 2º é persistido, qual é 'o próximo jogo'? Regra: `nextGameChange` emite o `Game` persistido mais próximo entre os exibidos (`persistedCards[0] ?? null`) OU apenas o 1º se persistido — para B4/B5 na linha do próximo jogo, usar o jogo persistido mais próximo `persistedCards[0] ?? null` é o mais útil e evita null prematuro, e presença 'Vou comparecer' continua permitida APENAS no `index === 0` persistido.** Fixar e documentar: emissão = primeiro item persistido da lista ordenada (`cards().find(c => c.isPersisted)`) mapeado para `NextGameInfo` ou `null`, emitido de forma controlada sem loop (após cada carga concluída, chamando método privado `emitNext()` que compara último ID emitido antes de emitir para não disparar `output` repetidamente à toa). Evitar `effect()` escrevendo signals se possível: emitir explicitamente ao final de cada `reload()` bem-sucedido.
  - - Carregamento ao iniciar e quando `teamContext.activeTeamId()` mudar (usar `linkedSignal` ou `resource()` com params derivados de `activeTeamId()`/`activeTeam()` — preferir método explícito `reload()` chamado na criação reativa segura; se usar `resource`, testar corretamente com `fixture.whenStable()` e evitar loop de requests infinito em testes. Recomendado **loader explícito assíncrono** `reload()` com contador de requisição `requestSeq` guardando corrida e `resource` opcional — método explícito dispara GET/POST somente 1x por montagem/troca de racha, fácil de assertar `httpMock.expectOne` sem cascata).
  - - Lógica do `reload()`:
  - - Se `!teamContext.activeTeamId()`: limpar cards, emitir `nextGameChange(null)` e renderizar estado vazio pedindo selecionar/criar racha (sem HTTP).
  - - Se `paymentFrequency === 'mensal'`: chamar `api.ensureNext(teamId)` (1 chamada por `reload` — o próprio endpoint garante 3 idempotentemente e devolve até 3 `Game` completos); exibir `cards = (res.games ?? []).slice(0, 2)` marcados `isPersisted=true`. (Para confirmar que tem `confirmed` etc., `Game` de `ensure-next` já traz tudo.) Não chamar `GET /games` adicional neste modo para manter previsível.
  - - Se diário (`paymentFrequency !== 'mensal'`): chamar `api.listUpcoming(teamId)` (GET `/games?upcoming=true`), calcular cards com `buildDailyCards(games, activeTeam.weekday, activeTeam.startTime, new Date())` (limitados a 2).
  - - Atualizar signal `loading` (`role="status"` `'Carregando próximos jogos...'`), `loadError` (`<p role="alert">` + botão `'Tentar novamente'` que chama `reload()`), e chamar `emitNext()` após cada atualização. Garantir cancelamento/ignorar resposta antiga ao trocar racha rápido (`requestSeq` incremental).
  - - Renderização da section `'Próximos jogos'` (`<section aria-labelledby="proximos-jogos-title">` com `<h2 id="proximos-jogos-title">Próximos jogos</h2>`): `@for (card of cards(); track trackKey(card); let i = $index)` renderizando `<article class="panel game-card">` com data/hora formatada PT-BR (`Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeStyle: 'short' })` — sem shift de timezone), local `venueName` e contagem (`confirmedCount` quando persistido; `'Previsão'` quando projetado), e:
  - - Card **projetado não persistido (`!card.isPersisted`)**: badge/texto `'A confirmar pela gestão'`; botão `'Confirmar data'` (`type="button"`, `min-height` 44px) renderizado **somente se `canManage`** (`computed` = `activeRole()` `'presidente'` ou `'tesoureira'`), chama `confirmDate` com `startsAt` ISO da projeção, bloqueia duplo clique (`submittingId`), e após `200` executa `reload()` real do servidor. Para `membro`, não mostrar botão — só o badge `'A confirmar pela gestão'`. **Nenhum botão de presença em card não persistido.**
  - - Card **persistido**:
  - - Se `i !== 0` (segundo card exibido — ou não for o próximo jogo da linha): NÃO renderizar `'Vou comparecer'` nem botões de confirmação de presença (apenas info/data/local/contagem e, se `listClosed`, badge `'Lista fechada'`). **Nota de precisão do índice de presença:** `'próximo jogo'` para presença = o primeiro card exibido **quando persistido** (`index === 0` na lista de cards); no diário, se `cards[0]` é projeção não persistida, cards projetados não têm presença e o 1º persistido exibido tem? Para seguir estritamente `'confirmação disponível apenas no próximo racha/jogo'`, permitir presença somente quando `index === 0 && card.isPersisted` — assim se o 1º card é projeção não persistida, a presença aparece assim que a gestão confirmar/persistir o próximo jogo. Fixar essa regra literal (`index === 0 && isPersisted`) e testar.
  - - No card `index === 0 && isPersisted`: botão primário **`Vou comparecer`** com ícone **`LucideCalendarCheck`** importado literalmente (`<svg lucideCalendarCheck [size]="18" aria-hidden="true"></svg>`), `type="button"`, `[disabled]="currentListClosed(card) || submittingId() !== null"`. Quando `listClosed` true (ou `!nowBefore(closesAt)` local), desabilitado e texto explicativo de lista fechada 48h antes visível. Clicar chama `sendRsvp(teamId, gameId, 'confirmed')` e, após sucesso do POST, recarrega do servidor (`reload()`) antes de refletir — sem otimismo falso. Ao lado (ou logo abaixo) botão secundário **`Não vou`** (`type="button"`) para quem quer marcar/recusar (disponível mesmo com `listClosed`, conforme regra do backend: desabilitado apenas por `submittingId()`): chama `sendRsvp(..., 'declined')` + `reload()`. Indicador de presença própria: verificar na lista `confirmed` do `Game` se algum item tem `userId === auth.user()?.id` (injetar `AuthService` só leitura de `user()` ou checar via `confirmed` — verificar campo `user()` público em `auth.service.ts` antes; se indisponível, exibir contagem e estado via RSVP reload sem inventar campo) e quando estiver confirmado mostrar texto/badge `'Presença confirmada'` (sem esconder a opção `'Não vou'` para desfazer).
  - - Se lista `cards()` vazia após carregar (ex.: mensal sem weekday/startTime válidos): exibir mensagem curta orientando que o racha precisa de dia da semana e horário definidos (ex.: `'Não foi possível prever os próximos jogos. Verifique dia da semana e horário do racha.'`), sem quebrar e com `nextGameChange(null)`.
  - Testes Vitest com `provideHttpClientTesting` e `TeamContext`/`AuthService` fornecidos ou mockados conforme padrão dos specs de `jogo` (`TeamContext` real carregado ou mock com signals — usar mock simples tipado de `TeamContext` com `activeTeamId`, `activeTeam`, `activeRole` signals readonly para testes rápidos sem cascata HTTP de teams): cobrir funções puras de projeção (2 ocorrências no weekday/horário corretos, inválido → `[]`), mensal chama 1x `POST ensure-next` e mostra só 2 cards (resposta com 3 itens), `Vou comparecer` com `CalendarCheck` aparece só no card 1 (card 2 sem botão de presença) e POST RSVP + GET/ensure reload só reflete após reload, `listClosed` desabilita `'Vou comparecer'` mas `'Não vou'` fica habilitado; diário mostra 2 projetados sem persistir e sem `'Vou comparecer'` enquanto não persistidos, membro não vê `'Confirmar data'`, presidente/tesoureira veem `'Confirmar data'` → POST `confirm-date` + reload e só então libera presença; troca de racha recarrega e não exibe dados antigos; erro HTTP mostra `role="alert"` e retry funciona; emite `nextGameChange` com próximo persistido ou `null`.
- **Fora de escopo:**
  - Não editar `jogo.ts`, `jogo.html`, `jogo.css` nem specs existentes da raiz de `features/jogo` (só criar dentro de `features/jogo/proximos-jogos/**`); não editar `app.ts`/`app.html`.
  - Não implementar sorteio de times (FUT-31) nem adicionar avulso (FUT-27/integração FUT-36) dentro deste componente.
  - Não criar formulário manual de criar jogo aqui nem alterar corte 48h no frontend.
- **Arquivos permitidos:** `app/src/app/features/jogo/proximos-jogos/**` (somente esta pasta nova)
- **Critérios de Aceite verificáveis:**
  - Mensal: ao montar com `activeTeamId` válido, chama `POST /api/teams/{id}/games/ensure-next` (qualquer papel, sem exigir gestão) e exibe exatamente no máximo 2 cards dos jogos retornados; só o 1º card persistido tem `'Vou comparecer'` (com `LucideCalendarCheck`) e `'Não vou'`, desabilitando `'Vou comparecer'` quando `listClosed` e mantendo `'Não vou'` habilitado.
  - Presença não é otimista falsa: clicar `'Vou comparecer'` envia `POST .../rsvp` `{ status: 'confirmed' }` e só atualiza estado após recarregar os jogos do servidor; `'Não vou'` envia `declined`; erros exibem `<p role="alert">` e botão de recarga/retry.
  - Diário: não chama `ensure-next` para persistir — lista `GET .../games?upcoming=true` e mostra até 2 cards (projeções + persistidos ordenados); card projetado mostra `'A confirmar pela gestão'` e só mostra `'Confirmar data'` para `presidente`/`tesoureira`, que chama `POST .../confirm-date` com `startsAt` ISO e recarrega; nenhum card projetado oferece presença.
  - Output `nextGameChange` emite o próximo jogo persistido exibido (`NextGameInfo` com `id`) ou `null` quando não há jogo persistido (e `null` quando não há racha ativo, sem HTTP); funções puras de agenda passam em testes determinísticos sem bug de timezone.
  - `cd app && npm run test:run` e `cd app && npm run build` passam 100% sem editar fora de `proximos-jogos/**`, sem `any`/`ngModel`/emoji e com ícones Lucide literais e toques ≥44px.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** FUT-19
- **Pode rodar em paralelo com quais IDs:** FUT-24, FUT-25, FUT-26, FUT-27, FUT-28, FUT-29, FUT-31
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-30-b2-b3-proximos-jogos-componente.md`. Resumo: Implementar somente FUT-30 em `kimi -w fut-30-proximos-jogos-ui --agent frontend-angular` (após merge prévio de FUT-19 na `main` local). Arquivos permitidos: `app/src/app/features/jogo/proximos-jogos/**` (somente esta pasta nova). Escopo central: Componente `ProximosJogos` com 2 próximos cards, engatilhamento mensal idempotente, projeção/confirmação diária e presença só no próximo. Critérios de aceite e comandos de teste completos estão na seção FUT-30 acima e no arquivo de prompt.

---

## FUT-31 — Componente `SortearTimes` com sorteio aleatório puro em 4/5/6/7, grupo Próximo e envio WhatsApp

- **ID:** `FUT-31`
- **Título:** Componente `SortearTimes` com sorteio aleatório puro em 4/5/6/7, grupo Próximo e envio WhatsApp
- **Agente responsável:** `frontend-angular`
- **História:** Como pessoa de um racha, quero sortear na hora os confirmados e avulsos do próximo jogo em times de 4 a 7 pessoas e enviar o resultado no WhatsApp para agilizar a organização em quadra.
- **Contexto (2 linhas):**
  Não existe tabela nem endpoint de times/formações e a decisão do produto é manter o sorteio **local e efêmero no modal** (sem persistir). O resultado é enviado por texto fixo via `https://wa.me/?text=...` sem telefone.
  Os participantes são lidos de `GET /api/teams/{teamId}/games/{gameId}` (`confirmed` com `name`) + `GET /api/teams/{teamId}/games/{gameId}/avulsos` (`avulsos` com `name` — todos os avulsos entram, independente do status de pagamento).
- **Escopo:**
  - Criar tudo em `app/src/app/features/jogo/sortear-times/`: `draw-teams.ts` (funções puras e tipos exportados), `draw-teams.spec.ts`, `sortear-times-api.service.ts` (service HTTP local `@Service()` com Bearer via `AuthService.getAccessToken()`), `sortear-times.ts`, `sortear-times.html`, `sortear-times.css` e `sortear-times.spec.ts`.
  - Em `draw-teams.ts` exportar: `export type TeamSize = 4 | 5 | 6 | 7;`, `export interface DrawResult { size: TeamSize; teams: string[][]; nextGroup: string[]; participantCount: number; }`, constante `NEXT_GROUP_REMINDER = 'quem chegar primeiro joga (se atrasar, perde a vez)'` (e label visível do bloco `'Próximo'`).
  - Funções puras em `draw-teams.ts`:
  - - `shuffleNames(names: readonly string[], rng: () => number = Math.random): string[]` — copia array (`[...names]`) e aplica **Fisher–Yates** (`for (let i = arr.length - 1; i > 0; i--) { const j = Math.floor(rng() * (i + 1)); ... trocar }`) sem mutar o array de entrada; se `rng()` mockado retornar `0.99` ou valor limite, proteger com `Math.min(i, ...)` (ou clamp `Math.min(i, Math.max(0, Math.floor(rng() * (i + 1))))` para garantir índice válido).
  - - `drawTeams(participantNames: readonly string[], size: TeamSize, rng?: () => number): DrawResult` — valida `size` (`4|5|6|7` — se chamado fora disso em runtime lançar `Error` ou normalizar? Lançar `Error` em helper puro testado) e calcula `k = size`, embaralha com Fisher–Yates, `fullCount = Math.floor(n / k)`, `teams` = `fullCount` arrays de exatamente `k` nomes cada um (`slice(j*k, (j+1)*k)`), e `nextGroup = shuffled.slice(fullCount * k)` (tamanho `< k`, único grupo da sobra). Exemplos exatos a testar: `n=11,k=5` → `teams.length===2` cada 5 e `nextGroup.length===1`; `n=14,k=6` → `teams.length===2` cada 6 e `nextGroup.length===2`; `n=10,k=5` → 2 times de 5 e `nextGroup.length===0`; `n=4,k=5` → `teams.length===0` e `nextGroup.length===4` (todos em Próximo). Não duplicar nem perder nomes: concatenar `teams.flat()` + `nextGroup` contém exatamente os mesmos nomes da entrada.
  - - `formatGameDateTimeBr(iso: string): string` — `dd/MM HH:mm` via `Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })` formatado limpo sem `,` extraído por `.formatToParts` (montar `dd/MM HH:mm` explícito a partir das partes `day`, `month`, `hour`, `minute` para garantir formato estável sem vírgula: ex. `'12/01 20:00'`).
  - - `buildTeamsWhatsappMessage(result: DrawResult, startsAtIso: string): string` — retorna string exata seguindo **template fixo**: primeira linha `'Times do jogo de ' + formatGameDateTimeBr(startsAtIso) + ' (' + result.size + ' por time):'`, depois para cada time `j` (índice 0-based): linha em branco + `'*Time ' + (j + 1) + '*'` + cada nome em nova linha como `'• ' + nome`; e **somente quando `result.nextGroup.length > 0`** incluir após os times: linha em branco + `'*Próximo* — ' + NEXT_GROUP_REMINDER` + linhas `'• ' + nome` para `nextGroup`. Testar string completa exata com 2 casos (com e sem grupo Próximo).
  - - `buildTeamsWhatsappUrl(message: string): string` → `'https://wa.me/?text=' + encodeURIComponent(message)` (sem telefone).
  - Service local `sortear-times-api.service.ts`:
  - - `getGame(teamId: string, gameId: string): Observable<{ startsAt: string; confirmed: Array<{ name: string }> }>` (tipado local mínimo sem `any`, respeitando `Game` do OpenAPI) → `GET /api/teams/${teamId}/games/${gameId}`.
  - - `listAvulsos(teamId: string, gameId: string): Observable<Array<{ name: string }>>` → `GET /api/teams/${teamId}/games/${gameId}/avulsos`, tipando `{ avulsos: Array<{ name: string }> }` e mapeando `res.avulsos ?? []`.
  - Componente `SortearTimes` (`selector: 'app-sortear-times'`, classe `SortearTimes`):
  - - Inputs: `readonly gameId = input.required<string>();`. Injeta `TeamContext` (`activeTeamId()` para montar URL) — carregar dados do jogo e avulsos apenas quando abrir o modal (lazy load no clique `'Sortear times'` — mais rápido e evita requests em background desnecessários) e também manter recarregável ao clicar `'Atualizar lista e sortear'`/re-sortear? Simplificar: botão principal `'Sortear times'` abre modal e dispara carregamento (`getGame` + `listAvulsos` via forkJoin ou `Promise.all` com `firstValueFrom` — garantir 1 chamada de cada por abertura; se `gameId` mudar com modal aberto, recarregar). Buscar na abertura do modal garante que "avulsos até o momento" e confirmados atuais entram no sorteio.
  - - Participantes = nomes de `game.confirmed.map(p => p.name)` + `avulsos.map(a => a.name)` (incluindo todos os avulsos independente de `status` `PENDING`/`PAID`). Guardar `startsAt` do jogo retornado.
  - - Botão na linha/card (renderizado na raiz do componente): `<button type="button" class="draw-trigger">` com ícone **`LucideShuffle`** literal + texto visível `'Sortear times'`, `min-height: 44px`, abre modal (`modalOpen.set(true)` e carrega participantes).
  - - Modal (`@if (modalOpen())` com `role="dialog"`, `aria-modal="true"`, `aria-labelledby` para título `'Sortear times'`, fechável por botão `'Fechar'` — Esc pode ser adicionado com listener no host `(document:keydown.escape)` apenas quando `modalOpen()` true):
  - - Estado carregando participantes (`role="status"`) e erro `<p role="alert">` com botão `'Tentar novamente'` que recarrega sem fechar. Erro não deixa sortear lista velha.
  - - Quando carregado: mostrar `'Participantes: {{ participants().length }}'` e seletor de tamanho Signal Forms: `<label for="draw-team-size">Tamanho do time</label>` + `<select id="draw-team-size" [formField]="form.size">` com opções `4`, `5` (default inicial `'5'` no model — manter `number` ou string `'5'` convertendo `Number(...)` para union `TeamSize`, garantindo validação `[4,5,6,7]`), `6`, `7` (sem `name`/`maxlength` manual em `[formField]`). Botão primário texto inicial `'Sortear'` (e `'Re-sortear'` quando já houver resultado gerado) chama `runDraw()` lendo `form` model válido → converte para `4|5|6|7` e executa `drawTeams(participants(), size)` salvando em signal `result = signal<DrawResult | null>(null)`. Trocar tamanho não sorteia sozinho; só ao clicar `'Sortear'`/`'Re-sortear'` (ou permitir botão explícito — fixar: clicar em `'Sortear'`/`'Re-sortear'` executa).
  - - Exibição do resultado (quando `result()` não-nulo): seção por time com `<h3>Time {{ i + 1 }}</h3>` (`<ul><li>` nomes); bloco Próximo renderizado **somente se `result().nextGroup.length > 0`** com `<h3>Próximo</h3>`, `<p>` lembrete com texto contendo exatamente `'quem chegar primeiro joga (se atrasar, perde a vez)'` e lista `<ul>` dos nomes de `nextGroup`.
  - - Quando `result()` já gerado: botão `'Enviar no WhatsApp'` (`type="button"`, abre `globalThis.open(buildTeamsWhatsappUrl(buildTeamsWhatsappMessage(result(), startsAt())), '_blank', 'noopener')` — desabilitado/sem efeito se `result()` null) e botão `'Copiar texto'` (`type="button"`, `navigator.clipboard.writeText(texto)` mostrando `<p role="status">` `'Texto copiado'`; em erro/indisponível mostra fallback com `<textarea readonly>` ou `<p>` contendo o texto completo sem lançar exceção — mesmo padrão de fallback do projeto, sem `ngModel`).
  - - Se `participants().length === 0` após carregar: mensagem `'Nenhum participante confirmado ou avulso até o momento para sortear.'` e botões `'Sortear'`, `'Enviar no WhatsApp'` e `'Copiar texto'` desabilitados/ausentes (não gerar times vazios).
  - - Resultado **nunca persiste em backend** (nenhum `POST`/`PUT`/`PATCH` — apenas os 2 `GET` iniciais para buscar nomes/data).
  - Testes: unitários de `draw-teams.ts` com `rng` determinístico (função pseudo-aleatória seedada simples injetada — provar que mesmo seed gera mesmo resultado e outro seed pode mudar ordem; provar Fisher–Yates não muta input; provar todos exemplos 11/5, 14/6, 10/5, 4/5, `n=0` retorna `teams=[]` e `nextGroup=[]`, união exata dos nomes, `size` inválido rejeitado) e `buildTeamsWhatsappMessage` (texto exato com template `*Time 1*`, `• nome`, ausência de bloco Próximo quando vazio, presença exata do lembrete quando há Próximo, `buildTeamsWhatsappUrl` prefixo exato). Testes do componente via DOM + `HttpTestingController`: abrir modal dispara 1 GET game + 1 GET avulsos e junta confirmados+avulsos na contagem (incluindo avulso `PENDING` no total); default do select é 5; trocar para 4 sorteia grupos de 4; botão `'Re-sortear'` gera novo resultado; botão WhatsApp chama `window.open` com URL contendo texto decodificado igual ao renderizado (incluindo nomes de avulsos); copiar chama `writeText` com texto exato; 0 participantes desabilita sorteio/envio; nenhuma requisição de escrita (`POST`/`PUT`/`PATCH`) é feita; Esc/botão fechar fecha modal.
- **Fora de escopo:**
  - Não editar `jogo.ts`, `jogo.html` nem specs fora de `sortear-times/**` (integração em FUT-36).
  - Não salvar times em tabela nem criar endpoints de backend.
  - Não balancear por nível de habilidade (não existe campo de nível e usuário escolheu aleatório puro) nem incluir número de telefone no link.
- **Arquivos permitidos:** `app/src/app/features/jogo/sortear-times/**` (somente esta pasta nova)
- **Critérios de Aceite verificáveis:**
  - Botão `'Sortear times'` com `LucideShuffle` abre modal acessível (`role="dialog"`, `aria-modal="true"`), carrega confirmados do jogo + todos os avulsos daquela partida (incluindo PENDING/PAID) e mostra total de participantes.
  - Modal permite escolher tamanho 4, 5, 6 ou 7 (default 5) antes/durante a execução; sorteio é Fisher–Yates puro (com RNG injetável nos testes), gera `floor(n/k)` times fechados de `k` e um único grupo `'Próximo'` com a sobra quando sobra > 0, exibindo o lembrete fixo `'quem chegar primeiro joga (se atrasar, perde a vez)'` (ocultando o bloco quando `nextGroup` vazio).
  - `buildTeamsWhatsappMessage` produz exatamente o template fixo em PT-BR (`Times do jogo de dd/MM HH:mm (k por time):`, `*Time N*` com `• nome`, bloco `*Próximo* — ...` só quando houver sobra); `'Enviar no WhatsApp'` abre `https://wa.me/?text=<encodeURIComponent>` em `_blank`/`noopener` sem telefone e `'Copiar texto'` copia com feedback/fallback.
  - 0 participantes impede sorteio/envio com mensagem amigável; resultado fica apenas local (zero `POST`/`PUT`/`PATCH` para sortear); qualquer membro autenticado pode usar (componente não restringe por role).
  - `cd app && npm run test:run` e `cd app && npm run build` passam 100% sem editar arquivos fora de `sortear-times/**`, sem `any`/`ngModel`/emoji.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** FUT-19
- **Pode rodar em paralelo com quais IDs:** FUT-24, FUT-25, FUT-26, FUT-27, FUT-28, FUT-29, FUT-30
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-31-b4-sortear-times-componente.md`. Resumo: Implementar somente FUT-31 em `kimi -w fut-31-sortear-times-ui --agent frontend-angular` (após merge prévio de FUT-19 na `main` local). Arquivos permitidos: `app/src/app/features/jogo/sortear-times/**` (somente esta pasta nova). Escopo central: Componente `SortearTimes` com sorteio aleatório puro em 4/5/6/7, grupo Próximo e envio WhatsApp. Critérios de aceite e comandos de teste completos estão na seção FUT-31 acima e no arquivo de prompt.

---

## FUT-32 — Backend isolado de quitação por tarefa (`paymenttasks` em Go) persistindo em `payment_task_settlements` sem tocar saldo

- **ID:** `FUT-32`
- **Título:** Backend isolado de quitação por tarefa (`paymenttasks` em Go) persistindo em `payment_task_settlements` sem tocar saldo
- **Agente responsável:** `go-developer`
- **História:** Como presidente ou tesoureira, quero registrar, consultar e desfazer a quitação de uma cota mediante tarefa confirmada, sabendo que esse registro não altera o livro-caixa, as mensalidades nem o cálculo do rateio.
- **Contexto (2 linhas):**
  FUT-19 criou `payment_task_settlements` (3ª tabela do lote, com CHECKs XOR de período e alvo e 4 índices únicos parciais por alvo+período) e fixou as rotas em OpenAPI.
  O frontend usa esse service nas linhas da Home Racha (FUT-29 modal e FUT-35 integração) e espera que `monthly_fees`, `charges` e `ledger_entries` permaneçam 100% intocados.
- **Escopo:**
  - Criar pacote novo isolado `gateway/internal/paymenttasks/` (`model.go`, `repository.go`/`repo.go`, `service.go`, `handler.go` e testes) com `pgx` SQL parametrizado (`$1...`) direto às tabelas `payment_task_settlements`, `memberships`, `team_externals`, `game_sessions` e `users` (para nome). Não importar `ledger`, `fees`, `team`, `booking` nem `tasks` — usar apenas `auth.UserIDFromContext(ctx)`. Estilo: `Repository` interface + `NewPgRepository(pool)`, `NewService(repo)` com relógio `now` injetável se necessário, `NewHandler`/`RegisterRoutes(mux *http.ServeMux, h *Handler)`.
  - Modelos de resposta Go exatos conforme OpenAPI: `PaymentTaskItem` com `ID string` (`json:"id"`), `TargetType string` (`'member'|'external'`), `TargetID string` (`json:"targetId"`), `TargetName string` (`json:"targetName"`), `TaskKey string` (`json:"taskKey"`), `TaskLabel string` (`json:"taskLabel"`), `Note string` (`json:"note"`), `ConfirmedBy string` (`json:"confirmedBy"`), `CreatedAt time.Time` (`json:"createdAt"`). Resposta de listagem `{ "items": [...] }` com slice inicializada (nunca `null`).
  - Tabela de labels canônicos no backend (fonte da verdade, validar `taskKey` contra ela — `taskKey` fora da lista retorna `400 VALIDATION_ERROR`): `lavar_coletes` → `'Lavar coletes'`, `costurar_coletes` → `'Costurar / remendar coletes'`, `levar_bola` → `'Levar a bola'`, `sumula_caixa` → `'Fazer a lista / súmula ou levar o caixa'`, `outros` → `'Outros'`. O `task_label` persistido no insert vem desse mapa canônico do servidor (ignorando qualquer label enviado pelo cliente — body nem tem `taskLabel`).
  - `GET /api/teams/{teamId}/payment-tasks` (**qualquer papel com membership** no `team_id` — `presidente`, `tesoureira` e `membro` leem; sem membership `403`; sem userID no contexto `401`): query params `month` e `gameId`. Exatamente um deve estar presente e não-vazio (ambos ou nenhum → **`400 VALIDATION_ERROR`**). Validar formato: `month` parse via `time.Parse("2006-01", month)` (e rejeitar formatos diferentes como `'2027-1'` comparando formatação de volta `t.Format("2006-01") == month`), convertendo para primeiro dia `date` (`time.Date(t.Year(), t.Month(), 1, 0,0,0,0, time.UTC)`); `gameId` UUID não-vazio e que exista em `game_sessions` com `team_id` igual ao do path — `gameId` de outro racha/inexistente → **`404`** (`NOT_FOUND`). Retornar `200` com todas as linhas daquele `team_id` e período (`reference_month = $month` quando mensal, ou `game_id = $gameId` quando diário — SQL filtrando exatamente essa coluna, não fazendo OR frouxo que pegaria lixo), preenchendo `targetId` = `COALESCE(target_user_id, target_external_id)::text`, `targetType` = `'member'` se `target_user_id IS NOT NULL` senão `'external'`, `targetName` de `users.name` (quando membro) ou `team_externals.nickname` (quando externo, mesmo que inativo hoje — `LEFT JOIN`), ordenado por `targetName ASC, id ASC`.
  - `POST /api/teams/{teamId}/payment-tasks` (**SOMENTE `presidente` ou `tesoureira`** — role da membership no `team_id`; `membro` recebe `403` código `FORBIDDEN_ROLE`; sem membership `403`; sem userID `401`):
  - - Body JSON obrigatório decodificado com `json.Decoder` (campos `month`, `gameId`, `targetType`, `targetId`, `taskKey`, `note`).
  - - Validar em ordem clara: JSON malformado/campos obrigatórios vazios → `400`; período exatamente um (`month` XOR `gameId` não-vazio) e `month` formato `YYYY-MM` válido → senão `400`; `taskKey` no enum fixo → senão `400`; `note` após `strings.TrimSpace` com no máximo 200 caracteres (runas) → senão `400`; quando `taskKey == 'outros'`, exigir `len([]rune(trimmedNote)) >= 3 && <= 200` → senão `400` (para tarefas fixas `note` pode ser `''` e persistir `task_note` normalizado como o trim).
  - - Validar período e alvo no banco: `gameId` (quando informado) precisa ser de `game_sessions` com `team_id` do path → senão `404`. Alvo: se `targetType == 'member'` (senão valor inválido de `targetType` → `400`), exigir que `targetId` tenha linha em `memberships` com `(team_id, user_id)` (`targetId` inválido/não membro deste time → **`422` código `TARGET_NOT_IN_TEAM`**); se `targetType == 'external'`, exigir linha em `team_externals` com `id = targetId AND team_id = $teamID AND active = true` (`422 TARGET_NOT_IN_TEAM` caso contrário).
  - - Persistir **upsert idempotente por alvo+período** dentro de transação `BEGIN`/`COMMIT`/`ROLLBACK` protegida por `pg_advisory_xact_lock` com chave estável da combinação (team+período+target) para não correr risco de duplicar sob concorrência com os índices parciais: apagar eventuais linhas existentes da MESMA chave exata (`team_id`, `reference_month` ou `game_id` com IS NOT DISTINCT FROM, e `target_user_id` ou `target_external_id`) e inserir a nova linha com `task_key`, `task_label` canônico, `note` trimada, `confirmed_by = userID` do contexto (`created_at` novo ou manter — usar insert novo na tx e ler `RETURNING` `created_at` do servidor; atomicidade garante que observadores nunca veem 0 linhas no commit intermediário porque está tudo na mesma tx). Responder **`200` com o `PaymentTaskItem` persistido** (incluindo `targetName` real e `taskLabel` canônico).
  - `DELETE /api/teams/{teamId}/payment-tasks/{paymentTaskId}` (**SOMENTE `presidente` ou `tesoureira`**): checar membership + role (`membro` → `403 FORBIDDEN_ROLE`); executar `DELETE FROM payment_task_settlements WHERE id = $1 AND team_id = $2` e retornar **`204` em qualquer caso** (existia e apagou, ou já não existia — idempotente; filtro por `team_id` impede apagar registro de outro racha sem vazar nada).
  - **Isolamento contábil absoluto (provar em testes):** nenhum método lê para escrever nem grava em `monthly_fees`, `charges` ou `ledger_entries`. Não mudar `memberships.role`. Testes unitários com fake mostram que as únicas mutações ocorrem no repositório de `payment_task_settlements`.
  - Montagem em `gateway/cmd/api/main.go`: editar **SOMENTE** `domainRegistrars(pool)` e imports correspondentes para incluir `paymenttasks.RegisterRoutes(m, paymenttasks.NewHandler(paymenttasks.NewPgRepository(pool)))` (no mesmo padrão das linhas `fees`/`tasks` existentes), mantendo `main.go` ≤ 250 linhas e `newMux`/`newPool` intocados. Em `gateway/cmd/api/main_test.go`, adicionar SOMENTE as 3 rotas novas ao teste de `401` sem Bearer (e/ou teste de montagem delas), preservando todas as asserções antigas.
  - Testes: unitários com repo fake em memória passando sem Postgres (`GET` por qualquer membro e validação XOR `month`/`gameId`; `gameId` cross-team 404; `POST` só `presidente`/`tesoureira`, `membro` 403; `taskKey` inválido 400; `'outros'` com nota 2 chars ou >200 chars 400 e com 3 chars passa; tarefa fixa com nota vazia passa; `targetType` inválido 400; `targetId` de outro time ou externo inativo → 422 `TARGET_NOT_IN_TEAM`; POST repetido com mesma chave substitui e mantém exatamente 1 item na lista fake; `DELETE` por pres/tes 204 idempotente e por membro 403). Testes SQL com `TEST_DATABASE_URL` (`t.Skip` ausente, isolação de schema) provando que o insert/delete upsert concorrente (2 goroutines na mesma chave) deixa exatamente 1 linha no banco e `DELETE` idempotente em 204.
- **Fora de escopo:**
  - Não editar `fees/**`, `ledger/**`, `booking/**`, `team/**`, `avulsos/**`, migrations ou `docs/arch/openapi-slice1.yaml`.
  - Não tocar `main.go` fora de `domainRegistrars`/imports nem `main_test.go` fora do acréscimo das rotas de payment-tasks.
  - Não criar baixa em dinheiro, valor em reais por tarefa, estorno financeiro nem notificações.
- **Arquivos permitidos:** `gateway/internal/paymenttasks/**` (pacote novo); `gateway/cmd/api/main.go` (SOMENTE função `domainRegistrars` e imports correspondentes); `gateway/cmd/api/main_test.go` (SOMENTE adicionar as 3 rotas ao teste de `401` sem Bearer e/ou teste mínimo de registro)
- **Critérios de Aceite verificáveis:**
  - Na mux real (`domainRegistrars`), as 3 rotas exigem JWT e membership; `GET` aceita qualquer papel, exige exatamente um de `month` (`YYYY-MM`) ou `gameId` (`400` se ambos/nenhum, `404` se `gameId` de outro time) e devolve `{ items: [...] }` (array `[]` quando vazio) com campos exatos do OpenAPI.
  - `POST` só permite `presidente` ou `tesoureira` (`membro` → `403 FORBIDDEN_ROLE`), valida enum das 5 chaves e grava `taskLabel` canônico do servidor; exige `note.trim()` de 3–200 caracteres quando `'outros'` e permite vazio nas fixas (máx. 200 em todas); rejeita alvo fora do time com `422 TARGET_NOT_IN_TEAM`; chamadas repetidas/concorrentes para o mesmo alvo+período deixam exatamente 1 linha (upsert idempotente retornando `200` com item atualizado).
  - `DELETE .../{paymentTaskId}` por `presidente`/`tesoureira` remove a linha filtrando por `team_id` e devolve `204` inclusive em segunda chamada (idempotente), fazendo a linha do membro deixar de aparecer no `GET` seguinte.
  - Nenhuma chamada grava ou altera `monthly_fees`, `charges` ou `ledger_entries` (verificado em teste SQL conferindo contagens/somas antes e depois de POST/DELETE e baixa anterior em `monthly_fees` intacta).
  - `cd gateway && gofmt -l internal/paymenttasks cmd/api` vazio e `go vet ./... && go test ./...` e `go build ./...` passam sem `TEST_DATABASE_URL` e com Postgres quando disponível.
- **Comando de teste:** `cd gateway && gofmt -l internal/paymenttasks cmd/api (vazio) && go vet ./... && go test ./... && go build ./... (e com TEST_DATABASE_URL quando disponível)`
- **Depende de:** FUT-19, FUT-27
- **Pode rodar em paralelo com quais IDs:** FUT-33, FUT-34
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-32-a4-paymenttasks-backend-go.md`. Resumo: Implementar somente FUT-32 em `kimi -w fut-32-paymenttasks-backend --agent go-developer` (após merge prévio de FUT-19, FUT-27 na `main` local). Arquivos permitidos: `gateway/internal/paymenttasks/**` (pacote novo) (e demais listados em Arquivos permitidos). Escopo central: Backend isolado de quitação por tarefa (`paymenttasks` em Go) persistindo em `payment_task_settlements` sem tocar saldo. Critérios de aceite e comandos de teste completos estão na seção FUT-32 acima e no arquivo de prompt.

---

## FUT-33 — Campo `valorAvulso` em BRL no formulário de criação de racha (`teams.valor_avulso_cents`) + ajuste `.touched()` de `paymentDueDay`

- **ID:** `FUT-33`
- **Título:** Campo `valorAvulso` em BRL no formulário de criação de racha (`teams.valor_avulso_cents`) + ajuste `.touched()` de `paymentDueDay`
- **Agente responsável:** `frontend-angular`
- **História:** Como organizadora de um racha mensal, quero informar na criação o valor fixo por avulso com formatação em reais para que a cobrança de avulsos use um valor predefinido correto em centavos.
- **Contexto (2 linhas):**
  `CreateRachaForm` (`app/src/app/features/rachas/create-racha-form/`) já tem `rentAmount` texto convertido por `parseRentAmountToCents` (que já trata milhar `'20.000'`). O campo valor de avulso persiste em **`teams.valor_avulso_cents`** (`Team.valorAvulsoCents`), não em `game_sessions`.
  Absorve **P3-04**: `create-racha-form.html` hoje exibe erro de `paymentDueDay` sem checar `.touched()`.
- **Escopo:**
  - Em `app/src/app/core/team/team.model.ts` (editar SOMENTE adições mínimas): adicionar `valorAvulsoCents?: number;` (opcional — não quebra factories literais de testes legados) em `Team` e em `CreateTeamRequest`. Não editar `team-api.service.ts` (já envia `CreateTeamRequest` tipado no POST).
  - Em `app/src/app/features/rachas/create-racha-form/` (`create-racha-form.ts` e `create-racha-form.html`):
  - - Adicionar ao model (`CreateRachaFormModel` e `INITIAL_CREATE_MODEL`) campo `valorAvulso: string` com inicial **`'0,00'`**, incluído no reset pós-criação via `{ ...INITIAL_CREATE_MODEL }`.
  - - Validação Signal Forms do campo `valorAvulso` no mesmo estilo de `rentAmount` (ver como `rentAmount` valida com `parseRentAmountToCents` no schema — validação customizada aceitando string que o parser converte em inteiro `>= 0` finito; `'0,00'`/`'0'` é válido porque avulso é **opcional com default 0,00**; string inválida como `'abc'` ou negativa é inválida). Reutilizar o **mesmo parser `parseRentAmountToCents` exportado do próprio arquivo** — não criar parser paralelo divergente.
  - - Campo visual junto ao aluguel (antes ou logo depois do bloco de aluguel, mantendo `two-cols` íntegro): `<label for="team-avulso-amount">Valor de avulso (R$)</label>` + `<input id="team-avulso-amount" type="text" inputmode="decimal" placeholder="0,00" [formField]="createForm.valorAvulso">` e mensagem `<p class="field-error">` exibida apenas com `.touched() && .invalid()` (como `name`/`rentAmount`). Label também claro explicando que fica em reais (texto da label já traz `(R$)`). Sem `name`/`maxlength` manual.
  - - Body do `submit` envia `valorAvulsoCents: parseRentAmountToCents(value.valorAvulso) ?? 0` (conferir assinatura real de `parseRentAmountToCents` em `create-racha-form.ts` — retorna `number | null`: se parser retorna `number | null`, usar fallback só após a validação ter garantido não-nulo; nunca deixar `null` passar para o JSON). Preservar `paymentFrequency`, `paymentDueDay`, `rentAmountCents` e demais campos do body exatamente como estão.
  - **Absorver P3-04 (referência `docs/arch/issues/p3-04-paymentdueday-erro-sem-touched.md`):** em `create-racha-form.html` linha do erro de `paymentDueDay` (hoje `@if (createForm.paymentDueDay().invalid())`), trocar a condição para `createForm.paymentDueDay().touched() && createForm.paymentDueDay().invalid()` — e garantir que tentativa de submit inválido marque touched (verificar se o `submit` padrão do Signal Forms usado no componente já marca todos touched ao submeter; se não marcar, marcar `form` touched no início do submit handler ou seguir exatamente o mecanismo que `name`/`rentAmount` já usam para aparecer após submit inválido — inspecionar testes atuais de submit inválido para garantir consistência).
  - Criar ou ampliar `create-racha-form/create-racha-form.spec.ts` (arquivo dentro de `create-racha-form/**` permitido) testando via DOM real + `provideHttpClientTesting`:
  - - Default `valorAvulso` `'0,00'` visível com label associada `#team-avulso-amount`, input `type="text"` `inputmode="decimal"`, sem atributo `name` manual.
  - - Criar racha sem mexer em `valorAvulso` envia no POST body `valorAvulsoCents: 0` (além dos campos anteriores); após `201` emite `created` e reseta form para `'0,00'`.
  - - Digitar `'25,50'` envia `valorAvulsoCents: 2550`; digitar `'1.250,00'` (ou `'20.000'`) usa a mesma regra de `parseRentAmountToCents` enviando centavos corretos (`125000` e `2000000` conforme parser); valores `'abc'` e `'-5,00'` bloqueiam submit sem disparar POST e mostram erro apenas após touched/submit.
  - - **P3-04:** com periodicidade `'mensal'`, editar `paymentDueDay` para `'29'` ou limpar sem blur (`input` event apenas, campo ainda `untouched`) **não** mostra `.field-error` de vencimento; após blur/submit inválido (`touched`) mostra a mensagem de erro e bloqueia POST.
  - - Garantir que todos os IDs antigos (`team-name`, `team-rent`, `team-weekday`, etc.) e testes legados de `create-racha-form` continuam passando sem editar specs fora de `create-racha-form/**` (specs de `settings`/`app` usam `toMatchObject` ou fixtures de resposta — rodar suite completa). Não editar `team.model.ts` além dos 2 campos opcionais `valorAvulsoCents?` para não conflitar com integrações.
- **Fora de escopo:**
  - Não adicionar valor de avulso no formulário de criar jogo de `features/jogo` nem em `game_sessions` (decisão do usuário: coluna em `teams`).
  - Não editar `rachas.ts`/`summary/**` nem arquivos fora de `team.model.ts` e `create-racha-form/**`.
  - Não usar máscara de deslocamento de centavos nem dependência de input-mask.
- **Arquivos permitidos:** `app/src/app/core/team/team.model.ts` (SOMENTE adicionar `valorAvulsoCents?: number` em `Team` e `CreateTeamRequest`); `app/src/app/features/rachas/create-racha-form/**`
- **Critérios de Aceite verificáveis:**
  - `CreateRachaForm` exibe campo `Valor de avulso (R$)` (`#team-avulso-amount`) com default `'0,00'`, `inputmode="decimal"`, usando `parseRentAmountToCents` e enviando `valorAvulsoCents` inteiro em centavos no body do `POST /api/teams` (`0` quando `'0,00'`, `2550` quando `'25,50'`), opcionalmente para ambos os modos de periodicidade.
  - Valores inválidos/negativos são rejeitados pelo form sem POST com mensagem de campo apenas após touched/submit; sucesso `201` emite `created` e reseta `valorAvulso` para `'0,00'`.
  - P3-04 resolvido: erro de `paymentDueDay` só aparece quando `touched() && invalid()`, mas continua aparecendo após submit inválido e bloqueando POST com dias fora de 1–28.
  - Campos opcionais em `team.model.ts` não quebram literais `Team`/`CreateTeamRequest` existentes nos specs legados de `settings`, `app` e `rachas` (todos passam sem edição fora dos arquivos permitidos).
  - `cd app && npm run test:run` (100%) e `cd app && npm run build` passam sem `any`/`ngModel`/`name` manual com `[formField]`.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** FUT-19
- **Pode rodar em paralelo com quais IDs:** FUT-32, FUT-34
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-33-c1-valor-avulso-form-criacao-racha.md`. Resumo: Implementar somente FUT-33 em `kimi -w fut-33-valor-avulso-form --agent frontend-angular` (após merge prévio de FUT-19 na `main` local). Arquivos permitidos: `app/src/app/core/team/team.model.ts` (SOMENTE adicionar `valorAvulsoCents?: number` em `Team` e `CreateTeamRequest`) (e demais listados em Arquivos permitidos). Escopo central: Campo `valorAvulso` em BRL no formulário de criação de racha (`teams.valor_avulso_cents`) + ajuste `.touched()` de `paymentDueDay`. Critérios de aceite e comandos de teste completos estão na seção FUT-33 acima e no arquivo de prompt.

---

## FUT-34 — Integração de Detalhe do racha, bola e externos fixos (convite, lista unificada e cobrança) na Home Racha

- **ID:** `FUT-34`
- **Título:** Integração de Detalhe do racha, bola e externos fixos (convite, lista unificada e cobrança) na Home Racha
- **Agente responsável:** `frontend-angular`
- **História:** Como integrante do racha, quero ver na aba Racha o detalhe do racha com quem está com a bola e também as pessoas fixas sem conta na lista junto aos membros, com botão para convidá-las e cobrá-las quando pendentes.
- **Contexto (2 linhas):**
  Componentes e contratos prontos/mergeados: `ChargeButton` com ícones FUT-21, `RachaDetail` isolado de FUT-28 (`selector: 'app-racha-detail'`, inputs `team` e `canEditBall`, output `externalsChanged`) e backend de externos FUT-25/`monthly-fees` externos FUT-24.
  `Rachas` hoje pagina 5 linhas/página (`linkedSignal` reset em `activeTeamId`) e mostra modo diário (`members` + charges do próximo jogo) e modo mensal (`monthly-fees`).
- **Escopo:**
  - Importar `RachaDetail` de `./racha-detail/racha-detail` (identificador literal no `imports` do `@Component` de `Rachas`) e renderizar `<app-racha-detail [team]="..." [canEditBall]="..." (externalsChanged)="onExternalsChanged()" />` **com racha ativo** na posição: logo abaixo do card/bloco de resumo da quadra e acima da lista de membros (ou abaixo da lista — fixar **acima da lista de membros e abaixo do resumo**). Para passar `team` sem `any`: usar `teamContext.activeTeam()` dentro de `@if (teamContext.activeTeam(); as activeTeam)` garantindo objeto `Team` não-nulo (e `canEditBall` = `computed(() => activeRole() === 'presidente' || activeRole() === 'tesoureira')`).
  - Estender `summary/racha-summary-api.service.ts` e modelos locais em `summary/summary.model.ts` (sem `any`, mantendo interfaces existentes retrocompatíveis para specs que constroem objetos literais):
  - - Adicionar `displayName?: string;` (opcional — `Charge.displayName` existe na API; opcional para não quebrar literais antigos em `rachas.spec.ts`) em `GameChargeItem` (manter `id`, `userId?`, `amountCents`, `status` etc. como estão).
  - - Adicionar tipos locais `ExternalParticipantItem { id: string; nickname: string; active?: boolean }` e `ExternalsListResponse { externals: ExternalParticipantItem[] }` e método `listExternals(teamId: string): Observable<ExternalParticipantItem[]>` fazendo `GET /api/teams/${teamId}/externals` e mapeando `res.externals ?? []` (tolerante).
  - - No resumo mensal `MonthlyFeeSummaryItem` (usado por `fees` do resumo): garantir compatibilidade com os campos novos do OpenAPI — adicionar **opcionais** `externalId?: string | null`, `isExternal?: boolean`, e `userId` pode vir `null` do backend (ajustar `userId` para `string | null` somente se não quebrar testes existentes — melhor adicionar interface estendida ou `userId?: string | null`? Verificar: ampliar tipo `userId: string` para `userId?: string | null` pode exigir `!` em testes existentes; preferir manter `userId` como está e fazer mapeamento normalizado para um novo view model de linha da lista!).
  - - Recomendação para não quebrar os testes atuais de `summary/` que constroem view models literais: **não estreitar nem tornar obrigatório nenhum campo em interfaces existentes**; criar um view model de linha NOVO exportado (ex.: `RachaListRow` com campos opcionais para metadados de externo: `rowKey: string` [string única para `@for track`: `userId` para membro, `'ext:' + externalId` para externo — adicionar `rowKey?: string` opcional ou computar na função pura]), `targetType: 'member' | 'external'` (ou opcional `targetType?: 'member' | 'external'` com helper `rowTargetType(row) = row.targetType ?? 'member'`), `externalId?: string`, `isExternal?: boolean`, mantendo `userId`, `name`, `role` e `paymentStatus`/`amountCents` compatíveis — se `role` dos literais antigos é `Role` union, para externo usar `role: 'membro'` no view model de lista? NÃO exibir `'Membro'` mentiroso: adicionar campo `displayRoleLabel?: string` ou permitir `role` existente e em template checar `member.isExternal` antes de `roleLabel(member.role)` exibindo badge `'Externo'`. Escolher `member.isExternal ? 'Externo' : roleLabel(member.role)` — simples e preserva `role: 'membro'` interno apenas como fallback de tipo sem exibição errada. Documentar essa escolha nos testes.
  - Integração de **externos na lista de linhas** (tanto no modo mensal quanto no diário — manter paginação global de **5 por página** sobre a lista combinada membros + externos ativos, com indicador `Página X de Y` e controles existentes):
  - - Buscar `listExternals(teamId)` **nos dois modos** (mensal continua sem chamar `/games` nem `/charges`, mas agora chama `/monthly-fees` + `/externals` — atualizar os testes antigos de `rachas.spec.ts` que faziam `httpMock.expectNone` em `/members`? Atenção: no modo mensal original FUT-16 exigia `expectNone` em `/members` e `/games`/`/charges` — manter **`/members` NÃO chamado no mensal** também para externos? Para a lista mensal de membros já usamos `summary.fees` que tem nome e papel, então mensal precisa buscar **apenas `/monthly-fees` + `/externals`** (sem `/members`, `/games` nem `/charges`) — preserva `expectNone` para `/members`/`games`/`charges` do spec antigo e só adiciona GET `/externals` que o spec antigo precisará responder! Atualizar os testes de `rachas.spec.ts` existentes para responderem a `GET .../externals` (`{ externals: [] }` por padrão via helper de flush), preservando todas as asserções de UI/comportamento originais e adicionando novos testes com externos.
  - - Modo **mensal**: linhas de membros vêm de `summary.fees` (onde `!isExternal`/`externalId` nulo — incluindo linhas de membro vindas de `fees`) e linhas de externos podem vir diretamente das linhas `fees` com `isExternal === true` (cujo `externalId` está preenchido) **unidas aos externos ativos de `GET /externals` que ainda não tenham linha `fees` no mês** (caso a geração idempotente ainda não tenha criado linha, garante que externo ativo aparece na lista — criar view row sintética `paymentStatus: 'PENDING'`? Cuidado: se não há linha `fees` real, não inventar status PENDING falso nem botão cobrar sem valor; mais seguro: usar como fonte das linhas externas a **união por `externalId`** priorizando dados da linha `fees` quando existir e, quando externo ativo ainda não tiver fee gerada, exibir com `amountCents = summary.baseAmountCents` e `paymentStatus = 'PENDING'`? Para evitar estado financeiro inventado, **simples e verdadeiro**: `fees` do backend já auto-gera e retorna linhas para todos os externos ativos em racha mensal elegível (FUT-24 faz isso no GET). Então no mensal use **as linhas `summary.fees`** (tanto membros quanto `isExternal` true) como fonte única da lista mensal — externo ativo de mensal elegível já vem em `fees`! E `listExternals` no mensal não é necessário para montar linhas se `fees` já inclui todos; usar `listExternals` só no diário (para juntar externos ativos à lista de membros) — evita GET extra no mensal e preserva 100% os testes antigos de `httpMock.expectNone`/contagem de GET do modo mensal sem alterá-los! **Excelente decisão — adoptar: modo mensal NÃO chama `/externals` (usa `fees` com `isExternal`/`externalId` que já traz externos ativos auto-gerados); modo diário chama `listMembers` + `listExternals` + `/games`/`/charges` como hoje.** Mapear em `rachas.ts`/`summary` uma função pura que transforma item `fees` com `isExternal`/`externalId` em row da lista com badge `'Externo'`, `externalId` preenchido e `targetType = 'external'`, e `userId` real para membro comum. Garantir leitura tipada sem `any` de `isExternal`/`externalId` (usando tipos opcionais estendidos localmente).
  - - Modo **diário**: além de `listMembers(teamId)` e games/charges existentes, chamar `listExternals(teamId)` junto. Para cada externo ativo retornado (pode vir `active` opcional — filtrar `active !== false`): criar linha na lista com `name = nickname`, `isExternal: true`, `targetType: 'external'`, `externalId: ext.id`, `userId` local de view model se obrigatório preenchido com `ext.id` só para chave? Melhor manter `rowKey` único (`'external:' + ext.id`) e `userId` do membro só para `kind='member'` (se interface local `RachaMemberSummary.userId` for obrigatório `string`, colocar `userId: ext.id` no view model mas **nunca** usar `userId` de externo para casar com `charge.userId` — casar charge de externo por `userId == null` + nome!). Status e parcela da charge do próximo jogo para externo: procurar em `charges` (válidas `PENDING`/`PAID`/`VOID` conforme regra atual de status da linha) uma charge com `(c.userId == null || c.userId === undefined)` e `c.displayName` normalizado (`trim().toLowerCase()`) igual a `ext.nickname.trim().toLowerCase()` (ou se charge não tem `displayName` em testes mockados, fallback por RSVP? Usar `displayName` quando presente; se ausente em mock antigo, externo sem charge correspondente fica sem `paymentStatus` — igual a membro sem charge, sem inventar PENDING). Se encontrou charge, `paymentStatus = charge.status` e `amountCents = charge.amountCents`. Paginação continua 5 por página sobre a lista combinada ordenada de forma estável (membros na ordem atual seguidos de externos ordenados por `nickname`, ou ordenação por nome — manter ordem dos membros + externos ao final ordenados por nome para previsibilidade dos testes antigos de paginação com 0 externos).
  - Ícone de **convite ao lado do apelido** na lista principal: nas `<li>` de linha externa (`member.isExternal`), renderizar imediatamente após o `<strong>{{ member.name }}</strong>` o botão `<button type="button" class="invite-external-btn" aria-label="Convidar ..." title="Convidar para o Futebas" (click)="inviteExternal(member.name)">` contendo `<svg lucideUserPlus [size]="18" aria-hidden="true"></svg>` (`LucideUserPlus` importado literalmente no `imports` de `Rachas`). Método chama `globalThis.open(buildInviteWhatsappUrl(buildExternalInviteMessage({ teamName: team.name, inviteCode: team.inviteCode, baseUrl: globalThis.location?.origin || '' })), '_blank', 'noopener')` — **importar essas duas funções puras read-only de `./racha-detail/invite-message`** (já implementadas na FUT-28, não duplicar string), `inviteCode` de `teamContext.activeTeam()?.inviteCode` (campo já existe em `Team`). Nunca abrir link com telefone. Toque ≥44px.
  - Cobrança nas linhas externas e de membros com `ChargeButton`: manter regra atual para membros com conta e estender de forma equivalente para **externos `PENDING`** (visível somente para `activeRole()` `'presidente'|'tesoureira'`):
  - - Mensal: para linha `isExternal` com `paymentStatus === 'PENDING'`, passar `amountCents` do `fee.amountCents` individual (correto com centavos extras) e `referenceDate` do `dueDate` formatado — mesmo formato do membro mensal.
  - - Diário: para linha `isExternal` com `paymentStatus === 'PENDING'` e charge `PENDING` correspondente (`charge` casada por `userId == null` + `displayName` normalizado), passar `charge.amountCents` exato daquela charge (não `min(amountCents)` do card!) e `referenceDate` `dd/MM/yyyy` do próximo jogo. Para `isExternal` sem charge ainda, não mostrar cobrar (igual regra de membro `PENDING` só com charge `PENDING`). Ajustar lógica de `pendingAmountForUser`/lookup para não confundir `userId` de external com `userId` nulo de outra charge — criar método/helper `pendingChargeForRow(row)` tipado que ramifica: `row.isExternal` casa por `displayName` + `userId == null`; senão casa por `charge.userId === row.userId`.
  - Preservar todos os demais comportamentos de `Rachas`: card resumo diário e mensal, `quantoFalta`, `baseAmountCents`, badges `Pendente`/`Pago`/`Estornado` (para `isExternal` o status vem de `paymentStatus` da charge ou fee), botão `'Dar baixa'` da mensalidade **exclusivo de `tesoureira`** nas linhas PENDING (inclusive externa? **Atenção: botão Dar baixa existente chama `POST .../monthly-fees/{userId}/settle` — para linha externa não tem `userId` válido!** Implementar baixa de mensalidade de externo usando a rota nova `POST .../monthly-fees/externals/{externalId}/settle` quando linha `isExternal`, adicionando método `settleExternalMonthlyFee(teamId, externalId, month)` em `racha-summary-api.service.ts` com mesmo corpo `{ month }` e mesmo RBAC de UI só `tesoureira`, sem alterar comportamento da baixa de membro existente) e trava anti-duplo-clique existente (P3-05 é tratada depois em separado — **não** refatorar o timing de `settlingUserId` aqui para deixar P3-05 bem delimitado, apenas manter testes existentes verdes).
  - Atualizar `rachas.spec.ts`, `rachas-app.spec.ts` e `app/src/app/app.spec.ts` **apenas nos mocks/flush HTTP** necessários (e adicionar novos testes em `rachas.spec.ts` ou spec novo `app/src/app/features/rachas/rachas-externals-integration.spec.ts` — arquivo novo dentro da pasta `features/rachas/` permitido). Como o modo diário agora chama também `GET /api/teams/{id}/externals`, todo teste existente que monta `Rachas` em modo diário precisa flush de `/externals` (`{ externals: [] }` por default quando não testa externos) — localizar e atualizar helpers de flush em `rachas.spec.ts`, `rachas-app.spec.ts` e `app.spec.ts` sem afrouxar `httpMock.verify()` nem remover asserções de comportamento.
  - Novos testes obrigatórios provando: `<app-racha-detail>` renderizado com racha ativo e ausente em 0 rachas; `canEditBall` true para `presidente`/`tesoureira` e false para `membro`; `externalsChanged` emitido pelo filho (ou disparo do evento no DOM/método do pai) dispara recarga dos dados externos do pai; modo diário lista externo com badge `'Externo'` e não exibe e-mail/telefone; ícone `LucideUserPlus` ao lado do apelido externo abre `wa.me/?text=` contendo código do racha e nome da pessoa ao decodificar (e não aparece na linha de membro com conta); linha externa mensal `PENDING` mostra cobrar `ChargeButton` passando `amountCents` exato do fee e `referenceDate` do vencimento; linha externa diária com charge `PENDING` de `userId: null` e `displayName` igual mostra cobrar com valor exato e linha `PAID` não mostra; paginação combinada continua 5/página (ex.: 4 membros + 3 externos = 7 linhas → 5 na página 1 e 2 na página 2); `tesoureira` vê `'Dar baixa'` em externa PENDING e chama `POST .../monthly-fees/externals/{externalId}/settle` (presidente não vê). Matriz de papel por racha ativo (presidente em A/membro em B) continua passando.
- **Fora de escopo:**
  - Não editar `create-racha-form/**`, `charge-button/**`, `racha-detail/**`, `task-payment/**`, `core/**` nem arquivos em `features/jogo` ou `gateway`.
  - Não implementar ainda overlay de pagamento por tarefa (`Pago via tarefa`) — entra na FUT-35.
  - Não alterar fórmulas de `quantoFalta`/cálculo diário/mensal nem mexer em `settlingUserId` para antecipar/liberar trava de P3-05.
  - Não incluir campo telefone nem link `wa.me/<numero>`.
- **Arquivos permitidos:** `app/src/app/features/rachas/rachas.ts`, `rachas.html`, `rachas.css`, `rachas.spec.ts`, `rachas-app.spec.ts`; `app/src/app/features/rachas/summary/**`; `app/src/app/features/rachas/rachas-externals-integration.spec.ts` (opcional, arquivo novo nesta pasta — ou testar em `rachas.spec.ts`); `app/src/app/app.spec.ts` (SOMENTE ajustar mocks/flush HTTP para as chamadas de `/externals` em diário, preservando 100% das asserções existentes do shell)
- **Critérios de Aceite verificáveis:**
  - Com racha ativo, `Rachas` renderiza `<app-racha-detail>` (dados, bola e gestão de externos) junto ao resumo e lista; `canEditBall` reflete `activeRole()` do racha ativo (`presidente`/`tesoureira` true, `membro` false); `externalsChanged` recarrega a lista de externos no diário e recarrega `monthly-fees` no mensal.
  - Modo mensal continua sem chamar `/members`, `/games` nem `/charges` (usa `monthly-fees` que já traz membros e externos com `isExternal`/`externalId`); modo diário busca membros + externos ativos e exibe externos na lista com badge `'Externo'` (sem e-mail nem telefone), junto à paginação global de 5/página com reset ao trocar de racha.
  - Toda linha externa exibe ícone `LucideUserPlus` ao lado do apelido que abre `https://wa.me/?text=` em `_blank`/`noopener` com a mensagem fixa contendo nome do racha, URL base e `inviteCode` (e sem telefone), e **não** exibe esse ícone em linhas de membros com conta.
  - Botão de cobrar (ícone `HandCoins` do `ChargeButton` já integrado) aparece só para `presidente`/`tesoureira` em linha `PENDING` (membro ou externo) passando o `amountCents` exato da pendência individual e data correta; botão `'Dar baixa'` do mensal só `tesoureira` chama o endpoint certo (`.../monthly-fees/{userId}/settle` para membro, `.../monthly-fees/externals/{externalId}/settle` para externo).
  - `app.spec.ts`, `rachas-app.spec.ts`, `settings.spec.ts` e todos os testes novos/legados passam sem remover asserções; `npm run test:run` e `npm run build` passam 100%.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** FUT-19, FUT-21, FUT-24, FUT-25, FUT-28
- **Pode rodar em paralelo com quais IDs:** FUT-32, FUT-33
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-34-integracao-a2-a3-home-racha.md`. Resumo: Implementar somente FUT-34 em `kimi -w fut-34-home-racha-externos-bola --agent frontend-angular` (após merge prévio de FUT-19, FUT-21, FUT-24, FUT-25, FUT-28 na `main` local). Arquivos permitidos: `app/src/app/features/rachas/rachas.ts`, `rachas.html`, `rachas.css`, `rachas.spec.ts`, `rachas-app.spec.ts` (e demais listados em Arquivos permitidos). Escopo central: Integração de Detalhe do racha, bola e externos fixos (convite, lista unificada e cobrança) na Home Racha. Critérios de aceite e comandos de teste completos estão na seção FUT-34 acima e no arquivo de prompt.

---

## FUT-35 — Integração do pagamento mediante tarefa na lista da Home Racha com overlay "Pago via tarefa" isolado do saldo

- **ID:** `FUT-35`
- **Título:** Integração do pagamento mediante tarefa na lista da Home Racha com overlay "Pago via tarefa" isolado do saldo
- **Agente responsável:** `frontend-angular`
- **História:** Como presidente ou tesoureira, quero confirmar ou desfazer a quitação de uma cota por tarefa direto na linha da pessoa vendo o status "Pago via tarefa", sem que isso altere o valor que falta para pagar a quadra nem o livro-caixa.
- **Contexto (2 linhas):**
  `TaskPaymentModal` (`selector: 'app-task-payment-modal'`) e `PaymentTasksApiService` de FUT-29 estão prontos em `features/rachas/task-payment/` — você só IMPORTA, nunca edita essa pasta.
  Backend FUT-32 mantém quitações por tarefa em tabela própria, então `monthly-fees` continua devolvendo `status: 'PENDING'` e `remainingCents` inalterado, e `charges`/`ledger` não recebem lançamento de tarefa.
- **Escopo:**
  - Reutilizar SOMENTE por importação read-only: `TaskPaymentModal` de `./task-payment/task-payment-modal`, `PaymentTasksApiService` de `./task-payment/payment-tasks-api.service` e tipos `PaymentTaskItem`/`PaymentTaskKey` de `./task-payment/task-payment.model`. Ler esses arquivos antes para confirmar inputs/outputs exatos (`open`, `teamId`, `memberName`, `targetType`, `targetId`, `month`, `gameId`; outputs `saved`, `closed`). Declarar `TaskPaymentModal` no `imports` literal do `@Component` de `Rachas`.
  - Carregar as quitações por tarefa do período corrente no componente `Rachas` (signal privado `paymentTasksState = signal<PaymentTaskItem[]>([])`, leitura `asReadonly()`), chamando `PaymentTasksApiService.list(teamId, period)` **sem mutação otimista e sem afetar o `monthly-fees`/`summaryResource`**:
  - - Modo **mensal**: `period = { month: <YYYY-MM> }` usando o mês de referência que já vem no resumo mensal carregado (`month` do `MonthlyFeesSummaryResponse` / estado carregado de `summary`). Carregar junto com o reload do resumo mensal (após obter o `month` exato do servidor para não misturar mês local errado com `reference_month` do backend) e a cada troca de racha (`activeTeamId` mudou → zerar lista antiga de tarefas imediatamente para não mostrar tarefa do racha A no racha B).
  - - Modo **diário**: `period = { gameId }` usando o ID do **primeiro jogo futuro persistido** que o carregamento diário atual já obtém (`upcomingGames[0].id` — usar exatamente o mesmo jogo cujas charges estão sendo exibidas nas linhas diárias). Se não houver jogo futuro persistido (`gameId` ausente): `paymentTasksState.set([])` e não chamar `list` (evita `400` da API por período ausente).
  - - Falha no `GET payment-tasks` (ex.: rede/500) **não quebra** a lista de membros/resumo: exibir aviso curto em `role="alert"` discreto específico de tarefas (ou associar ao bloco de ações da linha) com botão `'Tentar novamente'` para recarregar tarefas, mantendo lista financeira intacta e `paymentTasksState` vazio para não ocultar cobrança indevidamente em caso de erro de leitura.
  - Casamento tarefa ↔ linha da lista via função pura exportada em `summary/summary-calc.ts` (ou novo `summary/task-overlay.ts` com unit test próprio — preferir arquivo puro novo `summary/task-overlay.ts` + `task-overlay.spec.ts` para manter funções pequenas e testáveis):
  - - `paymentTaskForRow(row, tasks: PaymentTaskItem[]): PaymentTaskItem | null` — identifica `targetType` da linha: linha externa (`isExternal` true / `targetType === 'external'`) casa `t.targetType === 'external' && t.targetId === externalIdDaLinha`; linha de membro (`isExternal` falso) casa `t.targetType === 'member' && t.targetId === userIdDaLinha`. Garantir uso consistente do identificador real do `externalId`/`userId` (ler os campos que FUT-34 definiu na row da lista; usar helper tipado local sem `any`).
  - - `rowHasMoneyPaid(row): boolean` — `paymentStatus === 'PAID'` (ou status da fee `PAID` no mensal). Uma linha já paga em dinheiro NÃO deve mostrar botão de abrir pagamento por tarefa nem ser sobrescrita como `'Pago via tarefa'` (se por concorrência existir tarefa confirmada numa linha que depois virou `PAID` em dinheiro, exibir `'Pago'` normal e permitir apenas gestão/desfazer se necessário — regra simples e segura: overlay `'Pago via tarefa'` só prevalece quando `!rowHasMoneyPaid(row)`).
  - Renderização na `<li>` de cada linha visível da página (acompanhando os ícones existentes à direita, sem quebrar layout mobile nem paginação de 5/página):
  - - Quando `!rowHasMoneyPaid(row)` E `paymentTaskForRow` retorna item: exibir badge/texto **`Pago via tarefa`** (classe CSS distinta de `Pago` financeiro, ex.: badge neutro/verde suave com texto exato `'Pago via tarefa'`) + linha/texto discreto com `taskLabel` da tarefa e, se `note.trim()` não-vazio, exibindo a nota (`'Obs.: ' + note`); **NÃO renderizar `<app-charge-button>` (cobrar/copiar)** nessa linha e **NÃO renderizar o botão `'Dar baixa'`** nessa linha. Mostrar botão **`Desfazer`** (`type="button"`, texto `'Desfazer'` com `aria-label="Desfazer pagamento por tarefa de ' + row.name`, `min-height: 44px`) **somente quando `activeRole()` é `'presidente'` ou `'tesoureira'`**: chama `PaymentTasksApiService.remove(teamId, task.id)` bloqueando duplo clique (signal de `removingTaskId` desabilitando o botão), aguarda `204` e recarrega a lista `payment-tasks` do servidor antes de remover visualmente o badge — após recarga, linha volta ao estado real (`Pendente`, voltando a mostrar cobrar/baixa conforme papel). Em erro `403`/`500` mostra `<p role="alert">` curto e mantém o badge `'Pago via tarefa'` confirmado.
  - - Botão para abrir o modal de tarefa: renderizar `<button type="button">` com texto visível `'Pagar com tarefa'` (e `aria-label` com nome da pessoa para clareza, `min-height: 44px`) **somente quando** `activeRole()` for `'presidente'` ou `'tesoureira'` E `!rowHasMoneyPaid(row)` E não houver `paymentTaskForRow` ativo E período diário tiver `gameId` persistido (no diário sem jogo persistido, não renderizar ou desabilitar com dica — fixar **desabilitado com `title`/texto de apoio curto `'Confirme o próximo jogo para vincular uma tarefa.'`** ou não renderizar? Melhor **renderizar desabilitado apenas quando fizer sentido**? Para testes claros: não renderizar botão quando não há jogo persistido no diário e exibir uma única dica curta acima da lista quando diário sem jogo persistido — mais limpo). Membro (`activeRole() === 'membro'`) **não vê** `'Pagar com tarefa'`, nem `'Desfazer'`, nem consegue abrir o modal.
  - - Modal montado uma única vez no template de `Rachas` (fora do `@for` das linhas para não renderizar N modais): signal privado `activeTaskTarget = signal<{ rowName: string; targetType: 'member'|'external'; targetId: string } | null>(null)`; passar ao modal `[open]="activeTaskTarget() !== null"`, `[teamId]="teamContext.activeTeamId()!"` (ou string vazia segura sem non-null assertion quando puder ser null: usar `teamContext.activeTeamId() ?? ''`), `[memberName]`, `[targetType]`, `[targetId]` com fallbacks seguros para tipos do modal (verificar `input.required` no `TaskPaymentModal`: se `memberName`/`targetId` são `input.required<string>()`, passar valores com fallback `?? ''` — `input.required` exige binding presente no template, que estará presente sempre com string possivelmente vazia e modal `open=false` não renderiza conteúdo), e `[month]`/`[gameId]` do período vigente (`[month]` em mensal, `[gameId]` em diário, `null` no outro).
  - - Eventos do modal: `(closed)="activeTaskTarget.set(null)"` e `(saved)="onTaskSaved($event)"` — `onTaskSaved` chama `activeTaskTarget.set(null)` e recarrega `PaymentTasksApiService.list` do período atual do servidor antes de refletir o novo badge (sem adicionar o item na mão localmente se quiser recarga — ou atualiza após recarregar; obrigatório fazer reload real e testar com GET retornando a linha confirmada).
  - Testes obrigatórios em arquivo novo `app/src/app/features/rachas/rachas-task-payment.spec.ts` (montando `Rachas` real com `provideHttpClientTesting` e respondendo TODAS as requests disparadas na setup do teste — resumo, members/fees, games/charges, `/externals` e `/payment-tasks` — antes de `httpMock.verify()`). **Proibido editar `app.spec.ts` nesta história** (é dona exclusiva de FUT-36, que fará flush defensivo de `/payment-tasks` em `afterEach` do próprio arquivo). Também podem ser ajustados apenas flushes adicionais em `rachas.spec.ts`/`rachas-app.spec.ts` se necessário. Casos obrigatórios:
  - - Matriz de papéis (`presidente`, `tesoureira`, `membro`): gestão vê `'Pagar com tarefa'` em linha PENDING, `membro` não vê; linha `PAID` não mostra `'Pagar com tarefa'`.
  - - Overlay com tarefa ativa retornada pelo GET: linha exibe `'Pago via tarefa'`, `taskLabel` e nota, NÃO renderiza `<app-charge-button>` nem botão `'Dar baixa'`; e `quantoFalta`/`remainingCents` exibido no resumo **permanece exatamente o mesmo** (inclusive com `monthly-fees` retornando `status: 'PENDING'` para essa pessoa — provar que o texto de `'Quanto falta para pagar a quadra'` não muda antes/depois de confirmar tarefa).
  - - Fluxo completo de confirmação via modal: clicar `'Pagar com tarefa'` abre modal com `targetType`/`targetId` e `month` (mensal) ou `gameId` (diário) corretos → preencher tarefa fixa `'Lavar coletes'` e confirmar → exatamente 1 POST `/payment-tasks` → após 200 o modal fecha e componente faz `GET /payment-tasks` (responder com item persistido) → linha passa a exibir `'Pago via tarefa'` e some cobrar, e `'Quanto falta'` continua idêntico.
  - - Fluxo de `'Desfazer'`: linha com tarefa ativa tem `'Desfazer'` para pres/tes; clicar envia 1 `DELETE` (duplo clique bloqueado), só remove badge após `204` + `GET` atualizado sem item → volta `'Pendente'` e reaparece cobrar para gestão; erro `500` mantém badge e mostra `role="alert"`. `membro` nunca vê `'Desfazer'` em linha com tarefa.
  - - Troca de racha limpa tarefas antigas e carrega período do novo racha (não mostra badge de tarefa de A em linha homônima de B).
  - - Unit tests de `summary/task-overlay.ts` para match de membro vs externo sem colisão de IDs (`targetType` respeitado) e `rowHasMoneyPaid`.
- **Fora de escopo:**
  - Não editar `task-payment/**`, `racha-detail/**`, `charge-button/**`, `create-racha-form/**`, `app.spec.ts` (dono exclusivo de FUT-36 neste lote), `features/jogo/**`, `core/**` nem `gateway/**`.
  - Não alterar `monthly-fees`/`charges` status localmente para fingir PAID em dinheiro nem modificar `remainingCents`/`computeRemainingDailyCents`/`quantoFalta`.
  - Não alterar lógica de timing da trava `settlingUserId` (isso é P3-05 no lote seguinte).
- **Arquivos permitidos:** `app/src/app/features/rachas/rachas.ts`, `rachas.html`, `rachas.css`; `app/src/app/features/rachas/summary/task-overlay.ts` e `task-overlay.spec.ts` (novos; pode re-exportar de `summary/` existente se preciso sem editar cálculos financeiros); `app/src/app/features/rachas/rachas-task-payment.spec.ts` (novo); `app/src/app/features/rachas/rachas.spec.ts` e `rachas-app.spec.ts` (SOMENTE flush adicional de GET `/payment-tasks` em helpers existentes, preservando asserções)
- **Critérios de Aceite verificáveis:**
  - Quitação por tarefa é carregada via `GET /payment-tasks` com `month` no mensal ou `gameId` do próximo jogo persistido no diário (sem chamar `list` com período inválido quando não há jogo diário persistido); tarefa de racha A nunca aparece em racha B.
  - Quando `paymentTaskForRow` encontra item ativo numa linha não paga em dinheiro, a linha mostra `'Pago via tarefa'` (com label da tarefa e nota quando houver), oculta cobrar (`ChargeButton`) e `'Dar baixa'`, enquanto `'Quanto falta para pagar a quadra'`/`remainingCents` continua com o valor financeiro original sem recalcular rateio.
  - Botão `'Pagar com tarefa'` abre `TaskPaymentModal` e existe só para `presidente`/`tesoureira` em linha elegível (membro não vê nem consegue abrir); `(saved)` fecha modal e recarrega as tarefas do servidor antes de atualizar o badge.
  - Botão `'Desfazer'` só para `presidente`/`tesoureira` em linha com `'Pago via tarefa'`, bloqueia duplo clique, chama `DELETE`, só atualiza a linha após resposta real + GET e exibe `role="alert"` mantendo estado em erro.
  - Testes novos e a suite Angular completa (`npm run test:run`) e `npm run build` passam 100% sem tocar `app.spec.ts` nem arquivos proibidos, com touch targets ≥44px e labels acessíveis.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** FUT-19, FUT-29, FUT-32, FUT-34
- **Pode rodar em paralelo com quais IDs:** FUT-36
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-35-integracao-a4-tarefa-na-home-racha.md`. Resumo: Implementar somente FUT-35 em `kimi -w fut-35-home-racha-pagto-tarefa --agent frontend-angular` (após merge prévio de FUT-19, FUT-29, FUT-32, FUT-34 na `main` local). Arquivos permitidos: `app/src/app/features/rachas/rachas.ts`, `rachas.html`, `rachas.css` (e demais listados em Arquivos permitidos). Escopo central: Integração do pagamento mediante tarefa na lista da Home Racha com overlay "Pago via tarefa" isolado do saldo. Critérios de aceite e comandos de teste completos estão na seção FUT-35 acima e no arquivo de prompt.

---

## FUT-36 — Integração final da guia Jogos: `ProximosJogos`, `SortearTimes`, `JogoAvulsos` (mensal), limpeza dos blocos antigos e mocks do shell

- **ID:** `FUT-36`
- **Título:** Integração final da guia Jogos: `ProximosJogos`, `SortearTimes`, `JogoAvulsos` (mensal), limpeza dos blocos antigos e mocks do shell
- **Agente responsável:** `frontend-angular`
- **História:** Como integrante de um racha, quero abrir a guia Jogos e ver direto os próximos jogos com presença no próximo, sorteio de times e avulsos no modo mensal, sem cartões ou formulários antigos duplicados.
- **Contexto (2 linhas):**
  Componentes filhos prontos em subpastas isoladas e mergeadas: `ProximosJogos` (FUT-30, selector `app-proximos-jogos`, output `nextGameChange` emitindo `{ id: string; ... } | null`) e `SortearTimes` (FUT-31, `app-sortear-times`, input `gameId`). O componente `JogoAvulsos` de B5 (frontend de avulsos mensais) é criado **nesta própria FUT-36** na subpasta nova `features/jogo/avulsos/**` (Parte A abaixo) e integrado na Parte B. FUT-20 já removeu `'Primeira vez...'`, renomeou o label da sub-aba e condicionou o form `'Criar jogo da semana'` a `diaria`. Você é dono exclusivo de `app.spec.ts` neste lote.
- **Escopo:**
  - **Parte A — Criar componente `JogoAvulsos` (B5 frontend) em subpasta nova `app/src/app/features/jogo/avulsos/`** (sem tocar outras pastas): arquivos `avulsos.model.ts`, `avulsos-api.service.ts` (`@Service()` + `inject(HttpClient)` + Bearer via `auth.getAccessToken()`), `jogo-avulsos.ts`, `jogo-avulsos.html`, `jogo-avulsos.css` e `jogo-avulsos.spec.ts`.
  - - Tipos locais (`avulsos.model.ts`): `GameAvulso { id: string; gameId: string; name: string; isFirstTime: boolean; amountCents: number; status: 'PENDING' | 'PAID'; paidAt: string | null; createdAt: string }`, `GameAvulsosResponse { avulsos: GameAvulso[] }`, `CreateGameAvulsoInput { name: string; isFirstTime: boolean }`.
  - - `avulsos-api.service.ts`:
  - - `list(teamId: string, gameId: string): Observable<GameAvulso[]>` → `GET /api/teams/${teamId}/games/${gameId}/avulsos` retornando `res.avulsos ?? []`.
  - - `create(teamId: string, gameId: string, input: CreateGameAvulsoInput): Observable<GameAvulso>` → `POST /api/teams/${teamId}/games/${gameId}/avulsos` body `{ name: input.name.trim(), isFirstTime: input.isFirstTime }`.
  - - `settle(teamId: string, avulsoId: string): Observable<unknown>` (ou tipo `SettleGameAvulsoResponse` tipado `{ id, gameId, amountCents, status: 'PAID', paidAt: string }`) → `POST /api/teams/${teamId}/avulsos/${avulsoId}/settle` com body `{}` (e header Bearer).
  - - Componente `JogoAvulsos` (`selector: 'app-jogo-avulsos'`, classe `JogoAvulsos`): inputs `readonly gameId = input.required<string>()` e opcional `readonly startsAt = input<string>('')` (para data da mensagem de cobrança — se vazio, formatar do `referenceDate` carregado ou receber `referenceDate` via input: **melhor input único adicional `readonly referenceDate = input.required<string>()`** — o pai FUT-36 passa `dd/MM/yyyy` ou ISO? `ChargeButton` espera `referenceDate` já formatada `dd/MM/yyyy`! Definir input `referenceDate = input.required<string>()` que o pai passa JÁ formatada `dd/MM/yyyy` do próximo jogo — documentar claramente e usar nos testes com `'15/01/2027'`). Injeta `TeamContext` para `activeTeamId()` e `activeRole()` (para testar fácil pode receber tudo via `TeamContext` mock como em FUT-30).
  - - Guarda de modo: além de o pai só montar no mensal, ler `teamContext.activeTeam()?.paymentFrequency` (helper seguro sem `any`) e se for explicitamente `'diaria'` renderizar nada e não fazer requests.
  - - Carregar `api.list(teamId, gameId)` quando `gameId()` e `activeTeamId()` válidos mudarem (método explícito `reload()` chamado na inicialização/mudança controlada — evitar loop de effect; usar `resource()` com `params` derivados de `[activeTeamId(), gameId()]` que recarrega automaticamente e tem `.reload()` para chamar após ações — padrão já usado em `rachas.ts` com `summaryResource`, funciona bem com `await fixture.whenStable()`; ao usar `resource`, `.reload()` dispara o loader e o estado se atualiza quando a resposta chega).
  - - Botão principal `type="button"` com ícone **`LucideUserPlus`** literal + texto `'Adicionar avulso'` (ou `aria-label` claro, ≥44px): abre modal (`role="dialog"`, `aria-modal="true"`, `aria-labelledby` `'Adicionar avulso ao próximo jogo'`, fechável por botão `'Cancelar'`/`'Fechar'`). Conteúdo do modal: form Signal Forms com model `signal({ name: '', isFirstTime: false })` + `form` com validações `required` em `name` e tamanho do nome trimado entre 2 e 80 chars (usar `minLength`/`maxLength` do schema após validação ou validator customizado com `.trim().length` — aceitar nomes com espaços externos mas validar trimmed: usar validator que confere `value().trim().length` entre 2 e 80; testar `' Jo '` válido envia `'Jo'`? `' Jo '` trim `'Jo'` tem 2 chars — aceito; `' J '` trim 1 char → inválido); checkbox `<input id="avulso-first-time" type="checkbox" [formField]="avulsoForm.isFirstTime" />` com `<label>` `'É a primeira vez jogando'`; texto de acolhimento visível dentro do modal sempre ou quando `isFirstTime` true — fixar: mostrar parágrafo amigável de acolhimento (ex.: `'Acolhimento: lembre de explicar o horário de chegada, chuteira de solado de borracha e que todas as pessoas jogam junto.'`) **quando `avulsoForm.isFirstTime` true (ou checkbox marcada)**, sem disparar WhatsApp nem cadastro de conta.
  - - Submit do modal via `submit(avulsoForm, { action: async ... })` (padrão Signal Forms do projeto): chama `api.create`, protege duplo clique com signal `creating`, em `201` reseta model `{ name: '', isFirstTime: false }`, recarrega a lista `avulsos` do servidor (`.reload()` + aguardar/ou recarga explícita garantindo atualização após resposta) e fecha o modal (ou fecha após reload; testar que lista atualizada exibe o novo nome vindo do GET seguinte — sem inventar na mão sem buscar). Em erro (`409` `AVULSO_EXISTS`/`LIST_CLOSED`, `422` `AVULSO_ONLY_MONTHLY`, `500`): extrair mensagem do envelope `{ error: { message } }` com type guard `unknown` (fallback `'Não foi possível adicionar o avulso.'`) em `<p role="alert">` dentro do modal, mantendo dados digitados e NÃO fechando/fingindo sucesso.
  - - Lista de avulsos renderizada (`<ul>`): cada `<li>` mostra nome, selo **`1ª vez`** quando `isFirstTime` true, valor individual formatado BRL (`Intl.NumberFormat` BRL de `amountCents / 100`), badge `'Pendente'`/`'Pago'` conforme `status`, e ações à direita:
  - - Reutilizar **read-only** `<app-charge-button>` importando `ChargeButton` de `app/src/app/features/rachas/charge-button/charge-button` (identificador literal no `imports`, sem editar `charge-button/**`) passando `[memberName]="item.name"`, `[referenceDate]="referenceDate()"` e `[amountCents]="item.amountCents"`, renderizado **somente quando `item.status === 'PENDING'` E `activeRole()` é `'presidente'` ou `'tesoureira'`**.
  - - Botão `'Dar baixa'` (`type="button"`, ≥44px) renderizado **somente quando `item.status === 'PENDING'` E (`activeRole()` `'presidente'` OU `'tesoureira'`)** (os dois papéis podem dar baixa em avulso — regra específica confirmada pelo usuário). Com proteção de duplo clique (`settlingId` signal desabilitando botões enquanto pendente), chama `api.settle`, e **só reflete `'Pago'`/some botões após recarregar o `GET` real de avulsos do servidor** (sem marcar `PAID` localmente antes do reload — pode manter signal local de recarga aguardada ou chamar `reload()` explícito com promise/async loader para aguardar a resposta real do GET antes de encerrar estado `settling`; preferir **loader explícito async com `firstValueFrom` e signals `avulsos`/`loading`/`loadError`** em vez de `resource` neste componente, para aguardar de forma determinística `await` do POST e depois `await` do GET antes de limpar `settlingId` — assim também resolve a classe de bug do P3-05 desde o nascimento!). Em erro `403`/`500` exibir `<p role="alert">` e manter `Pendente` após recarregar estado real.
  - - Estados `loading` (`role="status"`) e `loadError` (`role="alert"` + `'Tentar novamente'`) e vazio (`'Nenhum avulso adicionado ainda.'`).
  - - Testes próprios `jogo-avulsos.spec.ts` (DOM real + `HttpTestingController`): renderiza lista e badge `1ª vez`; `paymentFrequency: 'diaria'` não renderiza nem faz HTTP; abrir modal valida nome (2..80 trimmed) sem POST inválido; marcar `isFirstTime` mostra texto de acolhimento e envia `isFirstTime: true` no POST; `201` dispara novo GET e exibe nome vindo do servidor; `409` exibe `role="alert"` e mantém modal aberto; matriz RBAC (presidente e tesoureira veem cobrar+`'Dar baixa'` em PENDING e membro não vê nenhum dos dois; PAID não mostra ações); `'Dar baixa'` por presidente E por tesoureira faz POST 1x com duplo clique e só vira `'Pago'` depois do GET atualizado; erro `403` mantém `Pendente`.
  - **Parte B — Integrar na feature `Jogo` (`app/src/app/features/jogo/jogo.ts`, `jogo.html`, `jogo.css` e specs da raiz):**
  - - Ler `jogo.ts` e `jogo.html` atuais (já passaram por FUT-20). Importar identificadores literais `ProximosJogos`, `SortearTimes` e `JogoAvulsos` no `imports` do componente `Jogo` (e remover imports de componentes/diretivas Lucide que ficarem sem uso no template, cuidando para não remover os usados por blocos que permanecem).
  - - Substituir o **card único antigo (`article.game-card`) + painel antigo `'Sua presença'`** (linhas ~19-80 de `jogo.html` original: card de jogo único e seção `presence-title`) por `<app-proximos-jogos (nextGameChange)="onNextGameChange($event)" />` dentro do bloco onde há racha ativo. Implementar em `Jogo` signal privado `nextPersistedGame = signal<{ id: string; startsAt: string } | null>(null)` e handler `onNextGameChange(g: { id: string; startsAt: string } | null)` fazendo `.set(g ? { id: g.id, startsAt: g.startsAt } : null)` — tipar o parâmetro de forma estrutural mínima `{ id: string; startsAt: string } | null` (qualquer `NextGameInfo` com esses campos casa estruturalmente em TS, sem import circular nem `any`). Atualizar texto do kicker/cabeçalho `'Jogo desta semana'` para `'Próximos jogos'` se ainda existir (sem alterar `<h1>` do nome do racha).
  - - Na região do próximo jogo, logo abaixo de `<app-proximos-jogos>`, renderizar os componentes auxiliares **somente quando houver próximo jogo persistido** (`@if (nextPersistedGame(); as next) { ... }`):
  - - `<app-sortear-times [gameId]="next.id" />` (sempre que `next` existir — mensal e diário, restringido no diário a jogo persistido naturalmente porque `next` é persistido).
  - - `<app-jogo-avulsos [gameId]="next.id" [referenceDate]="formatDateOnlyBr(next.startsAt)" />` **somente quando `activeTeam()?.paymentFrequency === 'mensal'`** (helper local `formatDateOnlyBr` retornando `dd/MM/yyyy` com `Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric' })`).
  - - Section `'Confirmadas'` (bloco que lista `current.confirmed`): **não duplicar o jogo antigo** — como removemos `current` card antigo acima, substituir por uma lista read-only de confirmados do próximo jogo persistido (`@if (nextPersistedGame(); as next)` buscar detalhe? Para evitar duplicar chamadas e complexidade de `resource` no pai, opção simples e limpa: **remover a antiga section `'Confirmadas'` completa da página** — a confirmação/lista já é exposta nos cards de `ProximosJogos` (`confirmedCount`) e o sorteio/avulsos cobrem gestão — MAS preservar a funcionalidade de convidada do diário: o usuário pediu para manter no diário o form de criação e regra de diário onde todos dividem rateio. O form inline `'Levar convidada (sem conta)'` existente estava dentro de `'Confirmadas'`; se removermos a section inteira, perdemos convidada inline no diário. **Escolha limpa e coerente:** manter uma section compacta `'Participantes confirmados'` alimentada por um `resource`/loader simples do detalhe `GET .../games/{next.id}` (ou usar o primeiro card de dados já disponível? Pai não tem o objeto `Game` completo no output `NextGameInfo` — pode buscar `GET /games/{id}` com `httpResource` reagindo a `nextPersistedGame()?.id`, ou **simplificar mais**: mover o form inline `'Levar convidada'` do diário para logo abaixo de `proximos-jogos` em diário usando `nextPersistedGame()` como alvo do `POST .../games/{id}/rsvp` existente `onAddGuestSubmit` adaptado para usar `nextPersistedGame()?.id` em vez de `game()?.id`!). Escolher esta última: `Jogo` mantém a lógica existente de `guestForm`/`onAddGuestSubmit` (do form inline de convidada) adaptada para postar no `nextPersistedGame()?.id` e recarregar dados, renderizando esse form `'Levar convidada (sem conta)'` **apenas quando `paymentFrequency !== 'mensal'`** e `nextPersistedGame()` não-nulo (em mensal fica totalmente ausente do DOM — testar `querySelector('.guest-form') === null` e texto `'Levar convidada'` ausente no mensal). Se preferir manter também lista de nomes confirmados no diário, pode manter lista simples vinda de GET detalhe, mas sem duplicar botões `'Vou jogar'`/`'Não vou'` antigos.
  - - Manter a section/form `'Criar jogo da semana'` e botão `'Nova data'` conforme FUT-20 (somente `diaria`), garantindo que estados vazios antigos do `else` de `!game()` antigo não mostrem textos confusos tipo `'Nenhum jogo agendado... Crie o jogo...'` competindo com `ProximosJogos` — limpar branches mortos referentes a `game()` antigo quando os componentes novos cobrem a listagem, preservando o form de criação manual do diário (ligado a `paymentFrequency !== 'mensal'` e `showCreateForm()`/sempre visível conforme FUT-20 — **não alterar a condição de FUT-20 de exibição do form diário**, apenas garantir que não quebre quando `game()` do `gamesResource` antigo for null).
  - - Limpar código morto em `jogo.ts` (`game-card` antigo não usado, `sendOwnRsvp` antigo se só servia ao painel removido, `presenceForm`/`isFirstTime` próprio antigo se sem uso — **mas** `firstTimeCount`/goalMessage só se referenciados em template antigo removido; remover getters/signals privados que ficarem órfãos para `npm run build` strict não reclamar, preservando `createForm`, `onCreateSubmit`, `showCreateForm`, `openCreateForm`, `closeCreateForm`, `formatBRL`, `parseRentAmountToCents` e `guestForm`/`onAddGuestSubmit` no diário).
  - Atualizar `jogo.spec.ts`, `jogo-create.spec.ts` e **`app/src/app/app.spec.ts`**:
  - - `jogo.spec.ts`/`jogo-create.spec.ts`: reescrever/adaptar testes que assertavam card antigo `'Sua presença'`/`'Vou jogar'` ou welcome removida para o novo layout integrado: mensal mostra `<app-proximos-jogos>` + `<app-sortear-times>` quando houver jogo persistido + `<app-jogo-avulsos>` (e **não** mostra form inline convidada nem `'Criar jogo da semana'`); diário mostra `<app-proximos-jogos>` + `<app-sortear-times>` e form inline convidada quando próximo persistido, sem `<app-jogo-avulsos>` e mantendo form `'Criar jogo da semana'`. Responder mocks HTTP dos filhos em `jogo.spec.ts` (`POST /games/ensure-next` → `{ games: [...] }`, `GET /games?upcoming=true`, `GET .../avulsos` → `{ avulsos: [] }` etc.) garantindo `httpMock.verify()` limpo.
  - - **`app.spec.ts` (dono exclusivo neste lote):** além de ajustar mocks de chamadas novas de `Jogo`/`Rachas` quando a sub-aba for aberta nos testes, implementar nos helpers/`afterEach` de `app.spec.ts` um **fallback genérico de mocks HTTP** que responda corretamente e de forma determinística chamadas residuais disparadas por componentes da Home ANTES de `httpMock.verify()` — especificamente: qualquer `GET .../payment-tasks` pendente → `200 { items: [] }`, `GET .../externals` pendente → `200 { externals: [] }`, `POST .../games/ensure-next` pendente → `200 { games: [] }`, `GET .../avulsos` pendente → `200 { avulsos: [] }` (cuidando de não responder duas vezes a mesma request já flushed nos testes — usar `httpMock.match(...)` e flushar apenas `req.cancelled === false`/requests ainda abertas, ou usar `httpMock.match` com predicado e responder nos casos onde o teste não esperou especificamente aquela chamada). Implementar com cuidado para **não engolir falhas de testes que assertam `expectOne` em chamadas específicas**: só fazer esse flush de limpeza no `afterEach` imediatamente antes de `httpMock.verify()` (para requests sobrando de efeitos/reloads assíncronos reais que o teste já concluiu suas asserções principais). Assim FUT-35 mergeando em paralelo também encontra `app.spec.ts` capaz de absorver o GET `payment-tasks` de `Rachas` no `afterEach`!
- **Fora de escopo:**
  - Não editar subpastas de componentes filhos `proximos-jogos/**`, `sortear-times/**` nem `features/rachas/**` (exceto nada — FUT-35 é paralela e dona de `rachas.*`; em `jogo/avulsos/**` você pode criar tudo novo).
  - Não editar `gateway/**`, `core/**` nem adicionar `provideRouter`/`ngModel`/`any`.
  - Não criar sorteio com persistência nem adicionar avulsos no racha diário por B5.
- **Arquivos permitidos:** `app/src/app/features/jogo/avulsos/**` (pasta nova criada nesta história); `app/src/app/features/jogo/jogo.ts`, `jogo.html`, `jogo.css`, `jogo.spec.ts`, `jogo-create.spec.ts` (e specs existentes diretamente na raiz de `features/jogo/`); `app/src/app/app.spec.ts` (mocks/flush HTTP dos componentes da Home e flush defensivo pré-`verify()` para `/payment-tasks`, `/externals`, `/ensure-next`, `/avulsos`)
- **Critérios de Aceite verificáveis:**
  - `JogoAvulsos` (`app-jogo-avulsos`) implementa B5 completo: botão com `LucideUserPlus` abre modal Signal Forms (nome 2–80 trimado + checkbox `'É a primeira vez jogando'` com mensagem de acolhimento quando marcada, sem WhatsApp automático nem criação de conta), POST cria avulso e GET recarrega do servidor; lista mostra nome, selo `1ª vez`, valor BRL e badge Pendente/Pago.
  - No `JogoAvulsos`, cobrar (`ChargeButton` com `HandCoins`) e `'Dar baixa'` aparecem em linha `PENDING` **somente para `presidente` ou `tesoureira`** (membro não vê nenhum; PAID não mostra); `'Dar baixa'` por presidente e por tesoureira bloqueia duplo clique, espera POST e recarrega GET real antes de virar `'Pago'`, com `role="alert"` e status mantido em erro. Quando `paymentFrequency` é `'diaria'`, componente não renderiza nem faz requests.
  - Na guia `Jogos`: `<app-proximos-jogos>` substitui o card único antigo e o painel `'Sua presença'`; `<app-sortear-times>` aparece para o próximo jogo persistido em qualquer periodicidade; `<app-jogo-avulsos>` só aparece em mensal e para próximo jogo persistido; form inline `'Levar convidada'` fica ausente no mensal e funcional no diário para próximo jogo persistido; `'Criar jogo da semana'` continua só no diário e `'Primeira vez jogando com a gente'` continua ausente nos dois.
  - `app.spec.ts` tem mocks para as novas rotas e o flush defensivo em `afterEach` antes de `httpMock.verify()` (não quebrando `expectOne` nem mascarando falhas de asserções reais), de modo que `npm run test:run` passa 100% inclusive quando combinado com o overlay de `payment-tasks` de FUT-35 na branch integrada.
  - `cd app && npm run test:run` e `cd app && npm run build` passam 100%, sem `any`/`ngModel`/emoji, ícones Lucide literais, botões ≥44px e sem scroll horizontal a 375px.
- **Comando de teste:** `cd app && npm run test:run && cd app && npm run build`
- **Depende de:** FUT-20, FUT-27, FUT-30, FUT-31, FUT-34
- **Pode rodar em paralelo com quais IDs:** FUT-35
- **Prompt do agente:** arquivo completo `docs/arch/issues/fut-36-integracao-final-guia-jogos.md`. Resumo: Implementar somente FUT-36 em `kimi -w fut-36-jogos-integracao --agent frontend-angular` (após merge prévio de FUT-20, FUT-27, FUT-30, FUT-31, FUT-34 na `main` local). Arquivos permitidos: `app/src/app/features/jogo/avulsos/**` (pasta nova criada nesta história) (e demais listados em Arquivos permitidos). Escopo central: Integração final da guia Jogos: `ProximosJogos`, `SortearTimes`, `JogoAvulsos` (mensal), limpeza dos blocos antigos e mocks do shell. Critérios de aceite e comandos de teste completos estão na seção FUT-36 acima e no arquivo de prompt.

---

## Issues de P3 — formato, evidências e índice individual (C3)

Não existe `.github/ISSUE_TEMPLATE` no repo e `gh` CLI não está instalado; formato confirmado pelo usuário: **1 arquivo individual por P3 em `docs/arch/issues/p3-XX-*.md`** com ID, título, severidade, descrição, passos de reprodução numerados, comportamento atual vs esperado, critérios de aceite, arquivos permitidos, comando de teste e prompt do agente. Abaixo o índice e o resumo; reprodução e prompt completos estão em cada arquivo.

### 5 P3 confirmados presentes em `main` (`87c14c6`) — arquivos criados

| ID | Título | Severidade | Agente | Arquivo individual | Como entra na execução (sem duplicar nem conflitar) |
|---|---|---|---|---|---|
| `P3-01` | 401 em `/api/**` cai em erro genérico sem tentar refresh de token | P3 | `frontend-angular` | `docs/arch/issues/p3-01-401-api-sem-refresh.md` | Absorvida por **FUT-23** (correção incluída nos critérios da história; arquivo individual tem prompt para execução isolada APENAS antes da FUT-23, nunca em paralelo) |
| `P3-02` | `paidCents` de `monthly-fees` omite mensalidade paga de quem saiu do time | P3 | `go-developer` | `docs/arch/issues/p3-02-paidcents-omite-ex-membro.md` | Absorvida por **FUT-24** (correção incluída nos critérios da história; arquivo individual tem prompt para execução isolada APENAS antes da FUT-24, nunca em paralelo) |
| `P3-03` | OpenAPI documenta resposta `422` em settle de mensalidade que o backend nunca emite | P3 | `go-developer` | `docs/arch/issues/p3-03-openapi-422-settle-sem-uso.md` | Absorvida por **FUT-19** (correção incluída nos critérios da história; arquivo individual tem prompt para execução isolada APENAS antes da FUT-19, nunca em paralelo) |
| `P3-04` | Erro de validação de `paymentDueDay` aparece sem `.touched()` no formulário de criar racha | P3 | `frontend-angular` | `docs/arch/issues/p3-04-paymentdueday-erro-sem-touched.md` | Absorvida por **FUT-33** (correção incluída nos critérios da história; arquivo individual tem prompt para execução isolada APENAS antes da FUT-33, nunca em paralelo) |
| `P3-05` | Trava `settlingUserId` é liberada antes do GET de recarga da baixa terminar | P3 | `frontend-angular` | `docs/arch/issues/p3-05-trava-settling-reload.md` | **Sessão própria no Lote 5** (após merge de FUT-34 e FUT-35; prompt completo no próprio arquivo) |

### Resumo de cada P3 (reprodução e campos completos nos arquivos)

#### P3-01 — 401 em `/api/**` cai em erro genérico sem tentar refresh de token
- **Origem validada:** Parecer de `qa-reviewer` (`agent-0`) na revisão da FUT-02, sessão Kimi `session_cbe1da84-3869-4132-8471-5326b02372df` em `2026-12-28 10:25:27` (logs `agents/agent-0/wire.jsonl`, `agents/main/tasks/agent-g1fy6gp4/output.log`). Texto original do parecer: `[P3] 401 sem refresh em /api — app/src/app/core/team/team-api.service.ts:22-25: token expirado gera 401 e cai direto na mensagem de erro genérica sem tentar auth.refresh(). Correção: capturar 401 no serviço, chamar this.auth.refresh() e repetir a requisição uma vez.`
- **Comportamento atual:** `app/src/app/core/auth/auth.interceptor.ts:18-21` define `isProtectedAuthRoute = path.startsWith('/auth/') && ...` e faz `if (!isProtectedAuthRoute) return next(req);`. `app/src/app/core/team/team-api.service.ts:22-25` só monta `Authorization: Bearer ${auth.getAccessToken()}` manualmente sem tratar 401.
- **Passos de reprodução (resumo):** Autenticar no app (ou configurar tokens de teste com `accessToken` expirado/inválido e `refreshToken` válido em `STORAGE_KEYS.authTokens`). → Abrir uma tela que chama `/api/...` (ex.: Home → aba Racha, que chama `GET /api/teams` e `GET /api/teams/{id}/...`). → Observar a sequência de requisições HTTP: ocorre `GET /api/...` com Bearer expirado → API responde `401 UNAUTHORIZED` (`"Sessão inválida ou expirada."`). → Verificar se o cliente chama `POST /auth/refresh`: hoje NÃO chama — a feature mostra seu estado de erro genérico (`Não foi possível carregar...`) mesmo tendo refresh token válido.
- **Comportamento esperado:** Requisições `/api/**` passam pelo tratamento centralizado do interceptor: anexam/atualizam `Authorization: Bearer`, e em `401` (não repetida ainda) acionam `AuthService.refresh()` single-flight e repetem a requisição original 1 vez com o novo token. Só limpam a sessão e voltam ao `<app-login/>` (com aviso de sessão expirada, conforme C2) se o refresh falhar ou a repetição continuar 401.
- **Arquivo da issue:** `docs/arch/issues/p3-01-401-api-sem-refresh.md`

#### P3-02 — `paidCents` de `monthly-fees` omite mensalidade paga de quem saiu do time
- **Origem validada:** Parecer de `qa-reviewer` standalone na re-revisão da FUT-14 (worktree `fut-14-test-schema-isolation`, commit `0669d6e`), sessão `session_33855eb1-3a51-41a6-a8bb-4dd6d414d405` em `2026-12-29 04:44:28`, preservado em `.squad-logs/squad-qa-reviewer-1798530209.log`. Nunca chegou ao orquestrador porque a orquestração leu apenas `tail -n 6` do log e fez merge `667b41f` 5s depois. Texto original: `P3 (não bloqueia): gateway/internal/fees/repository.go:113-130 — paidCents soma apenas membros atuais do LEFT JOIN; se um membro que já pagou sair do time no mês, o valor pago dele deixa de entrar em paidCents — correção sugerida: calcular paidCents via subquery SUM(amount_cents) em monthly_fees filtrada por team_id/reference_month/status='PAID'.`
- **Comportamento atual:** `gateway/internal/fees/repository.go:110-116` parte de `memberships m` com `LEFT JOIN monthly_fees` e `:127-130` acumula `res.PaidCents` iterando apenas os itens desse JOIN; `:137` calcula `RemainingCents` sobre esse valor incompleto.
- **Passos de reprodução (resumo):** Com Postgres de teste (`TEST_DATABASE_URL`), criar time mensal e membros A (tesoureira) e B; gerar as mensalidades do mês. → Dar baixa manual (`POST .../monthly-fees/{B}/settle`) na mensalidade de B → `paidCents` passa a incluir `amount_cents` de B. → Remover a linha de B em `memberships` direto via SQL (`DELETE FROM memberships WHERE team_id=$1 AND user_id=$2`). → Chamar de novo `GET .../monthly-fees` e observar `paidCents` e `remainingCents`.
- **Comportamento esperado:** `paidCents` reflete `COALESCE(SUM(amount_cents), 0)` de todas as linhas `monthly_fees` com `status = 'PAID'` para aquele `(team_id, reference_month)`, independentemente de a pessoa continuar ou não em `memberships` (e idem para `fees`/histórico não sumir silenciosamente — no mínimo o total `paidCents`/`remainingCents` deve ser calculado direto da tabela `monthly_fees`).
- **Arquivo da issue:** `docs/arch/issues/p3-02-paidcents-omite-ex-membro.md`

#### P3-03 — OpenAPI documenta resposta `422` em settle de mensalidade que o backend nunca emite
- **Origem validada:** Parecer de `qa-reviewer` standalone na branch `fut-13-periodicidade-base`, sessão `session_d87cf783-acab-4d73-852c-5976ca74ee53` em `2026-12-28 22:29:43` (também em `bash-abnd4q35/output.log` e `.squad-logs/squad-qa-reviewer-1798507725.log`). Texto original: `P3 (recomendação, não bloqueia): docs/arch/openapi-slice1.yaml:332 — POST .../settle documenta resposta 422 sem cenário de uso definido na spec (poderia restringir a 400); remover ou justificar em FUT-14.` Não foi removido nem justificado em FUT-14.
- **Comportamento atual:** `docs/arch/openapi-slice1.yaml:360` (posição atual em `main` `87c14c6`; era `:332` na época da FUT-13) contém `"422": { $ref: "#/components/responses/Unprocessable" }` dentro de `POST /api/teams/{teamId}/monthly-fees/{userId}/settle`. Em `gateway/internal/fees/service.go` e `handler.go` os erros de entrada retornam apenas `400`.
- **Passos de reprodução (resumo):** Ler em `docs/arch/openapi-slice1.yaml` (bloco atual por volta da linha 360) a lista `responses` de `/api/teams/{teamId}/monthly-fees/{userId}/settle`: contém `"422": { $ref: "#/components/responses/Unprocessable" }`. → Buscar em `gateway/internal/fees/` o código de status `422` / `http.StatusUnprocessableEntity`: `service.go` e `handler.go` retornam `400` para parâmetro inválido e `403` para papel — nenhum fluxo de negócio retorna `422`. → Confirmar via chamada real/teste com `month: "mês-errado"` ao endpoint: resposta HTTP é `400`, não `422`.
- **Comportamento esperado:** OpenAPI para esse `settle` documenta exatamente os códigos HTTP emitidos pelo backend (`200`, `400`, `401`, `403`, `404`), sem `422` órfão (ou com cenário real — como não há cenário, remover `422`).
- **Arquivo da issue:** `docs/arch/issues/p3-03-openapi-422-settle-sem-uso.md`

#### P3-04 — Erro de validação de `paymentDueDay` aparece sem `.touched()` no formulário de criar racha
- **Origem validada:** Parecer de `qa-reviewer` standalone na branch `fut-15-form-periodicidade` (`8941cfd`), sessão `session_e8d9f3af-2444-4b2c-92b7-c96a6c5bad47` em `2026-12-29 04:26:25` (também em `bash-jxxk7im1/output.log` e `.squad-logs/squad-qa-reviewer-1798528986.log`). Texto original: `P3: create-racha-form.html:25 exibe o erro com .invalid() sem .touched() (diverge do padrão de name/rentAmount nas linhas 6/55). Correção: usar createForm.paymentDueDay().touched() && createForm.paymentDueDay().invalid() (após marcar touched no submit)... Não bloqueia (default '10' é válido e os testes passam).`
- **Comportamento atual:** `app/src/app/features/rachas/create-racha-form/create-racha-form.html:25` contém `@if (createForm.paymentDueDay().invalid()) {`, divergindo de `:6` e `:55` que usam `.touched() && .invalid()`.
- **Passos de reprodução (resumo):** Renderizar `<app-create-racha-form>` e selecionar Periodicidade = `'Mensal'` (`paymentFrequency = 'mensal'`). → Localizar o input `#team-payment-due-day` (default `'10'`). → Limpar o valor ou digitar `'0'`/`'29'` disparando apenas evento `input` (sem `blur`/`focusout` e sem clicar em submit). → Observar que `.field-error` já está visível no DOM imediatamente durante a edição, enquanto `name`/`rentAmount` só mostram após touched.
- **Comportamento esperado:** Erro de `paymentDueDay` só é renderizado quando `createForm.paymentDueDay().touched() && createForm.paymentDueDay().invalid()`, e uma tentativa de submit inválido marca o campo/form touched para que a mensagem apareça e o POST seja bloqueado.
- **Arquivo da issue:** `docs/arch/issues/p3-04-paymentdueday-erro-sem-touched.md`

#### P3-05 — Trava `settlingUserId` é liberada antes do GET de recarga da baixa terminar
- **Origem validada:** Parecer de `qa-reviewer` standalone na branch `fut-18-cobranca-integracao-home` (`017ae2b`), sessão `session_ab015da0-74e7-4f14-a000-ed4d097d35aa` em `2026-12-29 05:13:51` (`bash-vzoyqadt/output.log` e `.squad-logs/squad-qa-reviewer-1798531839.log`). Também consta no resumo final do orquestrador em `session_3e9c78e5-d1ad-4474-9bf6-d240f8e378a7` (`2026-12-29 06:49:05`): 'na FUT-18, a trava settlingUserId é liberada antes do GET de recarga terminar (rachas.ts:162, mitigado pela idempotência do POST no backend)'. Texto original do parecer: `P3 — rachas.ts:162-166: settlingUserId volta a null logo após summaryResource.reload() (antes do GET terminar), reabilitando botões das demais linhas durante a recarga; sugestão: manter a trava até o reload concluir (não bloqueia: POST de baixa é idempotente no backend).`
- **Comportamento atual:** `app/src/app/features/rachas/rachas.ts:162-167` (posição em `main` `87c14c6`; linhas exatas devem ser relidas pois FUT-34/35 podem ter deslocado algumas linhas) executa `this.summaryResource.reload();` dentro do `try` e `this.settlingUserIdState.set(null)` em `finally` assim que o POST resolve, sem esperar o GET do resource concluir. `rachas.html` usa `[disabled]="settlingUserId() !== null"` no botão de baixa.
- **Passos de reprodução (resumo):** Autenticar como `tesoureira` de racha `mensal` com pelo menos 2 membros `PENDING` (A e B) e abrir aba Racha da Home. → Em teste com `HttpTestingController` (ou DevTools com network throttling): clicar `'Dar baixa'` na linha de A. → Responder `200` ao `POST /api/teams/{teamId}/monthly-fees/{userIdA}/settle`, e NÃO responder imediatamente o `GET /api/teams/{teamId}/monthly-fees` subsequente de recarga (deixá-lo pendente). → Inspecionar os botões `'Dar baixa'` no DOM nesse instante: hoje estão com `disabled === false` (trava liberada antes do GET terminar).
- **Comportamento esperado:** A trava visual da baixa permanece ativa (`settlingUserId()` não-nulo ou flag equivalente de recarga mantendo todos os botões `'Dar baixa'` desabilitados) até que a recarga GET pós-baixa realmente conclua com a resposta nova do servidor (ou falhe com tratamento de erro). Só depois disso a linha reflete o estado do servidor e os botões são reabilitados (as linhas agora `PAID` já não exibem botão).
- **Arquivo da issue:** `docs/arch/issues/p3-05-trava-settling-reload.md`


---

# Incremento Lote 6 — Racha Mensal, Agenda Multi-dia e Contabilidade (FUT-37 a FUT-52)

Incremento de **refatoração da criação/configuração do racha mensal, agenda multi-dia, conta mensal da quadra e livro de auditoria**, definido em sessão de **brainstorm e planejamento em 2026-12-31** (**sem implementação de código nesta sessão**), após FUT-01..FUT-36 (Lotes 1 a 5) presentes na `main`.

- **Spike / plano consolidado para o Tech Lead:** `docs/arch/PLANO-LOTE6.md` (FATOs verificados no código, todas as decisões do usuário, DDL completo da migration 007, delta OpenAPI 3.0 exato, fórmulas, matriz RBAC, consistência de saldo/concorrência, rastreabilidade e divergências).
- **Prompts completos autocontidos por história:** `docs/arch/issues/fut-37-contrato-openapi-migration007-team.md` até `docs/arch/issues/fut-52-jogo-agenda-multidia.md` (arquivo individual referenciado em cada história abaixo). Use em sessão NOVA com `kimi -w <worktree> --agent <agente>`, `/model` = **K3.2 Flash** e `/effort` = **`high`** (sem subagentes).
- **Economia de tokens nas sessões de agente:** cada prompt individual já contém escopo, fora de escopo, regras do papel, contratos HTTP, CAs e comandos completos, e manda o agente **NÃO ler `docs/mvp/BACKLOG.md`** nem cronogramas inteiros nem varrer o repo — apenas `app/AGENTS.md` + `app/README.md` (no FE), trechos localizados do OpenAPI e os arquivos de código permitidos.

## Dúvidas do brainstorm respondidas (decisões do usuário)

Todas as 12 perguntas obrigatórias e os pontos de borda foram perguntados antes de gerar as histórias e respondidos pelo usuário (registro integral na seção 2 de `docs/arch/PLANO-LOTE6.md`):

1. **Primeiro vencimento:** criado exatamente no dia X → **hoje**; mês sem o dia X → **último dia do mês**. `paymentDueDay` liberado para **1..31**.
2. **Multi-dias e custo:** mensalidade única cobre **todos** os dias selecionados **sem custo adicional**; engatilhamento (`ensure-next`) considera todos os `weekdays` (mínimo de 3 datas totais futuras intercaladas quando houver múltiplos dias, preservando janela single-day atual).
3. **Mudança de tipo (mensal ↔ diária):** **não** edita in-place — cria **novo racha derivado B** (`POST /api/teams/{teamId}/switch-frequency`, só `presidente`), com nome `"Mensal - "`/`"Diária - "` + nome-base limpo. A original vira `"Antigo - "` + nome-base e fica **travada (`locked_at`) em somente leitura** com todo o histórico. Só pode haver **1 derivado por A** (`UNIQUE origin_team_id`) e **B não pode gerar outro derivado**. Membros (mesmos papéis) e externos ativos são copiados automaticamente. Saldo `S` do Caixa de A é transferido para B (`transfer_out` `-S` em A e `transfer_in` `+S` em B: saldo de A zera e B recebe `S`, sem apagar extrato nem `monthly_fees`). Virada diária→mensal exige os campos mensais obrigatórios. Editar `expectedMembers`, `paymentDueDay` e `weekdays` diretamente (sem trocar periodicidade) edita o próprio racha (só pres) para o futuro.
4. **Alteração de valor no ciclo:** modal **pergunta** `applyToCurrentMonth` (default `false`) com **aviso bem destacado** de que altera cobranças em aberto da competência atual e reflexo no resumo do Caixa. Quando `true`: atualiza **apenas `PENDING`** da competência atual (`monthly_fees` para mensalidade individual; `venue_monthly_accounts` para mensal da quadra); **`PAID` e `ledger_entries` não são reescritos**. Avulso novo valor vale para novos avulsos; diária/aluguel para jogos/rateios novos. Log grava flag de aplicação e mês.
5. **Mensalista externo (sem app):** mesmo comportamento contábil de um membro (mesmo `memberMonthlyFeeCents` cheio), adicionado por **qualquer membro**; **baixa e estorno só por presidente e tesoureiro**; aparece na lista com selo Externo e `role = null`.
6. **Estorno:** mesmo RBAC da baixa (**presidente e tesoureiro**); é baixa equivocada a corrigir → lançamento **`reversal` de sinal oposto** com `reverses_entry_id` (append-only, devolve/retira o saldo corretamente no Caixa), mensalidade/conta volta para `PENDING` (`paidAt: null`); duplo estorno `409`; entra no log com username do ator.
7. **Quadra × participantes, cores e múltiplas em aberto:** separar **`rentAmountCents` (valor mensal da quadra)** de **`memberMonthlyFeeCents` (mensalidade individual igual para todos)**. A **mensalidade da quadra** (`venue_monthly_accounts`) é a conta mais importante e fica em **destaque no card Vencimento da Home Racha**; **"Pagar racha"** (pres/tes) dá baixa nela registrando **débito** (`venue_payment` negativo) no Caixa. **Cores:** vencida = **vermelho**, em aberto (a vencer) = **azul**, paga = **verde** (decisão do usuário, substitui o "azul se pago" do enunciado original). Com 2+ vencidas mostra a **mais antiga + contador** de vencidas. No carregamento mostra a próxima não paga (`highlight` = mais antiga `PENDING`); após pagar fica verde e no próximo load aparece a próxima não paga.
8. **Log no Caixa (livro contábil simples, append-only):** `team_finance_logs` (só INSERT/SELECT), campos data/hora, ator (`actorUserId` + **`actorUsername`** snapshot de quem apertou o botão), ação/campo, `oldValue`, `newValue`, motivo (`note`), `referenceMonth` e `appliedCurrentCompetence`. Registra **mudanças de valores/config E baixas/estornos**. Todos os membros do racha podem ler; na UI é section **somente leitura sem nenhum botão/link/interação** (últimas 50, sem paginação).
9. **`modality` (tipo de racha):** enum fixo **`society` (default pré-selecionado), `futsal`, `varzea`, `outros`**, zero texto livre (`teams.modality` default `'society'`, distinto de `kind`). Labels: `Society`, `Futsal`, `Várzea`, `Outros`. Sem filtros novos.
10. **"Valor por membro":** remover card e exibição **somente no mensal**; no **diário** card e rateio permanecem intactos. `baseAmountCents` continua no JSON da API.
11. **Permissões:** baixa/estorno (mensalidades e conta quadra) = **presidente e tesoureiro**; mudança de periodicidade (derivação) = **somente presidente**; valores por campo: **`memberMonthlyFeeCents` = pres + tes**, **`rentAmountCents` (quadra/diária) e `valorAvulsoCents` = só presidente** ("organizador = presidente"); `expectedMembers`, `paymentDueDay`, `weekdays` (e `modality`, assunção registrada) = **somente presidente**.
12. **Modal por role e protótipo:** botão Editar só para roles autorizadas (`presidente`/`tesoureira`, nunca em `lockedAt`) abre modal com **apenas os campos daquela role**; `PATCH` com campo alheio à role retorna `403` no backend (não ignora). Tudo gera log. Sem Figma externo (regra do Lote 5 mantida).
13. **Campos do mensal e default:** no mensal `rentAmountCents` = valor mensal da quadra (label `"Valor mensal da quadra (R$)"`), `memberMonthlyFeeCents` = mensalidade individual fixa (label `"Mensalidade por mensalista (R$)"`), ambos obrigatórios `> 0`; `expectedMembers >= 1` é meta/referência (não divide cobranças). Backend `POST /api/teams` passa default para **`mensal`** quando omitido.

### Assunções e FATOs registrados para o Tech Lead (sem perguntas reabertas)

- **Leitura do log** por qualquer membro do racha (`GET /finance-logs`); `modality` editável só pelo presidente. `actorUsername` é snapshot SQL de `COALESCE(NULLIF(users.name, ''), users.email)` (tabela `users` não tem coluna `username`).
- **Settle RBAC em `fees` já é pres + tes no código real** (`gateway/internal/fees/service.go:78,93`, `corr1_saldo_test.go` espera `presidente` `200`, e `openapi-slice1.yaml:328` já documenta pres/tes). Apenas as linhas antigas do Lote 4 neste BACKLOG (`:345` e `:360`) ainda diziam exclusivo de `tesoureira` e receberam nota de superação. O que falta no backend é o **estorno** e o **valor individual fixo** (hoje `fees/generation.go` divide `target ÷ n` com resto).
- **Divergência do incremento anterior do Caixa citada no enunciado:** CSV/clearing, caixinha do churrasco, saldo manual paralelo e alertas simples **não existem no código real**. Será **preservado 100% o Caixa real atual** (`ledger_entries`, `charges` da diária, baixa/estorno com confirmações, `MONTHLY_USE_MONTHLY_FEES`, avisos/filtros existentes e overlay `payment-tasks`), apenas somando log read-only e novos kinds no extrato.
- **Teto de tabelas de domínio:** passa de **11 para 13** (`venue_monthly_accounts` e `team_finance_logs`), repetindo o precedente de exceção aprovada do Lote 5 (`BACKLOG.md:668`) — **requer aval formal do Tech Lead** (registrado na spike).

## Regras globais específicas do Lote 6

- **Stack travada e zero dependências novas:** Go 1.27 (`net/http` + `pgx/v5` SQL parametrizado `$1...` + migrations `//go:embed` idempotentes; `go.mod`/`go.sum` congelados) e Angular 22.3 (`zoneless`, OnPush implícito, classes sem sufixo `Component`, `fileNameStyleGuide: "2025"`, `@Service()` + `inject()` para services, Signal Forms `@angular/forms/signals` com `FormField` e `submit(form, { ... })`, regra NG8022 sem `name`/`maxlength` manual em `[formField]`, `package.json`/`package-lock.json` congelados). Zero `any`, `ngModel` ou emoji como ícone.
- **Contrato OpenAPI único na FUT-37 (decisão do usuário):** FUT-37 edita `docs/arch/openapi-slice1.yaml` (delta exato da seção 6 da spike) junto com migration 007 e base `team`. Após merge de FUT-37, `openapi-slice1.yaml` fica **congelado** para todas as demais issues de Go/Angular — divergência real é reportada como bloqueio para o Tech Lead, nunca editada por outra história. Mesma regra para `007_mensal_config_audit.sql`: congelada após FUT-37. `gateway/cmd/api/main.go` só é editado por FUT-37 (registrar 007 em `newPool`); nenhuma outra história edita `main.go`.
- **Migration 002–006 intocáveis e índices de estorno/baixa:** 007 remove `ledger_entries_monthly_fee_payment_idx` (único antigo que impediria re-baixa após estorno) e usa o índice único já existente `ledger_entries_reversal_idx(reverses_entry_id) WHERE kind='reversal'` para impedir duplo estorno (`23505` → `409 ALREADY_REVERSED`), sempre com `SELECT ... FOR UPDATE` na linha alvo e transação única. `ledger_entries` e `team_finance_logs` são **append-only** (proibido `UPDATE`/`DELETE` nessas tabelas).
- **Isolamento de pacotes Go:** `team`, `fees`, `ledger` e `booking` não importam uns aos outros em código de produção — cada um escreve SQL parametrizado direto nas tabelas que precisa (logs de `fees` e `ledger` inserem direto em `team_finance_logs` via SQL com subquery de `actor_username`). Sinais: mensalidade individual recebida = `monthly_fee_payment` positivo; estorno dessa receita = `reversal` negativo com `reverses_entry_id`; conta mensal da quadra paga ("Pagar racha") = `venue_payment` **negativo** (saída do Caixa); estorno da conta da quadra = `reversal` **positivo** com `reverses_entry_id`; derivação de saldo = `transfer_out` (`-S`) em A e `transfer_in` (`+S`) em B.
- **Trava de racha histórico (`locked_at`):** mutações de configuração/papel/ball-holder/externals (`team`), settle/reverse e novas gerações de mensalidade (`fees`), baixa/estorno/charges e conta quadra (`ledger`) e `ensure-next`/criar jogo/`confirm-date` (`booking`) retornam **`409 TEAM_LOCKED`** em racha com `locked_at` preenchido; `GET` de histórico continua `200`.
- **Sem `weekday` único no mensal:** `teams.weekdays` (`text[]`) com nomes canônicos (`segunda-feira`, `terça-feira`, `quarta-feira`, `quinta-feira`, `sexta-feira`, `sábado`, `domingo`), deduplicados, sempre mantendo `weekday = weekdays[0]` quando `weekdays` não-vazio e fallback `[weekday]` quando `weekdays` vazio. `nextDueDate`/`dueDate` usam `min(dueDay, lastDayOfMonth)` (sem `time.Date` transbordando para mês seguinte).
- **Testes SQL sem Postgres local:** testes unitários com fakes rodam sempre sem banco; testes de integração SQL usam `TEST_DATABASE_URL` existente com `t.Skip` quando ausente e os helpers de teste SQL dos pacotes acrescentam `team.MensalConfigAuditMigrationSQL`. Nunca inventar passagem de teste.
- **Tamanho, a11y e git:** funções ≤ 80 linhas e arquivos de produção ≤ 250 linhas quando viável (separar arquivos novos dentro do pacote/pasta); componentes standalone OnPush, touch targets ≥44px, `:focus-visible`, labels associados, zero scroll horizontal a 375px. Proibido `git push`, merge em `main` ou commit em `main` por agentes; sem `git add -A` com `node_modules` symlinkado. Recomendação operacional de **4–5 worktrees simultâneas** por lote (sub-ondas na mesma base com merges prévios).

## Rastreabilidade dos 9 Critérios de Aceite obrigatórios do enunciado

| Critério obrigatório | Histórias que implementam/verificam |
|---|---|
| CA-1 Mensal prioridade/padrão na criação e editável na configuração | FUT-37 (default API `mensal`), FUT-44 (select mensal 1ª opção), FUT-43 + FUT-39 + FUT-45 + FUT-48 (mudança de tipo na guia Racha via config/derivação só pres) |
| CA-2 Campos valor mensal (BRL), expectativa e 1º vencimento próximo dia X | FUT-37 (schema/validação `rentAmountCents`, `memberMonthlyFeeCents`, `expectedMembers`, `paymentDueDay` 1..31), FUT-44 (inputs BRL, preview data com regra hoje/último dia), FUT-45 (edição RBAC) |
| CA-3 Edição de tipo na guia Racha restrita ao presidente | FUT-43 (switch-frequency só pres), FUT-39 (PATCH recusa `paymentFrequency`), FUT-45 (seção só pres + bloqueio `originTeamId`/`lockedAt`), FUT-48 (integração) |
| CA-4 Racha mensal seleciona mais de um dia por semana | FUT-37 (`weekdays` + sync), FUT-44 (checkboxes multi-dia), FUT-39 (PATCH `weekdays`), FUT-42 (`ensure-next` multi-dia), FUT-52 (Jogos exibe dias fixos) |
| CA-5 Atualização de valores gera auditoria exibida como log somente leitura no Caixa | FUT-39 (`team_finance_logs` em PATCH com old/new e `actorUsername`), FUT-40/FUT-41 (logs em baixa/estorno), FUT-47 (componente read-only sem botões), FUT-51 (montagem no Caixa) |
| CA-6 Campo `modality` (`society` default, `futsal`, `varzea`, `outros`) sem texto livre | FUT-37 (coluna CHECK + default `'society'`), FUT-38 (`Modality` TS), FUT-44 (select Society default), FUT-48 (labels no detalhe) |
| CA-7 Mensalidade igual p/ todos, baixa/estorno pelo valor configurado, externo mesmo parâmetro, avulsos inalterados | FUT-40 (snapshot fixo `memberMonthlyFeeCents` sem divisão, baixa/estorno por `amount_cents` da linha, externo cheio, avulsos intocados), FUT-41 (conta quadra separada por valor da quadra), FUT-50 (UI lista + Estornar) |
| CA-8 HOME → Racha: "Valor por membro" removido só no mensal (diária mantém) | FUT-50 (`@if (current.mode === 'diaria')` em `.per-member-card`, diária inalterada) |
| CA-9 Vencimento: vermelho atrasado, status azul/verde conforme decisão 7, botão "Pagar racha" baixa no Caixa só pres/tes, próxima não paga no load | FUT-41 (`venue-accounts` com `highlight`/`overdueCount` + `settle`/`reverse` no ledger), FUT-46 (card vermelho/azul/verde + contador + botões RBAC), FUT-50 (montagem no modo mensal) |

## Tabela de lotes paralelizáveis e dependências

| Lote | Histórias (agentes) | Depende de (merge na `main` local antes de `kimi -w`) | Arquivos permitidos são disjuntos? | Mapeamento de execução recomendado |
|---|---|---|---|---|
| **Lote 1** (2 paralelas) | **FUT-37** (`go-developer`), **FUT-38** (`frontend-angular`) | Nenhuma (`HEAD` atual da `main` local) | **Sim:** FUT-37 só `gateway/internal/team/**` (+ embed/migration 007), `gateway/cmd/api/main.go`(+`main_test.go`) e `docs/arch/openapi-slice1.yaml` (exceção aprovada); FUT-38 só `app/src/app/core/team/**` | Rodar 2 em paralelo. Após merge das duas na `main` local, OpenAPI e migration 007 ficam congelados. |
| **Lote 2** (8 elegíveis — arquivos 100% disjuntos; **recomenda-se 2 sub-ondas de 4** por CPU/RAM) | **FUT-39, FUT-40, FUT-41, FUT-42** (`go-developer`); **FUT-44, FUT-45, FUT-46, FUT-47** (`frontend-angular`) | **FUT-37 e FUT-38** mergeadas | **Sim:** `team/**`, `fees/**`, `ledger/**`, `booking/**` e pastas FE separadas (`create-racha-form/**`, `team-config/**` nova, `venue-summary/**` nova, `caixa/finance-logs/**` nova). Nenhuma toca `main.go` ou OpenAPI. | Sub-onda 2A: FUT-39, 40, 41, 42 (Go). Sub-onda 2B: FUT-44, 45, 46, 47 (Angular) — podem começar junto se máquina suportar 8 worktrees (arquivos disjuntos). |
| **Lote 3** (4 paralelas) | **FUT-43** (`go-developer`); **FUT-48, FUT-49, FUT-52** (`frontend-angular`) | Base: FUT-37/38. **FUT-43:** FUT-39 mergeada. **FUT-48:** FUT-45 mergeada. **FUT-52:** FUT-38 mergeada (FUT-42 backend recomendado p/ integração real). FUT-49: FUT-37/38 (pode até ser antecipada ao Lote 2). | **Sim:** `team/**` (só FUT-43 agora que FUT-39 mergeou), `racha-detail/**` (sem tocar `team-config/**`), 3 arquivos exatos de `summary/`, e 5 arquivos raiz `features/jogo/jogo.*` | Uma onda de 4 após merges das pré-condições. (FUT-49 pode rodar no Lote 2 se quiser adiantar — nesse caso `Pode rodar em paralelo` também com FUT-39..42/44..47.) |
| **Lote 4** (2 paralelas — integração final) | **FUT-50, FUT-51** (`frontend-angular`) | **Todas FUT-37..FUT-49 e FUT-52 mergeadas na `main` local** | **Sim:** FUT-50 é única dona de `rachas.ts/html/css`, specs raiz de `rachas` e `app/src/app/app.spec.ts`; FUT-51 só toca `caixa.{ts,html,css}`, `caixa.model.ts`, `caixa-test-utils.ts` e specs na raiz de `caixa/` (proibido `app.spec.ts` e `finance-logs/**`, e `app.spec.ts` já stubba `Caixa`) | Rodar 2 em paralelo na mesma base com tudo mergeado. |

---

## FUT-37 — Contrato OpenAPI do Lote 6, migration 007 e base do racha mensal em `team` Go

- **ID:** `FUT-37`
- **Título:** Contrato OpenAPI do Lote 6, migration 007 e base do racha mensal em `team` Go
- **Agente responsável:** `go-developer`
- **História:** Como presidente que organiza um racha, quero que a criação já assuma mensal com mensalidade individual, valor da quadra, expectativa de mensalistas, vencimento até o dia 31, múltiplos dias e modalidade para que a base suporte o novo mensal.
- **Contexto:** `POST /api/teams` hoje assume default `diaria`, limita `paymentDueDay` a 1..28 e só tem `weekday`. `main.go` executa migrations 002–006 explicitamente em `newPool`.
- **Escopo:**
  - Criar migration `007_mensal_config_audit.sql` (DDL exata da seção 5 de `docs/arch/PLANO-LOTE6.md`, idempotente rodando 2x): colunas `member_monthly_fee_cents`, `expected_members`, `modality` default `'society'` com CHECK, `weekdays text[]` default `'{}'`, `origin_team_id` com índice único parcial, `locked_at` em `teams`; relaxa `payment_due_day` para 1..31; `monthly_fees.payment_entry_id` + backfill; `DROP INDEX IF EXISTS ledger_entries_monthly_fee_payment_idx`; tabelas `venue_monthly_accounts` e `team_finance_logs`; `ledger_entries.venue_monthly_account_id` e CHECK de `kind` com os 7 kinds (`venue_payment`, `transfer_in`, `transfer_out` novos).
  - Exportar `MensalConfigAuditMigrationSQL` em `migrations.go` (`//go:embed`) e executar em `newPool` de `gateway/cmd/api/main.go` logo após `MensalCutoffMigrationSQL`.
  - `Team`, `CreateTeamInput`, request, `INSERT`/`SELECT`/`Scan` do repository serializando sempre `memberMonthlyFeeCents`, `expectedMembers`, `originTeamId`, `lockedAt` (mesmo nulos), `modality` e `weekdays`. Default `paymentFrequency` na criação passa para `mensal`; `paymentDueDay` 1..31; mensal exige em Go (`400`): `rentAmountCents > 0`, `memberMonthlyFeeCents > 0`, `expectedMembers >= 1` e `paymentDueDay` 1..31; diária normaliza `paymentDueDay`/`memberMonthlyFeeCents`/`expectedMembers` para `null`.
  - Normalizar `modality` (`society` default; enum exato `society|futsal|varzea|outros`, inválido → 400) e `weekdays` (canônicos pt-BR deduplicados; `weekday = weekdays[0]` quando não-vazio, senão `weekdays = [weekday]` se houver; array JSON nunca `null`).
  - Aplicar em `docs/arch/openapi-slice1.yaml` exatamente o delta da seção 6 da spike (schemas `Modality`, `Team`, `CreateTeamRequest`, `MonthlyFeesResponse`, `UpdateTeamConfigRequest`, `SwitchFrequencyRequest`, `MonthlyFeeReverseRequest`, `ReverseMonthlyFeeResponse`, `VenueMonthlyAccount`, `VenueAccountsResponse`, `VenueAccountStateResponse`, `OptionalReasonRequest`, `FinanceLogEntry`, `FinanceLogsResponse`, `LedgerEntryKind`, `LedgerEntry`, param `VenueAccountId`; `PATCH` em `/api/teams/{teamId}` e paths `/switch-frequency`, `/reverse` ×2, `/venue-accounts` ×3, `/finance-logs`, ajustes `409` nos `settle` de mensalidade). Atualizar testes de `team` que esperavam default diário.
- **Fora de escopo:**
  - Implementar handlers de `PATCH` (FUT-39), `switch-frequency` (FUT-43), reverse de `fees` (FUT-40), rotas de `ledger` (FUT-41) ou lógica multi-dia de `booking` (FUT-42).
  - Editar `app/**` (FUT-38) ou migrations `002`–`006` (nem editar 007 depois de pronta).
- **Área de arquivos exclusiva:** `gateway/` (`go-developer`), com exceção explícita autorizada pelo usuário para `docs/arch/openapi-slice1.yaml`.
- **Arquivos permitidos:**
  - `gateway/internal/team/**` (sem alterar `migrations/002`–`006` nem strings antigas em `migrations.go`)
  - `gateway/cmd/api/main.go` (só adicionar execução da 007 em `newPool`), `gateway/cmd/api/main_test.go`
  - `docs/arch/openapi-slice1.yaml` (única issue do Lote 6 que pode tocá-lo)
- **Critérios de Aceite:**
  - Migration 007 roda no boot após 006 e 2x seguidas sem erro (com `TEST_DATABASE_URL`); 13 tabelas de domínio; índice único antigo `monthly_fee_payment` removido; novos kinds aceitos no CHECK de `ledger_entries.kind`.
  - `POST /api/teams` default `mensal`, `modality` default `'society'`, valida obrigatórios do mensal e dia 1..31, normaliza `weekdays` e `weekday`, emite as 6 chaves novas sempre presentes (null quando aplicável).
  - OpenAPI válido com todo o delta da seção 6 e rotas/schemas anteriores preservados.
  - `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` passam.
- **Comando de teste:** `cd gateway && go test ./internal/team/... ./cmd/api/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-38
- **Prompt do agente:** `docs/arch/issues/fut-37-contrato-openapi-migration007-team.md` — abrir com `kimi -w fut-37-mensal-base --agent go-developer` (lê só seções 5–6 da spike e arquivos permitidos).

---

## FUT-38 — Tipos e métodos HTTP de `core/team` para mensal, configuração RBAC e derivação

- **ID:** `FUT-38`
- **Título:** Tipos e métodos HTTP de `core/team` para mensal, configuração RBAC e derivação
- **Agente responsável:** `frontend-angular`
- **História:** Como desenvolvedora das telas de racha, quero tipos e métodos centralizados em `core/team` para criar mensal com os novos campos, fazer PATCH de configuração e derivar novo racha sem duplicar cliente HTTP.
- **Contexto:** `TeamApiService` já usa `@Service()`, `inject(HttpClient)` e `headers()` Bearer. Campos novos em `Team` devem ser opcionais em TS para não quebrar literais de teste existentes.
- **Escopo:**
  - `team.model.ts`: `Modality = 'society' | 'futsal' | 'varzea' | 'outros'`; em `Team` opcionais `modality?`, `weekdays?: string[]`, `memberMonthlyFeeCents?: number | null`, `expectedMembers?: number | null`, `originTeamId?: string | null`, `lockedAt?: string | null`; em `CreateTeamRequest` opcionais `memberMonthlyFeeCents?`, `expectedMembers?`, `modality?`, `weekdays?`.
  - Interfaces `UpdateTeamConfigRequest` (todos campos de config opcionais + `applyToCurrentMonth?`, **sem** `paymentFrequency`) e `SwitchFrequencyRequest` (`paymentFrequency` obrigatório + campos mensais/diária opcionais).
  - `team-api.service.ts`: `updateTeamConfig(teamId, body)` → `PATCH /api/teams/{teamId}` (`Observable<Team>`) e `switchTeamFrequency(teamId, body)` → `POST /api/teams/{teamId}/switch-frequency` (`Observable<Team>`), reutilizando `this.headers()`.
  - Specs em `core/team/` testando URLs, método, headers e bodies com `HttpTestingController` e literais legados de `Team` compilando sem os novos campos.
- **Fora de escopo:**
  - Componentes/formulários, `TeamContext` (não precisa editar), qualquer arquivo fora de `app/src/app/core/team/**`.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/core/team/**`
- **Critérios de Aceite:**
  - Tipos e interfaces exatamente conforme contrato; todos os campos novos em `Team` e `CreateTeamRequest` opcionais; `UpdateTeamConfigRequest` não contém `paymentFrequency`.
  - `updateTeamConfig` emite PATCH correto e `switchTeamFrequency` emite POST em `/switch-frequency` com Bearer, verificados em spec.
  - Specs legados compilam e `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-37
- **Prompt do agente:** `docs/arch/issues/fut-38-team-model-api-mensal.md` — abrir com `kimi -w fut-38-team-api-mensal --agent frontend-angular`.

---

## FUT-39 — `PATCH /api/teams/{teamId}` com RBAC por campo, `applyToCurrentMonth` em PENDING, trava `locked_at` e log append-only

- **ID:** `FUT-39`
- **Título:** PATCH de configuração com RBAC por campo, aplicação opcional na competência atual, trava `locked_at` e log append-only
- **Agente responsável:** `go-developer`
- **História:** Como presidente (ou tesoureira limitada à mensalidade individual), quero editar configurações do racha com RBAC e histórico append-only, para ajustar valores e agenda sem apagar o passado.
- **Contexto:** FUT-37 criou colunas, `team_finance_logs` e OpenAPI de `PATCH`; rota `PATCH /api/teams/{teamId}` ainda não existe.
- **Escopo:**
  - Registrar `PATCH /api/teams/{teamId}` em `team.RegisterRoutes` retornando `200 Team` (com `role` do solicitante e todas as chaves novas).
  - RBAC na ordem membership (`403 FORBIDDEN`) → role/campo (`membro` `403 FORBIDDEN_ROLE`; `tesoureira` só `memberMonthlyFeeCents`/`applyToCurrentMonth`, qualquer outro campo → `403` sem alterar) → `paymentFrequency` no body recusado com `400` → `locked_at` (`409 TEAM_LOCKED`) → validações (`400`): `memberMonthlyFeeCents > 0` e `expectedMembers >= 1` e `paymentDueDay` 1..31 só mensal; `rentAmountCents >= 1`, `valorAvulsoCents >= 0`, `weekdays` normalizados com `weekday = weekdays[0]` (pres), `modality` enum (pres).
  - Transação única com `SELECT ... FOR UPDATE` em `teams`: `UPDATE teams` só com campos alterados; quando `applyToCurrentMonth == true` (default false), atualizar **somente `PENDING`** de `monthly_fees` do mês corrente para `memberMonthlyFeeCents` e/ou de `venue_monthly_accounts` do mês corrente para `rentAmountCents` no mensal — **nunca** `PAID` nem `ledger_entries`, nem `game_sessions`/`charges` antigos na diária.
  - Inserir 1 linha por campo alterado em `team_finance_logs` (`action='team.update_config'`, `field` camelCase JSON exato incluindo `valorAvulsoCents`, `old_value`/`new_value` string em centavos para `*Cents` e strings para demais, `actor_user_id`, `actor_username` snapshot de `users.name`/`email`, `reference_month` `"YYYY-MM"`, `applied_current_competence`, `note`).
  - Guarda `409 TEAM_LOCKED` também em `updateRole`, `setBallHolder`, `POST` e `DELETE` `externals` quando `locked_at` não-nulo (e `POST /externals` continua permitido a qualquer membro em racha normal).
- **Fora de escopo:**
  - `switch-frequency` (FUT-43), `main.go`, OpenAPI, migration 007 (congelada), `fees/**`, `ledger/**`, `app/**`.
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:**
  - `gateway/internal/team/**` (proibido editar qualquer `.sql` de `migrations/` e `migrations.go`)
- **Critérios de Aceite:**
  - RBAC por campo respeitado exatamente (`tesoureira` com campo alheio recebe 403 sem efeito; `membro` 403; `paymentFrequency` 400) e edição de expectativa/vencimento/dias **não** cria novo racha.
  - `applyToCurrentMonth=true` altera apenas `PENDING` da competência atual na tabela correspondente e não toca `PAID` nem `ledger_entries`; `false` não altera cobranças existentes.
  - Logs append-only com `actorUsername` correto e valores formatados na convenção (centavos string para `*Cents`), 1 por campo alterado.
  - Racha com `locked_at` retorna `409 TEAM_LOCKED` nas mutações guardadas e `200` em `GET`; testes antigos passam. `go vet`/`go test`/`go build` OK.
- **Comando de teste:** `cd gateway && go test ./internal/team/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** FUT-37 e FUT-38
- **Pode rodar em paralelo com quais IDs:** FUT-40, FUT-41, FUT-42, FUT-44, FUT-45, FUT-46, FUT-47
- **Prompt do agente:** `docs/arch/issues/fut-39-team-patch-rbac-logs.md` — abrir com `kimi -w fut-39-team-patch --agent go-developer`.

---

## FUT-40 — Mensalidade individual fixa em `fees`, estorno pres/tes com `reversal` e trava `locked_at`

- **ID:** `FUT-40`
- **Título:** Mensalidade individual fixa em `fees`, estorno pres/tes com lançamento `reversal` e trava de racha encerrado
- **Agente responsável:** `go-developer`
- **História:** Como presidente ou tesoureira, quero que cada mensalista (incluindo externos) pague a mesma mensalidade individual configurada e poder estornar baixas equivocadas ajustando o saldo, para contabilidade exata do mensal.
- **Contexto:** `fees` já permite settle para pres/tes (não mudar RBAC) e credita `monthly_fee_payment` no ledger, mas `generation.go` divide por N com resto; não há reverse; `paymentDueDay` 29–31 exige clamp no `dueDate`.
- **Escopo:**
  - `ensureMonthFees`: com `member_monthly_fee_cents` configurado, insere linhas ausentes de membros e externos ativos com **`amount_cents = member_monthly_fee_cents`** cheio (sem divisão/resto), preservando advisory lock e `ON CONFLICT DO NOTHING`. Fallback legado (coluna NULL) mantém divisão antiga.
  - `MonthlySummary` no mensal configurado: `baseAmountCents = member_monthly_fee_cents`, `monthlyTargetCents = nAtual × member_monthly_fee_cents`, `remainingCents = max(0, target - paidCents)`, `paidCents` por subquery SQL `SUM(amount_cents)` das `PAID` (preserva P3-02). `dueDate` com clamp `min(dueDay, lastDayOfMonth)` em `repository.go` e `fake_test.go` (fevereiro dia 31 → último dia de fevereiro).
  - Settle (pres/tes): idempotente se já `PAID` (sem duplicar ledger/log); na transição real `PENDING→PAID` insere `monthly_fee_payment` positivo (`+amount_cents` da linha), grava `monthly_fees.payment_entry_id = idLedger`, e log `'fee.settle'`/`'fee.settle_external'`.
  - Novas rotas `POST /api/teams/{teamId}/monthly-fees/{userId}/reverse` e `.../monthly-fees/externals/{externalId}/reverse` (só pres/tes, body opcional `{month?, reason?}`): lock `FOR UPDATE` + checagem `locked_at`; `PENDING` → `409 MONTHLY_FEE_NOT_PAID`; `PAID` → insere `ledger_entries` `kind='reversal'` com `signed_amount_cents = -amount_cents` e `reverses_entry_id` da entrada original (`payment_entry_id`), protegido pelo índice único de reversão (`23505` → `409 ALREADY_REVERSED`); volta status para `PENDING` (`paid_at`, `paid_by`, `payment_entry_id` nulos); insere log com `actor_username` e motivo (default `"Estorno de baixa equivocada"`). Retorna `200` `ReverseMonthlyFeeResponse` (`userId`, `externalId`, `isExternal`, `month`, `amountCents`, `status: 'PENDING'`, `paidAt: null`).
  - Racha `locked_at`: `settle`/`reverse` → `409 TEAM_LOCKED` e `GET /monthly-fees` não gera novas linhas. Avulsos e diária inalterados (`fees: []` e `dueDate: null` na diária).
  - Atualizar helpers/fakes/testes de `fees` para valor fixo configurado e incluir `team.MensalConfigAuditMigrationSQL` no setup SQL de `pg_integration_test.go`.
- **Fora de escopo:**
  - `venue-accounts`/`finance-logs` (FUT-41), `team/**`/`main.go`/`ledger/**`/`app/**`, avulsos (`valorAvulsoCents` inalterado).
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:**
  - `gateway/internal/fees/**`
- **Critérios de Aceite:**
  - Todos os mensalistas e externos têm `monthly_fees.amount_cents` igual a `memberMonthlyFeeCents` configurado; baixa e estorno usam o valor da linha; `baseAmountCents` reflete valor individual e `paidCents` mantém P3-02.
  - Reverse existe para membro e externo, só pres/tes (`membro` `403 FORBIDDEN_ROLE`), gera `reversal` negativo com `reverses_entry_id` e resposta `PENDING`/`paidAt: null`, devolvendo o saldo do ledger.
  - Ciclo settle → reverse → settle funciona sem conflito de índice (3 entradas líquidas corretas) e duplo estorno não duplica efeito (`409`). Logs de settle/reverse têm `actorUsername`.
  - Avulsos/diária preservados, `lockedAt` bloqueia mutações (`409 TEAM_LOCKED`); `cd gateway && go vet ./... && go test ./...` e `go build ./...` passam.
- **Comando de teste:** `cd gateway && go test ./internal/fees/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** FUT-37 e FUT-38
- **Pode rodar em paralelo com quais IDs:** FUT-39, FUT-41, FUT-42, FUT-44, FUT-45, FUT-46, FUT-47 (FUT-49 também pode, só toca TS)
- **Prompt do agente:** `docs/arch/issues/fut-40-fees-valor-fixo-estorno.md` — abrir com `kimi -w fut-40-fees-fixo-estorno --agent go-developer`.

---

## FUT-41 — Conta mensal da quadra (`venue-accounts`), `GET /finance-logs` e trava `locked_at` em `ledger` Go

- **ID:** `FUT-41`
- **Título:** Conta mensal da quadra (destaque, Pagar racha e Estornar com débito no Caixa), leitura de logs financeiros e trava `locked_at`
- **Agente responsável:** `go-developer`
- **História:** Como presidente ou tesoureira, quero dar baixa na mensalidade da quadra em destaque abatendo do Caixa (e estornar se errado) e ler o log de auditoria, para cuidar da conta principal do racha.
- **Contexto:** `ledger.RegisterRoutes` já está montado em `main.go` — adicionar rotas só dentro de `ledger`. Pagamento da quadra é **saída** (`venue_payment` negativo); estorno dela é `reversal` positivo com `reverses_entry_id`. Preservar `MONTHLY_USE_MONTHLY_FEES` (bloqueio de rateio por jogo no mensal).
- **Escopo:**
  - Rotas em `ledger.RegisterRoutes` sem mudar assinaturas públicas usadas por `main.go`: `GET /venue-accounts` (membros), `POST /venue-accounts/{venueAccountId}/settle` e `/reverse` (pres/tes), `GET /finance-logs` (membros).
  - `GET /venue-accounts`: em `diaria` devolve `{accounts: [], highlight: null, overdueCount: 0}`; em `mensal` garante linha da competência corrente (`reference_month` 1º dia do mês) idempotentemente a partir de `rent_amount_cents` com `due_date` clampado (só gera se `rent_amount_cents > 0` e `locked_at` nulo). `overdueCount` = contas `PENDING` com `due_date < today` (fuso `America/Bahia`, clock injetável para testes); `highlight` = 1ª `PENDING` por `due_date ASC` (mais antiga vencida, senão menor a vencer), ou última `PAID` se nenhuma `PENDING`, ou `null`; `accounts` últimas 12; item com `id, teamId, referenceMonth ("YYYY-MM"), amountCents, dueDate, status, paidAt, isOverdue`.
  - Settle conta quadra (tx com lock em `teams` e conta `FOR UPDATE`): se já `PAID` idempotente sem duplicar; `PENDING` → insere `ledger_entries` `kind='venue_payment'` com **`signed_amount_cents = -amount_cents`**, `venue_monthly_account_id`, grava `payment_entry_id`, muda conta para `PAID` e log `'venue.settle'`; retorna `200 { account, overdueCount }`.
  - Reverse conta quadra: `PENDING` → `409 VENUE_ACCOUNT_NOT_PAID`; `PAID` → insere `reversal` com **`signed_amount_cents = +amount_cents`** (devolve saldo ao Caixa) e `reverses_entry_id = payment_entry_id` (protegido pelo índice único — `409 ALREADY_REVERSED` em duplo), conta volta `PENDING` e log `'venue.reverse'`; retorna `200 { account, overdueCount }`.
  - `GET /finance-logs`: qualquer membro lê últimas 50 de `team_finance_logs` (`created_at DESC, id DESC`) com campos camelCase exatos (`id, actorUserId, actorUsername, action, field, oldValue, newValue, referenceMonth, appliedCurrentCompetence, note, createdAt`). Somente INSERT/SELECT em `team_finance_logs` e `ledger_entries`.
  - Guarda `409 TEAM_LOCKED` em `generateCharges`, `settle` e `reverse` de `charges` (além de venue settle/reverse); `getLedger` não filtra fora novos kinds e `balanceCents = SUM(signed_amount_cents)` continua correto; `MONTHLY_USE_MONTHLY_FEES` preservado.
- **Fora de escopo:**
  - Mensalidade de pessoas (`fees/**`, FUT-40), `main.go`, OpenAPI, `team/**`, `app/**`, CSV/clearing/caixinha inexistentes.
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:**
  - `gateway/internal/ledger/**`
- **Critérios de Aceite:**
  - `GET /venue-accounts` idempotente, `highlight` mostra mais antiga `PENDING` (mais antiga vencida / próxima a vencer / última `PAID` se tudo pago) com `overdueCount` e `isOverdue` corretos e data com clamp de dia 31.
  - Settle emite `venue_payment` negativo reduzindo `balanceCents` e reverse emite `reversal` positivo devolvendo saldo ao valor inicial (`B → B-V → B`); RBAC só pres/tes (`membro` 403), `409 VENUE_ACCOUNT_NOT_PAID` ao estornar pendente e sem duplo estorno.
  - `GET /finance-logs` retorna últimas 50 para qualquer membro com `actorUsername` e campos completos, somente leitura/append-only no banco.
  - `MONTHLY_USE_MONTHLY_FEES` e Caixa atual preservados; `lockedAt` bloqueia mutações com `409 TEAM_LOCKED`; `cd gateway && go vet ./... && go test ./...` e `go build ./...` passam.
- **Comando de teste:** `cd gateway && go test ./internal/ledger/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** FUT-37 e FUT-38
- **Pode rodar em paralelo com quais IDs:** FUT-39, FUT-40, FUT-42, FUT-44, FUT-45, FUT-46, FUT-47
- **Prompt do agente:** `docs/arch/issues/fut-41-ledger-conta-quadra-finance-logs.md` — abrir com `kimi -w fut-41-conta-quadra --agent go-developer`.

---

## FUT-42 — Agenda mensal multi-dia em `booking` (`ensure-next` com todos os `weekdays` e mínimo 3 datas) e trava `locked_at`

- **ID:** `FUT-42`
- **Título:** Engatilhamento de reservas mensais considerando múltiplos dias da semana (`weekdays`) e racha antigo somente leitura
- **Agente responsável:** `go-developer`
- **História:** Como mensalista de um racha que joga em mais de um dia, quero que os jogos do ciclo sejam engatilhados para todos os dias fixos selecionados, para ver a agenda completa sem custo extra de mensalidade.
- **Contexto:** `EnsureNext` usa apenas `sched.Weekday` e `monthlyWindowTargets` single-day; `nextDueDate` aceita só 1..28. `EnsureGames` já é idempotente por `(team_id, starts_at)` e não sobrescreve jogos persistidos.
- **Escopo:**
  - `TeamSchedule` com `Weekdays []string` (lê `weekdays` de `teams`; se vazio, fallback `[Weekday]` quando `Weekday != ""`).
  - `nextDueDate` aceita `1..31` com clamp `min(day, lastDayOfMonth)` mantendo semântica de janela single-day dos testes `corr2_test.go`.
  - Função pura `monthlyWindowTargetsMulti(weekdays, legacyWeekday, startTime, dueDay, now)`: `W` = dias válidos únicos (fallback `legacyWeekday`); se `len(W) == 1` retorna `monthlyWindowTargets` atual exato; se `len(W) > 1`, junta `WindowOccurrences` de todos os dias até `windowEnd`, ordena crescente, deduplica e, se total `< 3`, completa com próximas ocorrências futuras dos dias de `W` em ordem cronológica intercalada até ter **3 datas**.
  - `EnsureNext` (mensal-only como hoje; diária devolve `[]`) usa a função multi-dia, preserva truncamento UTC, `EnsureGames`, ordenação e `decorateGame`; se `locked_at` preenchido → `409 TEAM_LOCKED`.
  - Guarda `409 TEAM_LOCKED` em `createGame` (`POST /games`), `EnsureNext` (`POST /games/ensure-next`) e `ConfirmDate` (`POST /games/confirm-date`); RSVP em jogos existentes e leituras não bloqueados.
  - Adicionar `team.MensalConfigAuditMigrationSQL` nas concatenações SQL dos arquivos de teste de `booking` (`corr2_test.go`, `repo_postgres_test.go`, `schedule_postgres_test.go`).
- **Fora de escopo:**
  - Preços/mensalidades diferentes por dia (proibido: mensalidade única cobre todos), reescrita de jogos persistidos, edição de `team`/`fees`/`ledger`/`main.go`/OpenAPI/`app`.
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:**
  - `gateway/internal/booking/**`
- **Critérios de Aceite:**
  - `ensure-next` mensal com 2+ dias gera jogos para todos os dias selecionados com mínimo de 3 datas futuras intercaladas (ou ocorrências da janela se já ≥3), ordenados e idempotentes; com 1 dia mantém janela single-day e fallback para `weekday` legado quando `weekdays` vazio.
  - `nextDueDate` para 29/30/31 faz clamp no último dia do mês sem transbordar mês.
  - Mutations de criação/engatilhamento/confirmação em racha `lockedAt` retornam `409 TEAM_LOCKED`; diária inalterada e testes antigos de `booking` passam.
  - `cd gateway && go vet ./... && go test ./...` e `go build ./...` passam.
- **Comando de teste:** `cd gateway && go test ./internal/booking/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** FUT-37 e FUT-38
- **Pode rodar em paralelo com quais IDs:** FUT-39, FUT-40, FUT-41, FUT-44, FUT-45, FUT-46, FUT-47
- **Prompt do agente:** `docs/arch/issues/fut-42-booking-agenda-multi-dia.md` — abrir com `kimi -w fut-42-booking-multidia --agent go-developer`.

---

## FUT-44 — Formulário de Criação: mensal default, valor quadra + mensalidade individual, expectativa, vencimento 1–31 com preview, multi-dias e `modality`

- **ID:** `FUT-44`
- **Título:** Criação de racha mensal como padrão com valor da quadra, mensalidade individual, múltiplos dias e modalidade `society` pré-selecionada
- **Agente responsável:** `frontend-angular`
- **História:** Como organizadora, quero o formulário já em mensal e Society com mensal da quadra, mensalidade por mensalista, expectativa, vencimento e múltiplos dias, para criar o racha mensal certo sem retrabalho.
- **Contexto:** `CreateRachaForm` tem `parseRentAmountToCents` próprio e `paymentFrequency` default `'diaria'`; backend já espera os novos campos (FUT-37) e tipos TS já existem (FUT-38).
- **Escopo:**
  - `paymentFrequency` default `'mensal'` com Mensal como **1ª opção** do select; `modality: 'society'` default com `<select>` label `"Modalidade"` (`#team-modality`) e 4 opções fixas values `society`/`futsal`/`varzea`/`outros` labels `Society`/`Futsal`/`Várzea`/`Outros` (ambos modos, zero texto livre); preservar `kind` original do form.
  - `paymentDueDay` validação ampliada para **1..31** com erro `.touched() && .invalid()` (mantém P3-04).
  - No bloco mensal (`@if` mensal): label de `#team-rent` vira `"Valor mensal da quadra (R$)"` (obrigatório `> 0` no mensal); novos inputs `#team-member-monthly-fee` (label `"Mensalidade por mensalista (R$)"`, texto BRL com parser existente `parseRentAmountToCents`, `> 0`), `#team-expected-members` (label `"Expectativa de mensalistas"`, inteiro `>= 1`) e checkboxes dos 7 dias com valores canônicos (`weekdays: string[]` no model atualizado via `model.update` sem `ngModel`).
  - Preview `<p class="due-preview" data-testid="first-due-preview">` formatado `dd/MM/yyyy` usando função pura exportada `firstDueDateIso(dueDay: number, today: Date): string`: mês atual com `min(X, lastDay)` se `hoje <= candAtual` (**hoje incluso quando criado no dia X**), senão mês seguinte com `min(X, lastDay)`.
  - Body `POST`: mensal envia `paymentFrequency: 'mensal'`, `rentAmountCents`, `memberMonthlyFeeCents`, `expectedMembers`, `paymentDueDay`, `modality`, `weekdays` (fallback `[weekday]` se vazio) e `weekday: weekdays[0]`; diária envia como antes + `modality` (`paymentDueDay: null`). Reset pós-`201` volta default mensal/Society e emite `created`.
  - Ampliar `create-racha-form.spec.ts` sem depender de editar specs fora da pasta.
- **Fora de escopo:**
  - `team.model.ts`/`team-api.service.ts` (já prontos de FUT-38), outras pastas de `rachas/`, máscaras externas.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/features/rachas/create-racha-form/**`
- **Critérios de Aceite:**
  - Inicia em `mensal` (1ª opção) e `society` (`Society`, `Futsal`, `Várzea`, `Outros` sem texto livre) com IDs e campos legados preservados.
  - No mensal exibe/exige quadra `> 0`, mensalidade individual `> 0`, expectativa `>= 1`, `paymentDueDay` 1–31 e múltiplos dias, enviando todos os campos corretos em centavos/tipos no POST; diária mantém fluxo anterior + `modality`.
  - Preview `firstDueDateIso` acerta criado no próprio dia X (hoje), criado após X (mês seguinte) e X=31 em mês curto (último dia).
  - Erros só após `.touched() && .invalid()` ou submit inválido bloqueando POST; `cd app && npm run test:run` e `npm run build` passam sem NG8022/`any`/`ngModel`.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-37 e FUT-38
- **Pode rodar em paralelo com quais IDs:** FUT-39, FUT-40, FUT-41, FUT-42, FUT-45, FUT-46, FUT-47
- **Prompt do agente:** `docs/arch/issues/fut-44-create-form-mensal-multidia-modalidade.md` — abrir com `kimi -w fut-44-create-mensal --agent frontend-angular`.

---

## FUT-45 — Painel/modal de Configuração do Racha (`TeamConfigPanel`) com campos por role, aviso de competência e derivação

- **ID:** `FUT-45`
- **Título:** Componente isolado `TeamConfigPanel` com modal RBAC, `applyToCurrentMonth` e mudança de tipo por derivação
- **Agente responsável:** `frontend-angular`
- **História:** Como presidente (ou tesoureira só para mensalidade individual), quero abrir um modal com apenas os campos que posso editar e uma opção clara de mudar o tipo do racha, para gerenciar o racha com segurança.
- **Contexto:** Componente novo e isolado em `team-config/` (selector `app-team-config-panel`), montado depois na guia Racha por FUT-48. Deve fazer **zero HTTP na inicialização ou ao abrir modal**.
- **Escopo:**
  - Botão `"Editar configurações"` só visível quando `!lockedAt` e (`role === 'presidente'` ou `role === 'tesoureira'` no mensal); modal `role="dialog"` `aria-modal="true"` fechável com Esc e botão Fechar.
  - `editForm` (Signal Forms): `tesoureira` vê **somente** `memberMonthlyFee` e checkbox `applyToCurrentMonth` com aviso bem destacado (`role="note"`) de que altera cobranças em aberto da competência atual e reflete no resumo do caixa (PAID e extrato não mudam). `presidente` vê `rentAmount` (label quadra/diária), `valorAvulso`, `modality` e, no mensal, também `memberMonthlyFee`, `expectedMembers`, `paymentDueDay` (1–31), `weekdays` checkboxes e `applyToCurrentMonth` + aviso.
  - Submit chama `TeamApiService.updateTeamConfig` com apenas os campos do papel (tes só `memberMonthlyFeeCents`/`applyToCurrentMonth`), aguarda `POST` + `TeamContext.loadTeams()` com trava `saving` até concluir e fecha modal emitindo `output() changed`.
  - Seção `"Mudar tipo do racha"` só para `presidente` sem `lockedAt`: se `originTeamId` mostra aviso de impedimento e não renderiza ação; senão `switchForm` com `targetFrequency` diferente do atual (radio/select Mensal/Diária), exigindo `rentAmount`, `memberMonthlyFee`, `expectedMembers`, `paymentDueDay`, `weekdays` na virada para mensal. Submit chama `switchTeamFrequency` (`POST .../switch-frequency`) e em `201` chama `teamContext.addTeam(newTeam)` (seleciona B) + `await teamContext.loadTeams()` (atualiza A `"Antigo - "`/`lockedAt`), fecha modal e emite `changed`.
  - Tratamento de erros `403`/`409` em `role="alert"` mantendo modal aberto. Testes com `TeamContext` mockado via provider (`loadTeams` spy resolvendo Promise, `addTeam` spy) e `httpMock.verify()`.
- **Fora de escopo:**
  - Montar em `racha-detail/**` (é FUT-48), editar `core/team/**` ou `create-racha-form/**` (apenas ler referência de parser/`submit`), qualquer HTTP de carga inicial.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/features/rachas/team-config/**` (pasta nova)
- **Critérios de Aceite:**
  - Botão Editar restrito a pres (mensal/diária) e tes (só mensal), nunca com `lockedAt` nem `membro`; modal mostra apenas campos permitidos da role (tes só mensalidade individual + aplicação na competência e aviso destacado).
  - PATCH envia só campos da role e aguarda `loadTeams()` com trava; seção de mudança de tipo só pres, bloqueada em `originTeamId` e obrigando campos mensais completos na virada para mensal.
  - Sucesso em derivação chama `addTeam(novoB)` e `loadTeams()` selecionando B; zero HTTP ao iniciar/abrir modal; Esc fecha. `npm run test:run` e `npm run build` passam.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-37 e FUT-38
- **Pode rodar em paralelo com quais IDs:** FUT-39, FUT-40, FUT-41, FUT-42, FUT-44, FUT-46, FUT-47
- **Prompt do agente:** `docs/arch/issues/fut-45-team-config-panel-rbac.md` — abrir com `kimi -w fut-45-team-config --agent frontend-angular`.

---

## FUT-46 — Card de destaque da mensalidade da quadra (`VenueSummaryCard` / `app-venue-summary`)

- **ID:** `FUT-46`
- **Título:** Card isolado `VenueSummaryCard` da conta mensal da quadra com baixa ("Pagar racha") e estorno RBAC
- **Agente responsável:** `frontend-angular`
- **História:** Como presidente ou tesoureira, quero ver o vencimento da mensalidade da quadra com cor e pagar/estornar em um clique, para manter a quadra paga e o Caixa correto.
- **Contexto:** Componente isolado em `venue-summary/` (selector `app-venue-summary`) com model e service HTTP locais (não edita `summary/`). Será montado na Home Racha por FUT-50.
- **Escopo:**
  - Service local `venue-accounts-api.service.ts` (`@Service()`) com `getVenueAccounts` (GET `.../venue-accounts`), `settleVenueAccount` (POST `.../{id}/settle` `{}`) e `reverseVenueAccount` (POST `.../{id}/reverse` `{}`) com header Bearer.
  - `resource()` carregando por `activeTeamId()` + `linkedSignal` de overrides resetados ao trocar `activeTeamId`: após settle/reverse `200` usa `res.account` e `res.overdueCount` diretamente (sem novo GET imediato), de modo que recém-pago fica **verde** e no próximo load/troca de racha o `highlight` do GET mostra a próxima não paga.
  - Cores e rótulos: `PENDING` + `isOverdue` → **vermelho** (`data-tone="red"`, `.tone-red`, texto `"Vencida"`); `PENDING` + `!isOverdue` → **azul** (`data-tone="blue"`, `.tone-blue`, `"A vencer"`); `PAID` → **verde** (`data-tone="green"`, `.tone-green`, `"Paga"`). Contraste WCAG ≥4.5:1 e status sempre também escrito em texto.
  - Exibe título `"Mensalidade da quadra"`, valor `amountCents` em BRL, `"Vencimento: dd/MM/yyyy"` (via split da string ISO, sem deslocar fuso) e, quando `overdueCount > 1`, contador textual com a quantidade de vencidas (`data-testid="overdue-count"`).
  - Botão **`Pagar racha`** (em `PENDING`) e **`Estornar`** (em `PAID`) renderizados **somente** para `presidente`/`tesoureira` e `!lockedAt`, `type="button"`, desabilitados enquanto `busy()` (trava desde o clique até POST + atualização local concluir), emitindo `output() changed` em sucesso. Erros em `role="alert"`.
- **Fora de escopo:**
  - Montar em `rachas.html` ou mexer em `rachas.ts`/`summary/**` (FUT-50), lista de mensalidades individuais.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/features/rachas/venue-summary/**` (pasta nova)
- **Critérios de Aceite:**
  - Cores/labels exatas vermelho (`Vencida`), azul (`A vencer`), verde (`Paga`) e exibição de BRL + data `dd/MM/yyyy`; contador visível quando `overdueCount > 1` com a conta mais antiga.
  - Botões Pagar racha / Estornar apenas pres/tes (ocultos para `membro` e `lockedAt`), com trava real durante POST e transição correta de estado após resposta; próxima não paga aparece no próximo carregamento.
  - Todos os requests com Bearer testados via `HttpTestingController` e `httpMock.verify()` verde; `cd app && npm run test:run` e `npm run build` passam.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-37 e FUT-38
- **Pode rodar em paralelo com quais IDs:** FUT-39, FUT-40, FUT-41, FUT-42, FUT-44, FUT-45, FUT-47
- **Prompt do agente:** `docs/arch/issues/fut-46-venue-summary-card.md` — abrir com `kimi -w fut-46-venue-summary --agent frontend-angular`.

---

## FUT-47 — Section de log de alterações financeiras somente leitura (`FinanceLogsSection` / `app-finance-logs`)

- **ID:** `FUT-47`
- **Título:** Componente `FinanceLogsSection` — livro de auditoria financeira append-only somente leitura e sem botões
- **Agente responsável:** `frontend-angular`
- **História:** Como membra do racha, quero ver no Caixa o histórico somente leitura de alterações e baixas/estornos com autor e valores, para transparência e prestação de contas.
- **Contexto:** Section imutável na UI — **zero** botões, links ou inputs (nem botão de retry ou paginação). Montada no Caixa por FUT-51.
- **Escopo:**
  - Service local `@Service()` em `finance-logs-api.service.ts` com `listFinanceLogs(teamId)` fazendo `GET /api/teams/{teamId}/finance-logs` com header Bearer e model local `FinanceLogEntry`/`FinanceLogsResponse`.
  - `resource()` por `TeamContext.activeTeamId()` recarregando ao trocar de racha; `<section class="finance-logs-section" aria-labelledby="finance-logs-title">` com `<h3>` `"Histórico de alterações financeiras"`.
  - Estados: loading `role="status"`, erro `role="alert"` **texto estático sem botão retry**, vazio com mensagem, e `<ul>` com `@for (track log.id)` para os itens (últimas 50 vindas do backend).
  - Cada item mostra data/hora `dd/MM/yyyy HH:mm` (`America/Bahia`), `"por " + actorUsername`, descrição legível da `action`/`field` (`Alterou {fieldLabel} de {oldFmt} para {newFmt}` ou labels de baixa/estorno/derivação), `oldValue`/`newValue` formatados em BRL quando `field.endsWith('Cents')` (via `Number` + `Intl.NumberFormat` removendo `\u00A0`), `modality` traduzida (`Society`/`Futsal`/`Várzea`/`Outros`), `note` quando houver e tag `"Aplicado à competência atual"` (+ `referenceMonth`) quando `appliedCurrentCompetence`.
  - Teste garantindo `querySelectorAll('button, a, input, select, textarea').length === 0` inclusive no estado de erro e recarga ao trocar `activeTeamId`.
- **Fora de escopo:**
  - Montar em `caixa.html` (é FUT-51), filtros/paginação/botões "ver mais"/CSV, editar `caixa.ts` ou `app.spec.ts`.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/features/caixa/finance-logs/**` (pasta nova)
- **Critérios de Aceite:**
  - Consulta `GET /api/teams/{teamId}/finance-logs` com Bearer e recarrega ao mudar `activeTeamId`, exibindo data/hora, `actorUsername`, valores formatados e motivo.
  - Section tem **zero** elementos interativos (`button`, `a`, `input`, `select`, `textarea`) em qualquer estado (inclusive erro 500 com `role="alert"`).
  - `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`/`ngModel`.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-37 e FUT-38
- **Pode rodar em paralelo com quais IDs:** FUT-39, FUT-40, FUT-41, FUT-42, FUT-44, FUT-45, FUT-46
- **Prompt do agente:** `docs/arch/issues/fut-47-finance-logs-section.md` — abrir com `kimi -w fut-47-finance-logs --agent frontend-angular`.

---

## FUT-43 — Derivação de mudança de tipo (`POST /api/teams/{teamId}/switch-frequency`): B derivado, A `"Antigo - "` travado e saldo transferido

- **ID:** `FUT-43`
- **Título:** Endpoint `switch-frequency` que deriva novo racha B com membros/externos e saldo transferido, trava A em `"Antigo - "` e impede cadeia de derivações
- **Agente responsável:** `go-developer`
- **História:** Como presidente de um racha em uso, quero mudar de mensal para diária (ou o inverso) gerando um novo racha com membros, externos e saldo, mantendo o antigo como histórico somente leitura.
- **Contexto:** `origin_team_id` (com `UNIQUE` parcial), `locked_at` e kinds `transfer_in`/`transfer_out` já existem desde FUT-37. Executado depois de FUT-39 para não editar `team/**` em paralelo com ela.
- **Escopo:**
  - Rota `POST /api/teams/{teamId}/switch-frequency` em `RegisterRoutes`, só `presidente` (`403 FORBIDDEN_ROLE` para tes/membro, `403 FORBIDDEN` não membro), retornando **`201` com `Team` B** (`role: "presidente"`, `originTeamId` = A.id).
  - Validações `400`: `paymentFrequency` diferente da atual; para alvo `mensal` exige no body `rentAmountCents > 0`, `memberMonthlyFeeCents > 0`, `expectedMembers >= 1`, `paymentDueDay` 1..31 (`weekdays`/`startTime`/`modality`/`valorAvulsoCents` opcionais com fallback de A); para `diaria` limpa dueDay/mensalidade/expectativa e usa dia único coerente.
  - Transação única SQL (lock `FOR UPDATE` em A): checa `origin_team_id != NULL` → `409 TEAM_IS_DERIVED`, `locked_at` → `409 TEAM_LOCKED`, já existe derivado → `409 TEAM_ALREADY_DERIVED` (e `23505` do índice único → `409 TEAM_ALREADY_DERIVED`).
  - Cria B com `name = ("Mensal - "|"Diária - ") + baseName` (limpa repetidamente prefixos `"Antigo - "`, `"Mensal - "`, `"Diária - "` do início de `A.name`), novo `invite_code` único, `kind`/`venue_name`/`welcome_text` de A; copia `memberships` com mesmos papéis e `team_externals` `active = true` (novos UUIDs; removidos não).
  - Saldo `S = SUM(signed_amount_cents)` lido após lock: se `S != 0`, insere `transfer_out` `-S` em A e `transfer_in` `+S` em B (saldo de A vira 0 e de B vira S — histórico do ledger e `monthly_fees` de A preservados).
  - Na mesma tx atualiza A: `name = "Antigo - " + baseName` e `locked_at = now()` (**sem** mudar `payment_frequency` de A), e insere logs `'team.switch_created'` (em B) e `'team.locked_by_switch'` (em A) em `team_finance_logs` com `actor_username` snapshot.
- **Fora de escopo:**
  - Editar `payment_frequency` de A in-place, `main.go`, OpenAPI, qualquer `.sql` de migration, `ledger/**`, `fees/**` ou `app/**`.
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:**
  - `gateway/internal/team/**` (proibido alterar qualquer arquivo `.sql` em `migrations/` ou `migrations.go`)
- **Critérios de Aceite:**
  - Só `presidente` executa (`403 FORBIDDEN_ROLE` demais roles) e valida campos do tipo alvo; virada diária→mensal sem campos retorna `400` sem criar nada.
  - Sucesso `201` retorna B com prefixo `"Mensal - "`/`"Diária - "` e `originTeamId` correto, A fica `"Antigo - ..."` com `lockedAt` preenchido e `paymentFrequency` original, membros/papéis e externos ativos copiados, saldo do ledger de A zerado (`SUM = 0`) e transferido para B (`SUM = S`).
  - Só existe **1 derivado de A** (teste de 2ª tentativa e concorrência dá `409` e `COUNT = 1`) e B não gera outro (`409 TEAM_IS_DERIVED`); A travado não gera.
  - Logs gravados com `actor_username` em B e A; `GET` de A continua 200 com histórico; `cd gateway && go vet ./... && go test ./...` e `go build ./...` passam.
- **Comando de teste:** `cd gateway && go test ./internal/team/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** FUT-37, FUT-38 e **FUT-39** mergeadas
- **Pode rodar em paralelo com quais IDs:** FUT-48, FUT-49, FUT-52
- **Prompt do agente:** `docs/arch/issues/fut-43-team-switch-frequency-derivacao.md` — abrir com `kimi -w fut-43-switch-frequency --agent go-developer`.

---

## FUT-48 — Integração de `TeamConfigPanel` e informações mensais em `RachaDetail`

- **ID:** `FUT-48`
- **Título:** Integrar edição/configuração RBAC na guia Racha (`RachaDetail`) e exibir modalidade, dias e racha somente leitura
- **Agente responsável:** `frontend-angular`
- **História:** Como membra da guia Racha, quero ver modalidade e config mensal no detalhe e editar/mudar tipo por ali quando permitido, para gerenciar tudo na guia Racha.
- **Contexto:** `RachaDetail` recebe `[team]="activeTeam"` de `rachas.html` — não mudar inputs/outputs públicos. `TeamConfigPanel` (FUT-45) já lê `TeamContext` e não faz HTTP inicial.
- **Escopo:**
  - Importar `TeamConfigPanel` (de `../team-config/team-config`) nos `imports` de `RachaDetail` e renderizar `<app-team-config-panel />` em `racha-detail.html` sem alterar inputs/outputs existentes e sem disparar HTTP novo.
  - Exibir `Modality` traduzida (`Society`, `Futsal`, `Várzea`, `Outros`, default `Society`) via `data-testid="team-modality"` ou classe `.detail-modality`.
  - No `paymentFrequency === 'mensal'`, exibir `expectedMembers` (quando presente), `"Dias da semana: ..."` (`weekdays` com fallback `weekday`, labels capitalizadas) e valor mensal individual em BRL quando `memberMonthlyFeeCents > 0`.
  - Exibir banner `<p class="locked-banner" ...>` quando `team().lockedAt` informando racha antigo somente leitura.
  - Testes dentro de `racha-detail/` fornecendo mock de `TeamContext` para o filho, e validar que specs externos continuam verdes **sem** editá-los.
- **Fora de escopo:**
  - Editar `team-config/**`, `rachas.*`, specs fora de `racha-detail/` (incluindo `app.spec.ts`), lógica de externos/ball-holder já existente.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/features/rachas/racha-detail/**`
- **Critérios de Aceite:**
  - `<app-team-config-panel>` renderizado dentro de `RachaDetail` sem mudar contrato público do componente nem exigir mudança em `rachas.html`.
  - Modalidade traduzida aparece sempre; expectativa, dias e mensalidade individual aparecem no mensal; banner somente leitura aparece com `lockedAt` e botão Editar fica oculto nesse caso.
  - Zero HTTP extra do painel no carregamento; `cd app && npm run test:run` (100%) e `cd app && npm run build` passam.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-37, FUT-38 e FUT-45 mergeadas
- **Pode rodar em paralelo com quais IDs:** FUT-43, FUT-49, FUT-52
- **Prompt do agente:** `docs/arch/issues/fut-48-racha-detail-config-integracao.md` — abrir com `kimi -w fut-48-detail-config --agent frontend-angular`.

---

## FUT-49 — Métodos de estorno em `RachaSummaryApiService` (`reverseMonthlyFee` e `reverseExternalMonthlyFee`)

- **ID:** `FUT-49`
- **Título:** Adicionar chamadas HTTP de estorno de mensalidade ao `RachaSummaryApiService`
- **Agente responsável:** `frontend-angular`
- **História:** Como desenvolvedora da Home Racha, quero métodos tipados de estorno no service de resumo para chamar `/reverse` sem duplicar HTTP.
- **Contexto:** Service já tem `settleMonthlyFee` e `settleExternalMonthlyFee`; estes 2 novos seguem exatamente o mesmo padrão, adicionando tipo novo sem alterar existentes.
- **Escopo:**
  - `summary.model.ts`: adicionar `ReverseMonthlyFeeResponse` (`userId: string | null`, `externalId: string | null`, `isExternal: boolean`, `month: string`, `amountCents: number`, `status: 'PENDING'`, `paidAt: string | null`).
  - `racha-summary-api.service.ts`: `reverseMonthlyFee(teamId, userId, month?)` → `POST .../monthly-fees/{userId}/reverse` e `reverseExternalMonthlyFee(teamId, externalId, month?)` → `POST .../monthly-fees/externals/{externalId}/reverse`, ambos body `month ? { month } : {}` e `headers()` Bearer.
  - Criar `summary/racha-summary-reverse.spec.ts` com `HttpTestingController` testando com e sem `month`, URLs exatas para membro e externo, retorno tipado, propagação de erro 409 e `httpMock.verify()`.
- **Fora de escopo:**
  - Botões na tela (FUT-50), editar `summary-calc.ts` ou specs existentes fora dos 3 arquivos permitidos.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/features/rachas/summary/racha-summary-api.service.ts`
  - `app/src/app/features/rachas/summary/summary.model.ts`
  - `app/src/app/features/rachas/summary/racha-summary-reverse.spec.ts` (novo)
- **Critérios de Aceite:**
  - Métodos e tipo exportado conforme especificado, com URLs `/reverse` corretas para membro e externo, body `{ month }`/`{}` e Bearer, cobertos por testes unitários do service.
  - Nenhum método existente alterado; `cd app && npm run test:run` (100%) e `cd app && npm run build` passam.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-37 e FUT-38 (pode antecipar para o Lote 2, pois arquivos são disjuntos de todos os do Lote 2)
- **Pode rodar em paralelo com quais IDs:** FUT-43, FUT-48, FUT-52 (e também FUT-39, FUT-40, FUT-41, FUT-42, FUT-44, FUT-45, FUT-46, FUT-47 se antecipada ao Lote 2)
- **Prompt do agente:** `docs/arch/issues/fut-49-summary-reverse-api.md` — abrir com `kimi -w fut-49-summary-reverse --agent frontend-angular`.

---

## FUT-52 — Guia Jogos com agenda mensal multi-dia (`weekdays`) e mensalidade única

- **ID:** `FUT-52`
- **Título:** Exibir agenda semanal multi-dia do racha mensal na guia Jogos e garantir ausência de rateio por jogo no mensal
- **Agente responsável:** `frontend-angular`
- **História:** Como mensalista que joga em mais de um dia, quero ver na guia Jogos todos os dias fixos escolhidos e os jogos gerados, sabendo que a mensalidade cobre todos.
- **Contexto:** `Team` já tem `weekdays?: string[]` (FUT-38). `app.spec.ts` usa `StubJogo` para a guia Jogos. Geração multi-dia real é do backend (FUT-42).
- **Escopo:**
  - Em `jogo.ts` computed `fixedWeekdaysLabel` (lendo `TeamContext.activeTeam()`, sem HTTP extra): só no `mensal` retorna labels capitalizados de `weekdays` unidos por `", "` (ou `weekday` quando `weekdays` vazio); `diaria` retorna `null`; e computed booleano para >1 dia se necessário.
  - Em `jogo.html` bloco `@if` com `data-testid="fixed-weekdays"` exibindo `"Dias fixos: ..."` e nota `"A mensalidade mensal cobre todos os dias selecionados, sem custo adicional."` quando 2+ dias.
  - Verificar que a lista de jogos exibida não filtra localmente só pelo `weekday` único legado (mostrar datas de todos os dias retornados pelo backend); preservar `<app-proximos-jogos>`, `<app-sortear-times>`, `<app-jogo-avulsos>` e fluxos diários exatamente como estão. Não introduzir rateio de aluguel por jogo no mensal.
  - Testes em `jogo.spec.ts` cobrindo exibição multi-dia, ausência no diário, lista com datas de dias diferentes e zero HTTP extra do bloco.
- **Fora de escopo:**
  - Editar subpastas `proximos-jogos/**`, `sortear-times/**`, `avulsos/**`, `jogo-api.service.ts`, `jogo.model.ts`, `app.spec.ts`, `rachas/**` ou `gateway/**`.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/features/jogo/jogo.ts`, `jogo.html`, `jogo.css`, `jogo.spec.ts` e `jogo-create.spec.ts` (só se necessário)
- **Critérios de Aceite:**
  - Mensal exibe todos os dias fixos (`Dias fixos: Terça-feira, Quinta-feira`) e mensagem de mensalidade única sem custo adicional com 2+ dias; diária não exibe o bloco novo.
  - Lista não é filtrada pelo `weekday` legado único no cliente e nenhum rateio por aluguel é adicionado no mensal; comportamento diário inalterado.
  - Zero requests extras do bloco; `cd app && npm run test:run` (100%) e `cd app && npm run build` passam.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-38 mergeada (FUT-42 backend recomendado para teste integrado)
- **Pode rodar em paralelo com quais IDs:** FUT-43, FUT-48, FUT-49
- **Prompt do agente:** `docs/arch/issues/fut-52-jogo-agenda-multidia.md` — abrir com `kimi -w fut-52-jogo-multidia --agent frontend-angular`.

---

## FUT-50 — Integração final da Home Racha (sem "Valor por membro" no mensal, card da quadra, Dar baixa/Estornar pres/tes e `lockedAt`)

- **ID:** `FUT-50`
- **Título:** Integração da Home Racha para o novo mensal
- **Agente responsável:** `frontend-angular`
- **História:** Como membra do racha, quero ver na Home Racha o vencimento da conta da quadra sem o card "Valor por membro" no mensal, com valores individuais iguais e estorno na lista para pres/tes, para acompanhar o mensal sem confusão de rateio.
- **Contexto:** Todas as peças já estão mergeadas: `VenueSummaryCard` (FUT-46), estornos no `RachaSummaryApiService` (FUT-49), config dentro de `RachaDetail` (FUT-48) e backend pronto (FUT-40/41). Esta issue é a **única dona de `app.spec.ts`** no Lote 4.
- **Escopo:**
  - Envolver `.per-member-card` ("Valor por membro") em `@if (current.mode === 'diaria')` em `rachas.html` (some totalmente no mensal; diária inalterada). Não editar `summary/**`.
  - No `mensal` renderizar `<app-venue-summary>` no lugar do antigo card simples de `dueLabel` (`VenueSummaryCard` importado literalmente nos `imports`); manter `remaining-card` e cards diários inalterados. Listener `(changed)` opcional/local que não quebre mocks.
  - Lista mensal exibindo `amountCents` individual da linha (igual para membros e externos, sem cálculo na UI); botão **Dar baixa** (pendentes) e novo botão **`Estornar`** (pagas, `aria-label` com nome) visíveis **apenas** para `presidente`/`tesoureira` (`canSettleMonthly`) e nunca quando `lockedAt`.
  - Handler de estorno identificando externo vs membro do mesmo jeito que `settleMonthly` (chama `reverseExternalMonthlyFee` ou `reverseMonthlyFee` com mês do resumo), reutilizando a trava de lista (`settlingUserId` ou equivalente) que **só libera após a recarga GET `/monthly-fees` pós-POST terminar** (padrão P3-05), com mensagens de erro em `settleError` (`role="alert"`).
  - Com `lockedAt`, ocultar botões de baixa/estorno (e mutação de papel na lista) e mostrar aviso `"Racha antigo — somente leitura"` mantendo `GET` e leitura do histórico.
  - Atualizar mocks de `GET /venue-accounts` nos **6 specs raiz** de `rachas/` e em `app/src/app/app.spec.ts` (e flush defensivo específico sem mascarar falhas), ajustando apenas asserções que esperavam "Valor por membro" no mensal/card antigo; adicionar testes novos (em `rachas-mensal-lote6.spec.ts` ou nos existentes) cobrindo remoção só no mensal, estorno membro/externo, trava até reload completo e `lockedAt`.
- **Fora de escopo:**
  - Editar qualquer subpasta de `rachas/` (`summary/**`, `team-config/**`, `venue-summary/**`, `racha-detail/**` etc.), `features/caixa/**`, `app.ts`/`app.html` ou `core/**`.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/features/rachas/rachas.ts`, `rachas.html`, `rachas.css`
  - Specs raiz: `rachas.spec.ts`, `rachas-app.spec.ts`, `rachas-settle-lock.spec.ts`, `rachas-task-payment.spec.ts`, `rachas-role-management.spec.ts`, `rachas-externals-integration.spec.ts` (todos em `app/src/app/features/rachas/`) e opcional novo `app/src/app/features/rachas/rachas-mensal-lote6.spec.ts`
  - `app/src/app/app.spec.ts` (única dona no Lote 4)
- **Critérios de Aceite:**
  - `Valor por membro` não existe no DOM do mensal e `app-venue-summary` está montado; no diário `.per-member-card` continua e `app-venue-summary` ausente.
  - Valores da lista mensal vêm de `amountCents` iguais (membros e externos), e Dar baixa/Estornar aparecem só para pres/tes (nunca `membro` ou `lockedAt`), chamando `settle`/`/reverse` corretos de membro e externo.
  - Trava de botões da lista permanece ativa até o GET de recarga pós-operação concluir; `lockedAt` mostra aviso somente leitura e oculta ações.
  - Mocks em `app.spec.ts` e nos specs raiz de `rachas` fazem `cd app && npm run test:run` passar 100% e `cd app && npm run build` passar.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** todas FUT-37..FUT-49 e FUT-52 mergeadas
- **Pode rodar em paralelo com quais IDs:** FUT-51
- **Prompt do agente:** `docs/arch/issues/fut-50-home-racha-mensal-integracao.md` — abrir com `kimi -w fut-50-home-mensal --agent frontend-angular`.

---

## FUT-51 — Integração do log somente leitura e novos kinds no Caixa

- **ID:** `FUT-51`
- **Título:** Montar histórico de auditoria somente leitura no Caixa e ampliar `LedgerEntryKind` com rótulos e sinais corretos
- **Agente responsável:** `frontend-angular`
- **História:** Como membra do racha, quero ver no Caixa o log imutável de auditoria ao lado do extrato com labels claros para quadra e transferências, para prestação de contas completa.
- **Contexto:** `FinanceLogsSection` (`app-finance-logs`, FUT-47) pronta e autossuficiente. `LedgerEntryKind` e `kindLabel` estão limitados hoje (`caixa.model.ts`/`caixa.ts`). `app.spec.ts` usa `StubCaixa` (não precisa ser tocado e **não pode** ser tocado nesta issue).
- **Escopo:**
  - `caixa.model.ts`: `LedgerEntryKind` ampliado para `'charge_payment' | 'reversal' | 'monthly_fee_payment' | 'avulso_payment' | 'venue_payment' | 'transfer_in' | 'transfer_out'`; campos novos opcionais/nullable em `LedgerEntry` se necessário (`venueMonthlyAccountId?` etc.) sem tornar campos existentes obrigatórios.
  - `caixa.ts` `kindLabel` mapeando: `charge_payment` → `"Pagamento Pix"`, `reversal` → `"Estorno"`, `monthly_fee_payment` → `"Mensalidade recebida"`, `avulso_payment` → `"Avulso recebido"`, `venue_payment` → `"Mensalidade da quadra"`, `transfer_in` → `"Saldo recebido do racha anterior"`, `transfer_out` → `"Saldo transferido para novo racha"`. Sinal/cor do valor no extrato baseado em `signedAmountCents` (negativo em `venue_payment`/`transfer_out`/estorno de recebimento; positivo em entradas e estorno de pagamento da quadra).
  - Montar `<app-finance-logs />` ao final do template do Caixa para mensal e diária (fora de blocos condicionais de lista de cobranças vazia), importando `FinanceLogsSection` literalmente.
  - Preservar 100% das funções atuais do Caixa real (saldo, charges diárias e baixa/estorno com suas regras, mensagens `MONTHLY_USE_MONTHLY_FEES` e demais códigos, filtros/avisos/estados).
  - Atualizar specs raiz de `caixa/` (`*.spec.ts` e `caixa-test-utils.ts` se necessário) mockando `GET /finance-logs` e adicionar testes de montagem do log (zero botões nele), labels dos 7 kinds e sinais do extrato. **Proibido** editar `app.spec.ts` e `caixa/finance-logs/**`.
- **Fora de escopo:**
  - `app/src/app/app.spec.ts`, `caixa/finance-logs/**`, `rachas/**`, CSV/clearing/caixinha inexistentes.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:**
  - `app/src/app/features/caixa/caixa.ts`, `caixa.html`, `caixa.css`, `caixa.model.ts`, `caixa-test-utils.ts` (se necessário)
  - `app/src/app/features/caixa/*.spec.ts` (apenas arquivos `*.spec.ts` diretamente na raiz de `caixa/`, incluindo novo `caixa-finance-logs.spec.ts` opcional — sem subpastas)
- **Critérios de Aceite:**
  - `<app-finance-logs>` visível no Caixa para mensal e diária com histórico carregado de `/finance-logs` e zero botões/links internos.
  - Os 7 `LedgerEntryKind` têm tipagem e rótulos corretos e o extrato respeita o sinal real de `signedAmountCents` (`venue_payment` e `transfer_out` negativos, `transfer_in` positivo).
  - Funções atuais do Caixa preservadas integralmente; `app.spec.ts` e `finance-logs/**` intocados; `cd app && npm run test:run` (100%) e `cd app && npm run build` passam.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-47 mergeada (e recomendado FUT-41 backend na base)
- **Pode rodar em paralelo com quais IDs:** FUT-50
- **Prompt do agente:** `docs/arch/issues/fut-51-caixa-log-integracao.md` — abrir com `kimi -w fut-51-caixa-log --agent frontend-angular`.

---

# Incremento Lote 7 — Melhorias UX/UI para Rachas Mensais (FUT-53 a FUT-68)

Incremento definido em sessão de **brainstorm e planejamento em 2027-01-01** (**zero implementação de código nesta sessão**), posterior ao Lote 6 (FUT-37..FUT-52). Escopo exclusivo de UX/UI e fluxos de rachas **mensais**, sem alterar as regras já fechadas dos épicos anteriores (Caixa, Racha Mensal, Jogos, WhatsApp, Monetização) nem a autenticação JWT existente.

- **Spike completa para o Tech Lead:** `docs/arch/PLANO-LOTE7.md` (FATOs com fonte, 15 perguntas do brainstorm respondidas, assunções aprovadas, contratos JSON/SQL determinísticos, CSS e riscos).
- **Prompts completos de execução (template existente):** arquivos `docs/arch/issues/fut-53-*.md` a `fut-68-*.md`, no formato de `prompts/issue-template.md` consolidado em `docs/arch/issues/` (`.github/ISSUE_TEMPLATE/` não existe no repo — verificado em 2027-01-01; nenhum formato novo criado). Cada prompt é autocontido, com lista de leitura mínima (proibido ler este BACKLOG inteiro na sessão de execução), worktree própria, arquivos permitidos disjuntos, comandos de teste exatos e handoff de até 15 linhas.

## Dúvidas do brainstorm respondidas (decisões do usuário — resumo; detalhes na spike §2)

Usuário aprovou as recomendações do PO ("ok, seguir padrão do projeto e para css considerar minimalista e de fácil componentização") e confirmou execução da documentação ("seguir"):
1. **Multi-dias com horário próprio:** pares `dia + horário` (`scheduleSlots: [{ weekday, startTime }]`), label `Dias da semana do racha`, 1 a 7 dias **sem repetir dia da semana**, coluna `teams.schedule_slots` jsonb sincronizada com `weekdays`/`weekday`/`start_time` (fallback retrocompatível para `weekdays` legados). Vale na criação e no `PATCH`/Configurar (presidente). Reservas mensais engatilhadas por slot com mínimo 3 datas futuras.
2. **Ícones Lucide e mobile:** `dar baixa` = `circle-check`, `estorno` = `rotate-ccw`, `title` + `aria-label` em todos; mobile com **kebab (`ellipsis-vertical`) por linha abrindo bottom sheet** próprio (sem lib nova).
3. **Bola múltipla:** flag `has_ball` por membro (`memberships`) e por externo (`team_externals`), estado atual sem histórico, toggle só pres/tes via `PUT /api/teams/{teamId}/ball-holders`, ícone Lucide inline ao nome. Legado `PATCH /ball-holder` e `ball_holder_*` preservados.
4. **Modal externo:** modal isolado novo reutilizando `POST /externals` existente (`nickname` 2–80), acionado por botão `Adicionar membro externo` acima da tabela; externos na tabela com selo `Externo`.
5. **Baixa com tarefa e estorno:** botão `Pagar com tarefa` removido **no mensal**. Fluxo: `Dar baixa` → modal com valor/mês/nome e `Confirmar baixa` ou `Dar baixa com tarefa` (pres/tes) → `TaskPaymentModal` reutilizado → 1 POST atômico `/monthly-fees/task-settle`. Mensalidade fica `PAID` (reduz `remainingCents`) **sem entrada positiva em `ledger_entries`** (saldo do Caixa inalterado). `reverse` volta `PENDING`, remove tarefa associada em `payment_task_settlements` (e só gera `reversal` financeiro quando houve entrada financeira original) gravando log append-only em `team_finance_logs` (nunca apaga auditoria).
6. **Tabela clean + scroll infinito:** tabela semântica sem bordas laterais, divisórias horizontais finas 1px, CSS minimalista encapsulado e componente desacoplado (`MembersTable` com `input()`/`output()`); carrega **10 primeiros** e avança de 10 em 10 por `IntersectionObserver` em lotes no client sobre a lista mensal agregada (com botão fallback `Carregar mais`).
7. **Rename card:** no mensal `Valor de mensalidades restante para receber` (mesmo `remainingCents`, zero mudança de cálculo). Na diária continua `Quanto falta para pagar a quadra`.
8. **Jogos:** `Sortear` e `Adicionar avulso` (ícone `user-plus` + label) dentro do card do próximo jogo no mensal, reutilizando os modais atuais via projeção. No mensal botão `Não vou comparecer` (toggle com `Desfazer` antes do corte); mensalista/externo sem `declined` projetado em `confirmed`/`confirmedCount` (entra no sorteio sem gravar RSVP fictício); avulso lançado sempre confirmado (removível por pres/tes como hoje). Diária mantém `Vou comparecer`/`Não vou` e layout atuais.
9. **Caixa:** section `Rateio do aluguel` **some completamente no mensal** (diária 100% intacta). `Extrato do caixa` mantém estética e usa `GET /ledger?limit=10&offset=...` com `hasMore` e scroll infinito no mensal; `FinanceLogsSection` não muda.
10. **Não-regressão transversal:** racha diária preserva integralmente UI, posições, botões (incluindo `Pagar com tarefa` com `taskGameId`), labels, cálculos, permissões, endpoints e fluxos.

## Regras globais específicas do Lote 7 (adicionais às regras gerais do projeto)

- **Não-regressão obrigatória literal:** toda issue abaixo inclui nos Critérios de Aceite o item **"Racha diária mantém o comportamento atual"** e testes específicos provando a diária intacta. Alterações condicionais no front devem usar `@if` por `paymentFrequency === 'mensal'` (nunca substituir markup da diária).
- **OpenAPI e migration únicos e congelados:** somente **FUT-53** edita `docs/arch/openapi-slice1.yaml` e cria `gateway/internal/team/migrations/008_ux_mensal.sql` + variável `Lote7UxMigrationSQL` em `migrations.go` + execução em `gateway/cmd/api/main.go`. Após FUT-53 mergeada, OpenAPI e migration 008 ficam **congelados** — nenhuma outra issue cria/edita `.sql` ou toca `main.go`/OpenAPI; divergência real = bloqueio reportado ao Tech Lead. Pacotes Go de teste podem concatenar `team.Lote7UxMigrationSQL` apenas em seus próprios `*_test.go`.
- **Isolamento de pacotes Go:** `fees` escreve SQL direto em `payment_task_settlements` sem importar `paymenttasks`; nenhum pacote importa outro pacote de domínio; `booking`, `ledger` e `fees` não editam `team` de produção. Toda rota privada usa `AuthMiddleware` e checagem de membership/papel (cross-team `403`/`404`, `membro` em ação pres/tes `403 FORBIDDEN_ROLE`).
- **Isolamento de pastas Angular e anti-overlap:** nenhuma issue Angular toca `app.ts`, `app.html` ou `core/auth/**` (e `provideRouter` continua proibido). Componentes novos nascem em pastas próprias e desacopladas na Wave 2; só na Wave 3 (após merge dos filhos) FUT-65 integra `rachas.ts/html/css` e FUT-67 integra `features/jogo/**`, em paralelo por terem áreas disjuntas. Regras Angular 22 do projeto (`@Service()` + `inject()`, signals imutáveis, Signal Forms sem `ngModel`/`name` em `[formField]` — regra NG8022, `@if`/`@for`, Lucide literal, sem `any`, sem `standalone: true` manual, touch targets ≥44px) continuam valendo.

## Tabela de lotes paralelizáveis e dependências (worktrees a partir da `main` local commitada)

| Wave / Lote | Pré-condição de merge na `main` local | Issues em paralelo (1 sessão/worktree por issue) | Agentes | Por que não colidem / observação |
|---|---|---|---|---|
| **Wave 1** | Base atual limpa | **FUT-53**, **FUT-58** | `go-developer` (FUT-53), `frontend-angular` (FUT-58) | FUT-53 só `gateway/**` + `openapi-slice1.yaml`; FUT-58 só `core/team/team.model.ts` + spec novo. |
| **Wave 2** | **FUT-53 e FUT-58** mergeadas | **12 em paralelo:** FUT-54, FUT-55, FUT-56, FUT-57 (Go) e FUT-59, FUT-60, FUT-61, FUT-62, FUT-63, FUT-64, FUT-66, FUT-68 (Angular) | 4 `go-developer` + 8 `frontend-angular` (worktrees separadas; máquina humana pode limitar concorrência real por CPU, arquivos não colidem) | Go em 4 pacotes disjuntos (`team`, `booking`, `fees`, `ledger`). Angular em globs disjuntos: `create-racha-form/`, `team-config/`, `members-table/` (novo), `external-modal/` (novo), `settle-modal/`+arquivos listados de `task-payment/`, `racha-detail/`, `proximos-jogos/`, `caixa/`. Imports cruzados são só leitura. |
| **Wave 3** | **FUT-61, FUT-62, FUT-63, FUT-64** mergeadas para abrir FUT-65; **FUT-66** mergeada para abrir FUT-67 (toda a Wave 2 mergeada é o caminho mais simples) | **FUT-65** e **FUT-67** em paralelo (2 integrações) | 2 `frontend-angular` | FUT-65 só toca `rachas.*` raiz, specs `rachas/*.spec.ts` raiz e `summary/{model,api}` (+ exceções estritas de spec); FUT-67 só toca `features/jogo/**`. |

**Mapeamento dos lotes A–I sugeridos no enunciado:**
- **A (backend multi-dias):** FUT-53 + FUT-54 (`PATCH`) + FUT-55 (`EnsureNext`).
- **B (bola + externo + tarefa/estorno backend):** FUT-53 (schema/contrato; CRUD de externo já existe) + FUT-54 (bola) + FUT-56 (tarefa/estorno).
- **C (paginação):** FUT-57 (`ledger` server-side) + FUT-61/FUT-65 (membros em lotes client-side — decisão de agregação justificada na spike §2 item 8).
- **D (criar racha FE):** FUT-58 + FUT-59 (+ FUT-60 para Configurar).
- **E (Home Racha UI):** FUT-61 + FUT-62 + FUT-64 + integração FUT-65.
- **F (fluxos Home Racha):** FUT-56 (Go) + FUT-63 + integração FUT-65.
- **G (Jogos):** FUT-55 (`confirmed` implícito) + FUT-66 + FUT-67.
- **H (Caixa):** FUT-57 + FUT-68.
- **I (Tech lead / spike):** concluído nesta sessão em `docs/arch/PLANO-LOTE7.md`.

---

## FUT-53 — Contrato OpenAPI Lote 7, migration 008 e `scheduleSlots` base em `team` Go

- **ID:** `FUT-53`
- **Título:** OpenAPI congelado do Lote 7, migration 008 (`schedule_slots`/`has_ball`) e `scheduleSlots` no create/read de `team`
- **Agente responsável:** `go-developer`
- **História:** Como organizadora de um racha mensal, quero cadastrar múltiplos dias com horários próprios persistidos num contrato único, para que backend e frontend evoluam em paralelo sem conflito.
- **Contexto:** Lote 6 já tem `weekdays` e `start_time` único; falta horário por dia. Única issue do lote que toca OpenAPI, migration nova e `main.go` (boot da migration).
- **Escopo:**
  - Criar `008_ux_mensal.sql` idempotente adicionando `teams.schedule_slots jsonb NOT NULL DEFAULT '[]'::jsonb`, `memberships.has_ball boolean NOT NULL DEFAULT false` e `team_externals.has_ball boolean NOT NULL DEFAULT false`; expor `Lote7UxMigrationSQL` em `migrations.go` e aplicar no `newPool` após 007.
  - Tipo `ScheduleSlot` (`weekday`, `startTime`), `Team.scheduleSlots` (array sempre presente) e `CreateTeamRequest.scheduleSlots` opcional com normalização/validação (1..7, weekday canônico único, `HH:MM` 24h) e sincronia `weekdays`/`weekday`/`start_time` + fallback de `weekdays` legados; leitura deriva fallback quando coluna `[]`.
  - Atualizar OpenAPI preservando 100% do anterior: `ScheduleSlot` em `Team`/Create/PATCH, `PUT /ball-holders` e `hasBall` em members/externals, `POST /monthly-fees/task-settle` (retorno igual ao item de payment-task existente), nota de tarefa nos `/reverse`, `GET /ledger` com `offset`/`limit`/`hasMore` e descrição de `confirmed` implícito no mensal.
- **Fora de escopo:** lógica de PATCH `scheduleSlots` (FUT-54), handlers `ball-holders` (FUT-54), `booking` (FUT-55), `task-settle`/`reverse` (FUT-56), paginação real `ledger` (FUT-57), editar `.sql` 002–007 ou `app/**`.
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:** `gateway/internal/team/**` (sem editar `.sql` existentes nem blocos antigos de `migrations.go`), `gateway/cmd/api/main.go` (só bloco `pool.Exec` da 008), `gateway/cmd/api/main_test.go`, `docs/arch/openapi-slice1.yaml`
- **Critérios de Aceite:**
  - Migration 008 roda 2x sem erro, `Lote7UxMigrationSQL` exportado e aplicado no boot; nenhuma tabela nova nem `.sql` antigo alterado.
  - Create mensal com terça 10:00 e quinta 22:00 persiste/devolve ambos com horários próprios e sincronia legada; fallback só com `weekdays` aceito; inválidos/repetidos/>7 → `400`; GET deriva fallback para coluna `[]`.
  - OpenAPI YAML válido com todo o delta acima e schemas/rotas anteriores intactos; `POST /teams` sem Bearer `401`; testes de `team`/`main` passam.
  - **Racha diária mantém o comportamento atual** (criação/leitura diária não mudam `weekday`, `start_time` nem validações; `scheduleSlots` fica vazio/não usado na diária).
- **Comando de teste:** `cd gateway && go test ./internal/team/... ./cmd/api/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-58
- **Prompt do agente:** `docs/arch/issues/fut-53-openapi-migration008-schedule-slots-base.md` — abrir com `kimi -w fut-53-ux-mensal-base --agent go-developer`.

## FUT-54 — `PATCH` com `scheduleSlots` e múltiplas bolas em `team` Go

- **ID:** `FUT-54`
- **Título:** Edição de `scheduleSlots` no PATCH e flag de bola por membro/externo (`PUT /ball-holders` + `hasBall` nas listagens)
- **Agente responsável:** `go-developer`
- **História:** Como presidente ou tesoureira, quero atualizar os dias/horários do mensal e marcar várias pessoas com a bola por flag individual, para refletir a logística real sem apagar o legado da diária.
- **Contexto:** `team` já tem `PATCH` com RBAC/logs e colunas `has_ball` de FUT-53. `PATCH /ball-holder` legado continua intocado.
- **Escopo:**
  - `PATCH` aceita `scheduleSlots` com RBAC de `weekdays` (só presidente), `lockedAt` 409, diária com slots não-vazio `400`, grava `schedule_slots` e sincroniza `weekdays`/`weekday`/`start_time` na tx com log append-only; `PATCH` só com `weekdays` preserva horários de dias mantidos.
  - `PUT /api/teams/{teamId}/ball-holders` (`targetType`/`targetId`/`hasBall`): pres/tes (`membro` 403, cross-team 403/404, `lockedAt` 409, alvo inválido 422), atualiza `has_ball` em `memberships` ou `team_externals` permitindo várias bolas e retornando `200` `{ targetType, targetId, hasBall }`.
  - `GET /members` e `GET /externals` incluem `hasBall` aditivo nos itens preservando envelopes e campos atuais.
- **Fora de escopo:** editar `main.go`, OpenAPI, `migrations.go` ou `.sql`, `PATCH /ball-holder` legado, outros pacotes Go ou `app/**`.
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:** `gateway/internal/team/**` (proibido editar `.sql` em `migrations/` e `migrations.go`)
- **Critérios de Aceite:**
  - `PATCH` mensal salva horários por dia e sincroniza legados com RBAC/logs/locks corretos; `PATCH` só com `weekdays` preserva horários existentes; cross-team `403/404` testado.
  - Várias bolas simultâneas funcionam via `PUT /ball-holders` com RBAC pres/tes e `hasBall` correto em `GET /members` e `GET /externals`.
  - `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` passam.
  - **Racha diária mantém o comportamento atual** (`PATCH /ball-holder`, `ballHolder` e configuração diária intactos).
- **Comando de teste:** `cd gateway && go test ./internal/team/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** FUT-53
- **Pode rodar em paralelo com quais IDs:** FUT-55, FUT-56, FUT-57 e todas as Angular da Wave 2
- **Prompt do agente:** `docs/arch/issues/fut-54-team-schedule-slots-patch-e-bolas.md` — abrir com `kimi -w fut-54-slots-patch-bolas --agent go-developer`.

## FUT-55 — `booking` Go: agenda por slot com horário próprio e confirmados implícitos no mensal

- **ID:** `FUT-55`
- **Título:** `EnsureNext` com horário de cada `scheduleSlot` e projeção de `confirmed` com não-declined no mensal
- **Agente responsável:** `go-developer`
- **História:** Como mensalista de um racha mensal, quero reservas nos horários de cada dia e constar confirmada por padrão a menos que diga "não vou", para fechar a lista e sortear times sem atrito.
- **Contexto:** `monthlyWindowTargetsMulti` já gera mínimo 3 datas mas com 1 `startTime`. `SortearTimes` do front consome `game.confirmed`. Regras novas apenas para `payment_frequency = 'mensal'`.
- **Escopo:**
  - `TeamSchedule` lê `schedule_slots` jsonb (fallback `weekdays`/`start_time`); função pura calcula ocorrências com `startTime` de cada slot (mínimo 3 datas futuras intercaladas, dedup e ordem crescente; caso 1 slot/single-day preserva janela atual).
  - `EnsureNext` mensal usa os novos alvos mantendo idempotência `EnsureGames` e `lockedAt` 409.
  - Projeção `confirmed`/`confirmedCount` em `GET /games`, `GET /games/{id}` (e retorno de jogos de `ensure-next`): no mensal, inclui membros ativos e externos ativos sem RSVP `declined` (sem INSERT em `game_rsvps`, `rsvpId: ""` nas implícitas) + confirmados explícitos deduplicados; `confirmedCount` coerente; consultas em lote/eficientes.
- **Fora de escopo:** editar produção de `team` (pode usar `team.Lote7UxMigrationSQL` só em testes da pasta), `main.go`, OpenAPI, migrations, `app/**` ou gravar RSVP padrão.
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:** `gateway/internal/booking/**`
- **Critérios de Aceite:**
  - Terça 10:00 e quinta 22:00 gera reservas futuras nesses dias/horários (`America/Bahia`), mínimo 3 datas, ordenadas e idempotentes; fallback `weekdays` funciona.
  - No mensal, membro/externo sem RSVP aparece em `confirmed` e `confirmedCount` e entra no sorteio; quem marca `declined` sai e volta com `confirmed` antes do corte; sem RSVP fictício no banco; cross-team preservado.
  - `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` passam com testes legados verdes.
  - **Racha diária mantém o comportamento atual** (`EnsureNext` diário retorna `[]`, `closes_at` -48h e `confirmed` só de RSVP explícito).
- **Comando de teste:** `cd gateway && go test ./internal/booking/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** FUT-53
- **Pode rodar em paralelo com quais IDs:** FUT-54, FUT-56, FUT-57 e todas as Angular da Wave 2 (inclusive FUT-66)
- **Prompt do agente:** `docs/arch/issues/fut-55-booking-horario-por-slot-e-confirmados-mensal.md` — abrir com `kimi -w fut-55-booking-slots-presenca --agent go-developer`.

## FUT-56 — `fees` Go: baixa atômica com tarefa (`task-settle`) e estorno revertendo tarefa

- **ID:** `FUT-56`
- **Título:** `POST /monthly-fees/task-settle` transacional e `reverse` revertendo baixa + tarefa com auditoria append-only
- **Agente responsável:** `go-developer`
- **História:** Como presidente ou tesoureira, quero quitar a mensalidade por tarefa numa única operação e desfazer tudo no estorno, para não ficar com baixa e tarefa dessincronizadas.
- **Contexto:** Hoje `payment-tasks` é overlay sem `PAID` nem Caixa. Decisão fechada: tarefa deixa mensalidade `PAID` e reduz `remainingCents`, **sem** crédito em `ledger_entries` (saldo do Caixa não muda). OpenAPI congelado em FUT-53.
- **Escopo:**
  - Rota `POST /api/teams/{teamId}/monthly-fees/task-settle` em `fees` (pres/tes, racha mensal, `month` `YYYY-MM`, `taskKey` nas 5 chaves, `note` 3–200 em `outros`/≤200 demais, alvo no time, `lockedAt` 409): tx única com `FOR UPDATE` atualiza `monthly_fees` para `PAID` (`payment_entry_id = NULL`), upsert via select-for-update+insert/update em `payment_task_settlements` do mês/alvo e insere log `fee.settle_task` em `team_finance_logs`; zero insert em `ledger_entries`; retorna `200` JSON com shape exato de `PaymentTaskItem` (`id` = id do settlement). `PAID` já paga em dinheiro → `409 MONTHLY_FEE_ALREADY_PAID`.
  - `reverseFee` (membro e externo): se houver entrada financeira original vigente (`monthly_fee_payment` — mesmo quando `payment_entry_id` foi zerado em teste), mantém `reversal` negativo; se não houver entrada financeira mas houver tarefa associada, reverte sem lançar débito financeiro; sem entrada e sem tarefa → mantém `409 ALREADY_REVERSED`. Em todo estorno válido volta `PENDING`, apaga a linha de `payment_task_settlements` do mês/alvo e grava novo log append-only (`fee.reverse`/`fee.reverse_task` com motivo e `actor_username`); nunca apaga `ledger_entries` nem `team_finance_logs`.
  - Fakes/testes atualizados para SQL direto sem importar `paymenttasks`/`ledger`.
- **Fora de escopo:** editar `main.go`, OpenAPI, migrations, `paymenttasks/**`, `ledger/**`, `team/**`, `booking/**`, `app/**` ou overlay legado `POST /payment-tasks`.
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:** `gateway/internal/fees/**`
- **Critérios de Aceite:**
  - `task-settle` grava `PAID` + tarefa + log atomicamente sem entrada no Caixa (`balanceCents` inalterado) e reduzindo `remainingCents`; RBAC pres/tes (`membro` 403), cross-team 403/404, validações 400/422 e `lockedAt` 409 testados.
  - `reverse` volta `PENDING` e remove tarefa com log novo append-only; ciclo tarefa→reverse→Pix e Pix→reverse→tarefa passa; duplo estorno `409` sem duplicar efeito; `reverse_pg_test.go` e specs antigos passam.
  - `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` passam.
  - **Racha diária mantém o comportamento atual** (`task-settle` rejeita racha diário sem efeito; settle/reverse de `charges` e overlay `/payment-tasks` inalterados).
- **Comando de teste:** `cd gateway && go test ./internal/fees/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** FUT-53
- **Pode rodar em paralelo com quais IDs:** FUT-54, FUT-55, FUT-57 e todas as Angular da Wave 2 (inclusive FUT-63)
- **Prompt do agente:** `docs/arch/issues/fut-56-fees-task-settle-e-estorno-tarefa.md` — abrir com `kimi -w fut-56-fees-task-settle --agent go-developer`.

## FUT-57 — `ledger` Go: `limit`/`offset`/`hasMore` em `GET /ledger`

- **ID:** `FUT-57`
- **Título:** Paginação `limit` (default 50, 1–100) e `offset` (`>=0`) com `hasMore` em `GET /api/teams/{teamId}/ledger`
- **Agente responsável:** `go-developer`
- **História:** Como membro de um racha mensal, quero carregar o extrato do Caixa de 10 em 10 lançamentos ao rolar a tela, para consultar o histórico rapidamente.
- **Contexto:** `getLedger` já aceita `limit` (default 50) sem `offset`/`hasMore`; `balanceCents` é `SUM` total. Contrato congelado em FUT-53; `finance-logs` não muda.
- **Escopo:**
  - `handler.go` parseia `limit` (`1..100`, default 50) e `offset` (`>=0`, default 0), inválidos → `400 VALIDATION_ERROR`.
  - `LedgerResponse` adiciona `HasMore bool` (`json:"hasMore"`); service/repo/busca SQL faz `LIMIT limit+1 OFFSET offset` com `ORDER BY e.created_at DESC, id DESC` (mesmos joins de `displayName`) calculando `hasMore` e fatiando; `balanceCents` segue `SUM` total; `entries` nunca `null`.
  - Manter `GetLedger` exportado compatível (wrapper com `offset=0`) ou ajustar chamadores internos/fakes dentro de `ledger/**`; fakes com mesma ordenação/fatia.
- **Fora de escopo:** filtro por tipo, mudar `finance-logs`, `main.go`, OpenAPI, migrations, outros pacotes ou `app/**`.
- **Área de arquivos exclusiva:** `gateway/` (para `go-developer`)
- **Arquivos permitidos:** `gateway/internal/ledger/**` (proibido alterar comportamento de `finance-logs` nem tocar fora do pacote)
- **Critérios de Aceite:**
  - `limit=10&offset=0/10` pagina sem repetir, `hasMore` correto na última página, `entries` nunca `null`, `balanceCents` sempre o saldo total do time; `limit` fora de 1–100 ou `offset` inválido → `400 VALIDATION_ERROR`; membership/cross-team preservado.
  - Sem query params retorna até 50 como hoje (apenas chave aditiva `hasMore`); testes antigos de `ledger` passam e `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` verdes.
  - **Racha diária mantém o comportamento atual** (fetch sem params continua trazendo até 50 recentes e mesmo saldo; settle/reverse/rateio diários inalterados).
- **Comando de teste:** `cd gateway && go test ./internal/ledger/...` (foco) e aceite final `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`
- **Depende de:** FUT-53
- **Pode rodar em paralelo com quais IDs:** FUT-54, FUT-55, FUT-56 e todas as Angular da Wave 2 (inclusive FUT-68 via mocks)
- **Prompt do agente:** `docs/arch/issues/fut-57-ledger-paginacao-offset-has-more.md` — abrir com `kimi -w fut-57-ledger-paginacao --agent go-developer`.

---

## FUT-58 — Tipos `ScheduleSlot` em `core/team` Angular

- **ID:** `FUT-58`
- **Título:** `ScheduleSlot` e `scheduleSlots?` opcional em `Team`, `CreateTeamRequest` e `UpdateTeamConfigRequest`
- **Agente responsável:** `frontend-angular`
- **História:** Como desenvolvedora das telas de racha mensal, quero tipos centralizados para pares dia/horário em `core/team`, para enviar e ler horários próprios sem duplicar interfaces nem quebrar literais antigos.
- **Contexto:** `core/team/team.model.ts` já usa campos novos opcionais para compatibilidade de tipos; `TeamApiService` repassa body nos métodos existentes.
- **Escopo:**
  - Exportar `ScheduleSlot { weekday: string; startTime: string }` e `scheduleSlots?: ScheduleSlot[]` opcional em `Team`, `CreateTeamRequest` e `UpdateTeamConfigRequest`.
  - Criar spec novo `team-schedule-slots.spec.ts` com `HttpTestingController` provando envio dos slots no `createTeam` e `updateTeamConfig` e compilação de literal legado sem `scheduleSlots`.
- **Fora de escopo:** editar `team-api.service.ts` ou `team-context.ts`, campos em `SwitchFrequencyRequest`, componentes ou `gateway/**`.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** `app/src/app/core/team/team.model.ts` (só adição opcional) e `app/src/app/core/team/team-schedule-slots.spec.ts` (novo)
- **Critérios de Aceite:**
  - Tipos opcionais exatos; literais `Team` antigos compilam; specs provam body com `scheduleSlots` e headers Bearer em POST/PATCH.
  - Sem `any`; `cd app && npm run test:run` e `cd app && npm run build` passam.
  - **Racha diária mantém o comportamento atual** (payloads sem `scheduleSlots` continuam idênticos e válidos).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** FUT-53
- **Prompt do agente:** `docs/arch/issues/fut-58-core-team-schedule-slots-tipos.md` — abrir com `kimi -w fut-58-team-slots-types --agent frontend-angular`.

## FUT-59 — Criar racha mensal: `Dias da semana do racha` com pares dia + horário

- **ID:** `FUT-59`
- **Título:** Substituir `dia da semana` único por `Dias da semana do racha` (múltiplos dias cada um com seu horário) no form mensal
- **Agente responsável:** `frontend-angular`
- **História:** Como organizadora de um racha mensal, quero escolher vários dias e o horário reservado de cada um, para criar a agenda real da quadra sem ficar presa a um único horário.
- **Contexto:** Form mensal hoje usa checkboxes `weekdays` e `startTime` único; backend do lote aceita `scheduleSlots`. Diária usa select único `weekday` + `startTime`.
- **Escopo:**
  - `scheduleSlots: ScheduleSlot[]` no model (1 linha inicial derivada de `weekday`/`startTime` defaults), editor `<fieldset><legend>Dias da semana do racha</legend>` com linhas select 7 dias canônicos + input `time` (binding manual tipado sem `ngModel`) + remover (`LucideX`, mínimo 1) e botão adicionar (`LucidePlus`, máx 7) e erros após touched/submit bloqueando POST inválido.
  - Validação pura: 1..7, dias canônicos sem repetir, `HH:MM` válido; mensal envia `scheduleSlots` + `weekdays` + `weekday` + `startTime` sincronizados do 1º slot; diária mostra campo único atual e envia body atual **sem** `scheduleSlots`; reset pós-201 limpa tudo.
- **Fora de escopo:** `team.model.ts`, `team-config/**`, `rachas.*`, `gateway/**` ou dois horários no mesmo dia.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** `app/src/app/features/rachas/create-racha-form/**`
- **Critérios de Aceite:**
  - Mensal não mostra `weekday` único e exibe `Dias da semana do racha` com pares dia/horário; 1–7 linhas sem dia repetido e `HH:MM` válido, bloqueando POST com erro claro quando inválido.
  - POST mensal envia `scheduleSlots` (ex.: terça 10:00/quinta 22:00) e `weekdays`/`weekday`/`startTime` sincronizados + campos mensais atuais; labels associadas, touch targets ≥44px, sem NG8022/`any`/`ngModel`; `test:run` e `build` verdes.
  - **Racha diária mantém o comportamento atual** (campo único `weekday`/`startTime` e body diário legado intactos).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-58
- **Pode rodar em paralelo com quais IDs:** FUT-60, FUT-61, FUT-62, FUT-63, FUT-64, FUT-66, FUT-68 (e FUT-54..57)
- **Prompt do agente:** `docs/arch/issues/fut-59-create-racha-dias-semana-horarios.md` — abrir com `kimi -w fut-59-create-slots --agent frontend-angular`.

## FUT-60 — `TeamConfigPanel` editando `scheduleSlots` no mensal

- **ID:** `FUT-60`
- **Título:** Edição de pares `Dias da semana do racha` (dia + horário) no modal Configurar do racha mensal
- **Agente responsável:** `frontend-angular`
- **História:** Como presidente de um racha mensal, quero corrigir os horários individuais dos dias depois de criado, para manter as reservas alinhadas à quadra sem recriar o grupo.
- **Contexto:** Painel de config já edita `weekdays` só para presidente no modal de edição. Virada `switch-frequency` é regra fechada do Lote 6 e não entra.
- **Escopo:**
  - `EditConfigModel` recebe `scheduleSlots` inicializado de `team.scheduleSlots` (fallback `weekdays`/`startTime`); na edição mensal de `presidente` mostra editor local de pares (select + time, 1–7, sem repetir, labels associadas) no lugar dos checkboxes `weekdays`, sem `ngModel`.
  - Validação local impede PATCH inválido; PATCH mensal do presidente envia `scheduleSlots` + `weekdays` coerentes (e `weekday`/`startTime` de forma tipada se previstos no tipo — backend sincroniza); tesoureira e diária enviam exatamente payload de hoje.
  - Testes na pasta para slots preenchidos/fallback, bloqueio inválido e RBAC tesoureira.
- **Fora de escopo:** `SwitchConfigModel`/`switch-frequency`, `create-racha-form/**`, `core/**`, `rachas.*`, `racha-detail/**` (se spec externo `racha-detail-config.spec.ts` precisar ajuste de seletor, reportar e deixar para FUT-65 — não editar fora da pasta), `gateway/**`.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** `app/src/app/features/rachas/team-config/**`
- **Critérios de Aceite:**
  - Presidente edita pares `Dias da semana do racha` no mensal e salva PATCH com `scheduleSlots` e `weekdays` coerentes (fallback inicial preserva horários atuais); inválidos não enviam PATCH; tesoureira não vê o editor e mantém payload atual.
  - Touch targets ≥44px, sem `any`/`ngModel`/NG8022; testes focados e build passam (qualquer spec fora da pasta não ajustável reportado explicitamente com evidência, sem editá-lo).
  - **Racha diária mantém o comportamento atual** (campos e body de configuração da diária exatamente como hoje, sem `scheduleSlots`).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-58 e FUT-53
- **Pode rodar em paralelo com quais IDs:** FUT-59, FUT-61, FUT-62, FUT-63, FUT-64, FUT-66, FUT-68 (e FUT-54..57)
- **Prompt do agente:** `docs/arch/issues/fut-60-team-config-schedule-slots-mensal.md` — abrir com `kimi -w fut-60-config-slots --agent frontend-angular`.

## FUT-61 — `MembersTableComponent` isolado (tabela clean, 10 + scroll infinito, Lucide, mobile bottom sheet, bola e papel)

- **ID:** `FUT-61`
- **Título:** Componente `app-members-table` desacoplado com CSS minimalista, lotes de 10 por `IntersectionObserver` e ações por papel
- **Agente responsável:** `frontend-angular`
- **História:** Como organizadora de um racha mensal, quero uma tabela de mensalistas limpa, minimalista e confortável no celular, com ações discretas em ícones e a bola visível na linha, para gerenciar a lista sem poluição visual.
- **Contexto:** CSS minimalista e de fácil componentização; épico só mensal; integração posterior via `input()`/`output()` por FUT-65. Fonte única de ações por linha compartilhada desktop/mobile; `Estornar` disponível para toda linha `PAID` (backend reverte tarefa junto).
- **Escopo:**
  - `MembersTable` + `MemberTableRow`/`MemberTableAction` locais e `memberTableActionsFor` puro; inputs (`rows`, `canManage`, `canEditBall`, `canManageExternals`, `canManageRoles`, `locked`, `busyRowKey`, `referenceDate`, `batchSize` default 10) e outputs (`settleRequested`, `reverseRequested`, `toggleBallRequested`, `inviteExternalRequested`, `removeExternalRequested`, `roleChangeRequested`).
  - Tabela semântica `<table>` sem bordas laterais (só divisórias horizontais finas 1px, sem zebra pesada/sombra, hover/focus sutis), `limit 10` inicial + `IntersectionObserver` em lotes de 10 com `linkedSignal`/reset na troca de rows + botão fallback `Carregar mais` até o último membro e contador.
  - Ícone `LucideVolleyball` inline ao nome (toggle `aria-pressed` para pres/tes, leitura para demais — múltiplas bolas OK); papel `Externo` e `<select>` de papel minimalista quando `canManageRoles` (preservar promoção de tesoureira); `ChargeButton` existente reutilizado como ícone quando aplicável; botões Lucide `circle-check` (`title="Dar baixa"`), `rotate-ccw` (`title="Estornar"`), `user-plus`, `X` com `aria-label` descritivo e ≥44px; **sem** botão `Pagar com tarefa` e sem `Desfazer` legado de overlay.
  - Mobile (≤767px): kebab `LucideEllipsisVertical` por linha abrindo bottom sheet acessível (`role="dialog"`, Esc, backdrop, foco gerenciado) listando `memberTableActionsFor` em ícone+texto.
- **Fora de escopo:** qualquer HTTP no componente, editar `rachas.*`, `summary/**`, `charge-button/**` ou adicionar Material/PrimeNG; botão `Pagar com tarefa` ou paginador Anterior/Próxima.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** `app/src/app/features/rachas/members-table/**` (novos arquivos apenas aqui)
- **Critérios de Aceite:**
  - Tabela clean sem bordas laterais renderiza inicialmente 10 linhas e carrega de 10 em 10 até o fim (testado via botão fallback e lógica de lotes); bola inline permite múltiplas bolas e toggle autorizado.
  - `Dar baixa`/`Estornar` são ícones Lucide com `title` e `aria-label` ≥44px, sem `Pagar com tarefa` no DOM; mobile tem kebab abrindo bottom sheet com mesmas ações e fechamento por item/backdrop/Esc; select de papel emite evento só para presidente permitido.
  - Testes Vitest na pasta cobrindo lotes, bola, captions, ausência de `Pagar com tarefa`, bottom sheet e papel passam; `cd app && npm run test:run` e `cd app && npm run build` verdes sem `any`/`ngModel`.
  - **Racha diária mantém o comportamento atual** (componente novo isolado não edita nem é usado por `rachas.*` nesta issue).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** todas as outras da Wave 2 e Wave 1 (FUT-53..64 exceto ela mesma, FUT-66, FUT-68)
- **Prompt do agente:** `docs/arch/issues/fut-61-members-table-clean-componente.md` — abrir com `kimi -w fut-61-members-table --agent frontend-angular`.

## FUT-62 — Modal isolado de membro externo (`ExternalMemberModal`)

- **ID:** `FUT-62`
- **Título:** Modal `app-external-member-modal` com Signal Forms (`nickname` 2–80) e service próprio `POST /externals`
- **Agente responsável:** `frontend-angular`
- **História:** Como integrante do racha mensal, quero abrir um modal acima da lista de membros para cadastrar alguém sem conta no app, para mantê-la na tabela sem poluir o Detalhe do racha.
- **Contexto:** Endpoint `POST /api/teams/{teamId}/externals` (`{ nickname }` → item externo) já existe. Service próprio na pasta para não editar `racha-detail` em paralelo com FUT-64. Padrão de modal/foco do `TaskPaymentModal`.
- **Escopo:**
  - `ExternalMemberApiService` local `@Service()` com `addExternal(teamId, nickname)` trim 2–80 e Bearer do `AuthService` existente.
  - `ExternalMemberModal` com inputs `open`, `teamId` e outputs `closed`, `saved` (emite item e não auto-fecha); único campo `nickname` (2–80 trim) com label associada e `[formField]` sem `name`/`maxlength` manual; botões `Adicionar membro externo` (submit) e fechar/cancelar.
  - Acessibilidade: `role="dialog"`, `aria-modal`, foco inicial/trap Tab/Esc/restoreFocus, backdrop, bloqueio de fechamento durante `submitting()`, erro HTTP em `role="alert"` mantendo modal aberto; CSS minimalista local.
- **Fora de escopo:** telefone/observação/papel no payload, editar `racha-detail/**` ou `rachas.*`, auto-fechar no `saved`.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** `app/src/app/features/rachas/external-modal/**` (novos arquivos apenas aqui)
- **Critérios de Aceite:**
  - Modal abre com campo único `nickname` 2–80 validado e labels/touch targets adequados; POST envia `{ nickname }` trim com Bearer e emite `saved` sem auto-fechar; inválido não posta; erro HTTP mostra mensagem e mantém aberto.
  - Fecha por Cancelar/backdrop/Esc só quando `!submitting()`; specs com `HttpTestingController` e `httpMock.verify()` passam; `cd app && npm run test:run` e `cd app && npm run build` verdes.
  - **Racha diária mantém o comportamento atual** (nenhum arquivo de `racha-detail` ou `rachas` alterado — form inline da diária segue igual).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** todas as outras da Wave 2 e Wave 1
- **Prompt do agente:** `docs/arch/issues/fut-62-external-member-modal.md` — abrir com `kimi -w fut-62-external-modal --agent frontend-angular`.

## FUT-63 — `SettleConfirmModal` isolado + `monthlySettleMode` no `TaskPaymentModal`

- **ID:** `FUT-63`
- **Título:** Modal de confirmação `Dar baixa` → `Dar baixa com tarefa` e modo transacional em `TaskPaymentModal`
- **Agente responsável:** `frontend-angular`
- **História:** Como presidente ou tesoureira, quero clicar em Dar baixa e escolher entre confirmar recebimento ou pagar com tarefa no mesmo modal, para executar a baixa certa sem botão solto de tarefa.
- **Contexto:** `TaskPaymentModal` tem 5 tarefas + Outros + observação e emite `saved(PaymentTaskItem)` sem auto-fechar. Endpoint atômico novo `/monthly-fees/task-settle` retorna esse mesmo JSON shape. Modo default `false` preserva diária.
- **Escopo:**
  - Criar `SettleConfirmModal` (`app-settle-confirm-modal`) com inputs `open`, `memberName`, `amountCents`, `monthLabel`, `canUseTask`, `busy` e outputs `confirmMoney`, `chooseTask`, `closed`; exibe nome/valor BRL/mês, botão `Confirmar baixa` e opção `Dar baixa com tarefa` (só se `canUseTask`), fecha por Cancelar/backdrop/Esc só quando `!busy`.
  - `PaymentTasksApiService` adiciona `createMonthlySettle` fazendo POST `/api/teams/{teamId}/monthly-fees/task-settle` com `{ month, targetType, targetId, taskKey, note }` (sem `gameId`) retornando `Observable<PaymentTaskItem>`.
  - `TaskPaymentModal` adiciona input `monthlySettleMode` default `false`: quando true e `month` presente usa **um único** `createMonthlySettle` e emite `saved` sem auto-close (sem chamar `create` legado); quando true sem `month` mostra erro sem HTTP; quando false caminho idêntico ao atual; nota explicativa discreta quando em modo baixa mensal.
- **Fora de escopo:** editar `rachas.*`, chamar dois POSTs no modo tarefa, mudar `PAYMENT_TASK_OPTIONS` ou comportamento default (`false`).
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** `app/src/app/features/rachas/settle-modal/**` (novo) e em `task-payment/` apenas `task-payment-modal.ts`, `task-payment-modal.html`, `task-payment-modal.css`, `payment-tasks-api.service.ts`, `task-payment-modal.spec.ts`, `payment-tasks-api.service.spec.ts`
- **Critérios de Aceite:**
  - `SettleConfirmModal` mostra valor/mês/nome, `Confirmar baixa` e `Dar baixa com tarefa` condicional a `canUseTask`, com outputs corretos e acessibilidade.
  - `monthlySettleMode=true` faz 1 POST em `/monthly-fees/task-settle` com `month` e emite `saved` sem auto-fechar; `false` (default) continua postando `/payment-tasks` exatamente como antes e todos specs antigos de `task-payment` passam.
  - `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`/`ngModel`/NG8022.
  - **Racha diária mantém o comportamento atual** (fluxo de tarefa da diária por `gameId` usa `monthlySettleMode=false` e endpoint/comportamento legados intactos).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-53
- **Pode rodar em paralelo com quais IDs:** FUT-54..62, FUT-64, FUT-66, FUT-68
- **Prompt do agente:** `docs/arch/issues/fut-63-settle-modal-e-task-settle-mode.md` — abrir com `kimi -w fut-63-settle-task-modal --agent frontend-angular`.

## FUT-64 — `RachaDetail` sem bola e sem externos no mensal

- **ID:** `FUT-64`
- **Título:** Ocultar `.ball-section` e `.externals-section` de `Detalhe do racha` quando `paymentFrequency` for `mensal`
- **Agente responsável:** `frontend-angular`
- **História:** Como organizadora de um racha mensal, quero o Detalhe do racha apenas com os dados do racha e configurações, sem blocos de bola nem cadastro de externos, para deixar a tela limpa.
- **Contexto:** Bola irá para a linha da tabela e externo para modal + linha da tabela na integração FUT-65. Na diária essas sections são o único lugar dessas funções e devem continuar intactas. Inputs `canEditBall` e output `externalsChanged` mantidos por compatibilidade até FUT-65.
- **Escopo:**
  - Envolver `.ball-section` e `<section class="externals-section">` em `racha-detail.html` com `@if (!isMonthly()) { ... }` mantendo conteúdo diário idêntico.
  - Manter dados do racha, modalidade, detalhes mensais e `<app-team-config-panel />` visíveis; manter `canEditBall` input, `externalsChanged` output e métodos de bola/externo na classe para diária e compilação do caller atual.
  - Ajustar specs da própria pasta: mensal expandido sem essas sections; testes de interação de bola/externos rodando com fixture `diaria` provando que seguem funcionando.
- **Fora de escopo:** mover `<app-racha-detail>` no `rachas.html`, remover inputs/outputs/métodos, editar `team-config/**` ou specs fora da pasta.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** `app/src/app/features/rachas/racha-detail/**` (somente arquivos dentro desta pasta)
- **Critérios de Aceite:**
  - Com mensal expandido não há `.ball-section` (`Quem tá com a bola`/`Salvar bola`) nem `.externals-section` (form/lista de externos), mantendo dados do racha e painel de config; classe mantém inputs/outputs compatíveis compilando.
  - Specs da pasta cobrem mensal sem sections e diária com cadastro/edição funcionais; `cd app && npm run test:run` e `cd app && npm run build` passam.
  - **Racha diária mantém o comportamento atual** (seções `Quem tá com a bola` e `Pessoas sem conta no app` completas e funcionais no Detalhe diário).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** nenhuma
- **Pode rodar em paralelo com quais IDs:** todas as outras da Wave 2 (e Wave 1)
- **Prompt do agente:** `docs/arch/issues/fut-64-racha-detail-limpo-mensal.md` — abrir com `kimi -w fut-64-racha-detail-mensal --agent frontend-angular`.

---

## FUT-65 — Integração final HOME → Racha (mensal)

- **ID:** `FUT-65`
- **Título:** Integrar `MembersTable`, modal de externo e fluxo `dar baixa`/`tarefa`/`estorno` em `Rachas`, mover Detalhe abaixo e renomear card no mensal
- **Agente responsável:** `frontend-angular`
- **História:** Como membra da gestão ou mensalista de um racha mensal, quero usar a nova tabela e os modais integrados direto na Home Racha com o Detalhe abaixo e o card renomeado, para fechar mensalidades sem atrito e sem mudar a diária.
- **Contexto:** Filhos isolados já mergeados (FUT-61..64). `settleMonthly` e `reverseMonthlyRow` já fazem POST + GET real sem otimismo; `monthly-fees` passa a ser fonte de status `PAID`/`PENDING` também para tarefa (sem overlay legado escondendo Estornar). `hasBall` vem de `listMembers`/`listExternals` e é mesclado às rows de `monthly-fees`.
- **Escopo:**
  - Aditivos em `summary.model.ts`/`racha-summary-api.service.ts`: `hasBall?` nos tipos e `listMembers` repassando `hasBall`, métodos `setBallFlag` (`PUT /ball-holders`) e `removeExternal` (`DELETE /externals/{id}`). `loadSummary` mensal busca `monthly-fees` + `listMembers` + `listExternals` e monta `hasBall` nas rows (sem `startPaymentTasksLoad` no mensal — diária mantém `startPaymentTasksLoad` normal).
  - Montar `monthlyTableRows` tipadas `MemberTableRow` e renderizar `<app-members-table>` só no mensal com handlers: baixa abre `SettleConfirmModal` (`Confirmar baixa` → settle Pix atual fechando modal no sucesso; `Dar baixa com tarefa` → seta `taskPeriodState` `{ month }` e abre `TaskPaymentModal` com `[monthlySettleMode]="isMensalMode()"`; `onTaskSaved` mensal fecha e recarrega summary real, diária mantém `retryPaymentTasks`), estorno chama `reverseMonthlyRow` existente (sem `startPaymentTasksLoad`), bola chama `PUT /ball-holders` e recarrega, papel chama mesma lógica de `updateMemberRole`, externo convida WhatsApp existente/remove via service.
  - Botão `Adicionar membro externo` acima da tabela abrindo `<app-external-member-modal>` (salvo → fecha e recarrega); `<app-racha-detail>` renderizado **abaixo** de `.members-block` no mensal e na posição original **acima** no diário (`@if` por modo); label `.remaining-card` `Valor de mensalidades restante para receber` no mensal e `Quanto falta para pagar a quadra` na diária (mesmo `remainingCents`).
  - Atualizar specs mensais de `rachas*.spec.ts` (mocks das 3 URLs iniciais, clique em Confirmar no modal de baixa, fluxo novo de tarefa e estorno, conversão de queries para `aria-label`) preservando todos os testes da diária; criar `rachas-ux-mensal.spec.ts` comprovando ordem DOM por modo, Detalhe limpo mensal, externo via modal, bola, label e fluxo completo com `HttpTestingController`. Exceções estritas permitidas apenas se necessário: ajuste de seletor/mock em `racha-detail/racha-detail-config.spec.ts` e mocks de `/members`/`/externals` em `app.spec.ts`.
- **Fora de escopo:** editar componentes filhos isolados (`members-table/**`, `external-modal/**`, `settle-modal/**`, `task-payment/**`), `create-racha-form/**`, `team-config/**`, `venue-summary/**`, código de produção de `racha-detail/**`, `summary-calc.ts`, `core/**` ou `gateway/**`.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** `app/src/app/features/rachas/rachas.ts`, `rachas.html`, `rachas.css`, `rachas*.spec.ts` (só raiz de `rachas/`), novos `rachas-ux-mensal.spec.ts`/`rachas-test-helpers.ts` em `rachas/`, `summary/summary.model.ts` e `summary/racha-summary-api.service.ts` (só adições descritas) + exceções condicionais estritas `racha-detail/racha-detail-config.spec.ts` (só seletor/mock config mensal) e `app/src/app/app.spec.ts` (só mocks HTTP mensais de `/members`/`/externals`)
- **Critérios de Aceite:**
  - No mensal: `app-members-table` renderizada, botão `Adicionar membro externo` acima da tabela abre modal que posta `/externals` e recarrega; bola múltipla na linha funciona via `PUT /ball-holders`; externos têm selo `Externo`; sem `Pagar com tarefa` nem overlay legado impedindo Estornar em linha `PAID` por tarefa.
  - Fluxo `Dar baixa` → `SettleConfirmModal` → Pix (`/settle` existente) ou `Dar baixa com tarefa` (`TaskPaymentModal` → 1 POST `/monthly-fees/task-settle`) conclui e recarrega GET real sem otimismo; `Estornar` chama `/reverse` e volta a pendente; gestão de papel do presidente preservada.
  - `<app-racha-detail>` está **abaixo** da lista de membros no mensal e sem bola/externos internos; card do mensal mostra exatamente `Valor de mensalidades restante para receber` com `remainingCents` inalterado.
  - **Racha diária mantém o comportamento atual** (Detalhe acima com bola/externos, `<ul class="members-list">` + paginador Anterior/Próxima, label `Quanto falta para pagar a quadra`, botões de texto e overlay de tarefa atuais) e `cd app && npm run test:run` e `cd app && npm run build` passam 100%.
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build` (foco prévio nos specs de `rachas/`)
- **Depende de:** FUT-61, FUT-62, FUT-63 e FUT-64 (recomendado também FUT-54/FUT-56 no backend para integração real)
- **Pode rodar em paralelo com quais IDs:** FUT-67
- **Prompt do agente:** `docs/arch/issues/fut-65-integracao-home-racha-ux-mensal.md` — abrir com `kimi -w fut-65-home-racha-integration --agent frontend-angular`.

## FUT-66 — HOME → Jogos (mensal): botão `Não vou comparecer` com desfazer

- **ID:** `FUT-66`
- **Título:** Substituir `Vou comparecer`/`Não vou` por `Não vou comparecer` + `Desfazer` apenas no próximo jogo de racha mensal
- **Agente responsável:** `frontend-angular`
- **História:** Como mensalista, quero já constar confirmada por padrão e só precisar clicar em "Não vou comparecer" quando não for, podendo desfazer, para confirmar presença com simplicidade.
- **Contexto:** API mensal projeta em `game.confirmed` todos que não marcaram `declined` (FUT-55), logo `isOwnConfirmed(card)` falso para membro equivale a `declined`. `sendOwnRsvp` já usa `POST .../games/{gameId}/rsvp` e recarrega cards, com guarda atual bloqueando `confirmed` após corte (`listClosed`).
- **Escopo:**
  - `isMonthly` computed de `activeTeam()?.paymentFrequency`; no ramo `@else if (isNextTarget(card))` de `proximos-jogos.html` dividir `.rsvp-buttons` em mensal vs `@else` diário: mensal mostra `Não vou comparecer` (quando `isOwnConfirmed`) ou nota de não comparecimento + `Desfazer` (quando `!isOwnConfirmed`, chamando `sendOwnRsvp(card, 'confirmed')`, desabilitado quando `currentListClosed(card)` ou `submittingId()`); diária mantém HTML exato dos 2 botões atuais. Ramo de previsão (`!isPersisted`/`Confirmar data`) inalterado.
  - Testes na pasta com `HttpTestingController` para mensal (render condicional, POST `declined`, `Desfazer` POST `confirmed` com lista aberta, desabilitado com lista fechada) e diária (botões `Vou comparecer`/`Não vou` e bodies antigos).
- **Fora de escopo:** `jogo.ts/html`, `sortear-times/**`, `avulsos/**` (integração de posição dos botões é FUT-67), mudar corte de lista ou inserir RSVP padrão.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** `app/src/app/features/jogo/proximos-jogos/**`
- **Critérios de Aceite:**
  - Mensal exibe `Não vou comparecer` para confirmado/não-declined e `Desfazer` para quem está `declined`, sem os botões antigos `Vou comparecer`/`Não vou` nesse card; `Desfazer` envia `confirmed` quando lista aberta e fica desabilitado após fechamento; ações usam `POST /rsvp` existente e recarga real dos cards.
  - Specs cobrem mensal e diária passando; `cd app && npm run test:run` e `cd app && npm run build` verdes sem `any`/NG8022.
  - **Racha diária mantém o comportamento atual** (botões `Vou comparecer` com ícone e `Não vou`, guards de lista fechada e calls de RSVP idênticos aos atuais).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** nenhuma (usa `HttpTestingController` em testes; backend FUT-55 recomendado para integração real do `confirmed` implícito)
- **Pode rodar em paralelo com quais IDs:** todas as demais da Wave 2 e FUT-54..57 (não paralelizar com FUT-67, que roda na Wave 3 após FUT-66)
- **Prompt do agente:** `docs/arch/issues/fut-66-jogos-nao-vou-comparecer-mensal.md` — abrir com `kimi -w fut-66-nao-vou-mensal --agent frontend-angular`.

## FUT-67 — Integração Jogos (mensal): `sortear` e `adicionar avulso` dentro do card do próximo jogo

- **ID:** `FUT-67`
- **Título:** Renderizar gatilhos `Sortear` e `Adicionar avulso` dentro do card do próximo jogo via projeção, reutilizando os modais existentes
- **Agente responsável:** `frontend-angular`
- **História:** Como organizadora de um racha mensal, quero os botões de sortear e adicionar avulso dentro do card do próximo jogo, para executar as ações do jogo direto onde ele está exibido.
- **Contexto:** FUT-66 já mergeada (`proximos-jogos` com `Não vou comparecer` preservado). `SortearTimes` é botão gatilho + modal; `JogoAvulsos` tem `openModal()` e o modal de avulso. Projeção `<ng-content select="[gameCardActions]">` posiciona os gatilhos dentro do card sem duplicar componentes/modais nem tocar `draw-teams.ts`.
- **Escopo:**
  - Em `ProximosJogos`, `<div class="game-card-inline-actions"><ng-content select="[gameCardActions]"></ng-content></div>` único no topo de `article.game-card` exibido para `isNextTarget(card)` (CSS flex alinhado à direita com wrap e `:empty { display: none; }` para diária não ter vão).
  - `SortearTimes` adiciona `triggerLabel = input('Sortear times')` usado no `<span>` do gatilho (título do modal segue `Sortear times`); `JogoAvulsos` torna `openModal()` `public` e ganha input `hideAddButton` default `false` que oculta apenas `.add-avulso-btn` do header mantendo lista de avulsos/baixas e modal intactos.
  - Em `jogo.html`: `<app-proximos-jogos>` passa a ter conteúdo projetado `<div gameCardActions>` só no mensal com `nextPersistedGame()` contendo botão `Adicionar avulso` (`LucideUserPlus` + label) que chama `openNextAvulsoModal()` (via `viewChild(JogoAvulsos)`) e `<app-sortear-times [gameId]="next.id" triggerLabel="Sortear" />`; `<app-sortear-times>` externo fica em `@if (!isMonthly())` e `<app-jogo-avulsos>` mensal recebe `[hideAddButton]="true"`. Diária mantém `<app-sortear-times>` fora do card e `guest-panel` inalterados.
- **Fora de escopo:** `draw-teams.ts` (Fisher–Yates), segundo modal de avulso/sorteio, remover lista/baixas de avulsos, `features/rachas/**` ou `app.spec.ts`, reverter FUT-66.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** em `app/src/app/features/jogo/` apenas `jogo.ts`, `jogo.html`, `jogo.css`, `jogo.spec.ts`, `jogo-create.spec.ts` (só se necessário), `proximos-jogos/proximos-jogos.html`, `proximos-jogos/proximos-jogos.css`, `proximos-jogos/proximos-jogos.ts` (só se helper existente), `proximos-jogos/proximos-jogos.spec.ts` (só seletores), `sortear-times/sortear-times.ts`, `sortear-times/sortear-times.html`, `sortear-times/sortear-times.spec.ts` (só se necessário), `avulsos/jogo-avulsos.ts`, `avulsos/jogo-avulsos.html`, `avulsos/jogo-avulsos.spec.ts` (só se necessário) — nenhum outro arquivo
- **Critérios de Aceite:**
  - No mensal os botões `Sortear` e `Adicionar avulso` (ícone `user-plus` + label) estão dentro do `article.game-card` do próximo jogo, sem gatilho externo de `Sortear` nem botão duplicado `Adicionar avulso` no painel de avulsos.
  - Clicar `Adicionar avulso` dentro do card abre o mesmo modal existente (`nome` + primeira vez) e o submit posta para o `gameId` do próximo jogo; clicar `Sortear` abre o modal existente do sorteio; lista de avulsos/baixas segue visível; `Não vou comparecer` de FUT-66 permanece.
  - Specs cobrindo mensal e diária passam e `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`/NG8022; touch targets ≥44px a 375px.
  - **Racha diária mantém o comportamento atual** (gatilho `Sortear times` fora do card no lugar original, `guest-panel` intacto e RSVP da diária inalterado).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build` (foco prévio em `src/app/features/jogo/**`)
- **Depende de:** FUT-66
- **Pode rodar em paralelo com quais IDs:** FUT-65 (e backend Go já mergeado/em separado — não toca `gateway/`)
- **Prompt do agente:** `docs/arch/issues/fut-67-jogos-sortear-avulso-no-card-mensal.md` — abrir com `kimi -w fut-67-jogos-card-actions --agent frontend-angular`.

## FUT-68 — HOME → Caixa (mensal): remover `Rateio do aluguel` e Extrato com scroll infinito `limit 10`

- **ID:** `FUT-68`
- **Título:** Ocultar `charges-section` no mensal e paginar `Extrato do caixa` com `limit=10`/`offset` e `IntersectionObserver` mantendo estética
- **Agente responsável:** `frontend-angular`
- **História:** Como membra de um racha mensal, quero ver no Caixa o saldo e o extrato carregando aos poucos ao rolar a tela, sem a seção de rateio que não se aplica ao mensal, para acompanhar o caixa sem distração.
- **Contexto:** `isMonthly()` já existe em `caixa.ts`. `getLedger(teamId)` chama `GET /ledger` sem params; backend FUT-57 aceita `limit`/`offset` e retorna `hasMore` com `balanceCents` total. Pode codar com mocks em paralelo com FUT-57.
- **Escopo:**
  - Envolver `<section class="charges-section">` inteira em `@if (!isMonthly()) { ... }` (sem substituto); diária renderiza section idêntica.
  - `LedgerResponse` com `hasMore?: boolean`; `getLedger(teamId, page?: { limit: number; offset: number })` passa `HttpParams` `limit`/`offset` só quando `page` informado (sem `page` mantém request sem `params` exato da diária).
  - `loadLedger` no mensal busca `limit: 10, offset: 0` e seta `hasMore` (fallback `entries.length === 10`); `loadMoreLedger()` guardado por `isMonthly()`, `hasMore` e `loadingMore` busca próximo `offset = entries().length` e acumula deduplicando por `id`, atualizando `balanceCents` fresco e resetando ao trocar de racha; `IntersectionObserver` no sentinel com cleanup do `effect` + botão fallback `Carregar mais` (`data-testid="load-more-ledger"`) enquanto `isMonthly() && ledgerHasMore()`. Lista `.ledger-list`/`.ledger-item` e `<app-finance-logs />` intactos.
  - Ajustar mocks/expectativas apenas do mensal em specs permitidos para novos params de `/ledger` e ausência de rateio; testes novos em `caixa-infinite-scroll.spec.ts` para paginação/dedup/`hasMore=false` e diária inalterada.
- **Fora de escopo:** editar `finance-logs/**` (de produção), `gateway/**`, `core/**`, filtro por tipo de lançamento ou mudar `balanceCents`.
- **Área de arquivos exclusiva:** `app/` (para `frontend-angular`)
- **Arquivos permitidos:** em `app/src/app/features/caixa/` apenas `caixa.ts`, `caixa.html`, `caixa.css`, `caixa.model.ts`, `caixa-api.service.ts`, `caixa.spec.ts`, `caixa-actions.spec.ts`, `caixa-test-utils.ts` (só se indispensável para mock), novo `caixa-infinite-scroll.spec.ts`, e exceção limitada `caixa-finance-logs.spec.ts` (**somente** ajuste de URL/query params do mock de `/ledger`, sem tocar testes de `FinanceLogsSection`) — proibido editar `finance-logs/**`
- **Critérios de Aceite:**
  - No mensal `Rateio do aluguel` (`charges-section`) desaparece completamente sem substituto; saldo e `Extrato do caixa` continuam visíveis com a mesma estrutura/classes `ledger-list`/`ledger-item`.
  - Histórico mensal busca `GET /ledger?limit=10&offset=0` e próximas páginas de 10 via scroll infinito (`IntersectionObserver` + fallback `Carregar mais`) até `hasMore=false`, sem duplicar IDs, resetando na troca de time e com `balanceCents` total do servidor; `FinanceLogsSection` inalterada.
  - Specs passam e `cd app && npm run test:run` e `cd app && npm run build` verdes sem `any`/`ngModel`/NG8022.
  - **Racha diária mantém o comportamento atual** (`Rateio do aluguel` com gerar/baixa/estorno completo, `GET /ledger` sem `limit`/`offset` e extrato exibido sem botão de paginação adicional).
- **Comando de teste:** `cd app && npm run test:run` e `cd app && npm run build`
- **Depende de:** FUT-53 (contrato; backend FUT-57 recomendado mergeado antes da homologação real)
- **Pode rodar em paralelo com quais IDs:** FUT-54, FUT-55, FUT-56, FUT-57, FUT-59, FUT-60, FUT-61, FUT-62, FUT-63, FUT-64, FUT-66
- **Prompt do agente:** `docs/arch/issues/fut-68-caixa-sem-rateio-e-extrato-infinite-scroll.md` — abrir com `kimi -w fut-68-caixa-infinite --agent frontend-angular`.
