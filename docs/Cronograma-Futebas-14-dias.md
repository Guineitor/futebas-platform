# Futebas — Plano de fundação, squad agêntico e estratégia de 2 semanas

**Versão:** 1.0 · 23 de dezembro de 2026  
**Dono humano:** Guilherme  
**Produto:** app de apoio à administração de futebol amador — aluguel do campo, cobranças/pagamentos via Stripe (com Pix em BRL quando elegível), saldo do time, distribuição de tarefas, diretoria/tesouraria, controle de partida e conteúdo — com foco estratégico em organizadoras e times de futebol feminino rumo ao Brasil 2027.

> **Decisão de arquitetura (27/12/2026, fundador):** todo o backend do Futebas será em **Go 1.27+**, desenvolvido pelo especialista/agente `go-developer`. Esta decisão substitui a antiga proposta de NestJS/Fastify em TypeScript.
>
> **Como ler este plano:** fatos verificados estão citados e têm fonte; hipóteses de produto são propostas que ainda precisam de pesquisa; metas externas (entrevistas realizadas, parcerias, número de cadastros) são alvos, não promessas. Pagamentos, recorrência e elegibilidade em contas reais só devem ser anunciados depois de validados na conta Stripe concreta.

---

## 1. O que este primeiro passo já entrega (fato)

O template Angular 22.3 + PWA está implementado e reorganizado por features, zoneless, com Signals, serviços `@Service()` e Signal Forms (upgrade original de Angular 19 para 22 seguido de refatoração estrutural). Está testado em produção local:

- Splash curta e pulável.
- Onboarding de 3 etapas: nome/time/papel, e-mail ou telefone, consentimento de convite e verificação simulada claramente rotulada.
- Convites com WhatsApp como canal preferido e alternativas Telegram, SMS, e-mail, compartilhamento nativo, agenda do aparelho quando suportada, adição manual e CSV.
- **Home em branco por intenção**, sem KPIs inventados. Há um seletor opcional de direção candidata, que registra intenção e não simula módulo pronto.
- Estúdio/mural de conteúdo: legenda, sugestões locais determinísticas, prévia gráfica, rascunho/edição/publicação local, filtros e compartilhamento.
- Plano de 14 dias interativo, com 5h/dia de trabalho humano, distribuição de agentes e checklist persistente.
- PWA com manifesto, ícones, fontes locais e service worker. Persistência em `localStorage`, somente neste navegador.

**Evidência de verificação:** build de produção Angular 22 zoneless sem chunk de polyfills concluído; 8 testes unitários Vitest passaram; 41 verificações E2E no Chromium passaram, incluindo service worker ativo, fluxos de onboarding/convites/conteúdo/plano, zero erros de console/página/HTTP e ausência de rolagem horizontal em 375, 768 e 1024 px.

### Limites reais (não esconder da equipe nem de testadoras)

1. **Confirmação de e-mail/telefone:** simulada. Sem backend e provedor de mensageria, nenhum código real é enviado. Para produção: e-mail transacional primeiro; SMS custa mais e exige antifraude/rate limit; WhatsApp Business exige API oficial, templates e opt-in.
2. **Agenda:** a Contact Picker API só pode ser acionada por gesto explícito do usuário, em contexto seguro (HTTPS) e contexto de navegação superior. A seleção não dá acesso persistente a toda a agenda. Suporte é principalmente Chrome Android; a MDN indica ausência de suporte em Safari e necessidade de verificar compatibilidade por navegador. Manual e CSV são fluxos definitivos, não gambiarra. Fonte: [MDN Contact Picker API](https://developer.mozilla.org/en-US/docs/Web/API/Contact_Picker_API).
3. **Links de convite:** `wa.me`, `t.me`, `sms:` e `mailto:` apenas preparam/abrem a ação no cliente. “Link aberto” não significa mensagem entregue. Disparo automatizado em escala exige API oficial (por exemplo WhatsApp Business Platform) e consentimento; não usar automação de WhatsApp pessoal nem scraping.
4. **Redes sociais:** o mural é local. Publicar de verdade em Instagram/TikTok exige contas elegíveis (normalmente Instagram Business/Creator vinculado conforme API), OAuth, backend para guardar tokens, escopos aprovados e, em alguns casos, revisão do app. Até lá: calendário + aprovação humana + compartilhamento manual/assistente.
5. **Persistência:** `localStorage` não sincroniza entre aparelhos. Não colocar dinheiro real, documentos sensíveis ou chaves secretas nesse storage.

---

## 2. Contexto de mercado: Brasil 2027 (fato) e o recorte do Futebas (hipótese)

### Fato verificado

A FIFA confirma que a Copa do Mundo Feminina de 2027 será no Brasil, de **24 de junho a 25 de julho de 2027**, primeira edição realizada na América do Sul. Fonte oficial: [FIFA Women’s World Cup Brazil 2027](https://www.fifa.com/en/tournaments/womens/womensworldcup/brazil-2027/organisation) e [calendário oficial](https://www.fifa.com/en/tournaments/womens/womensworldcup/brazil-2027/articles/match-schedule-results-fixtures-teams-stadiums).

Isso cria um horizonte público e comercial para conversar sobre futebol feminino. Não garante que times amadores adotem um app nem que comprarão assinatura. **O Futebas não deve usar logo oficial, escudos da entidade ou linguagem de patrocínio sem licença.** Posicionamento editorial recomendado: “sobre futebol feminino e a realidade de quem organiza o jogo”, sempre independente da FIFA.

### Hipótese inicial de nicho (a validar nas entrevistas)

Não começar por “todos os times amadores”. O recorte mais promissor para entrevistas é:

- Times, coletivos, escolinhas e ligas amadoras de futebol feminino organizados por mulheres ou com liderança majoritária feminina.
- Cidades com vida de várzea forte e, numa fase de parceria, proximidade com comunidades das cidades-sede — mas sem presumir que só cidades-sede importam.
- Pessoa que sofre com 3 dores simultâneas: juntar dinheiro do aluguel, cobrar/mostrar saldo sem constrangimento e distribuir tarefas repetitivas (bola, colete, chave, súmula, pagamento do campo).

**Por que caixa + tarefas é minha recomendação inicial (inferência, não fato de mercado):** é a dor cotidiana recorrente, ligada diretamente à proposta de valor original, e mais frequente do que uma partida transmitida ao vivo. Controle de partida é visualmente atraente e bom para demonstrações, mas pode ter menor frequência de uso para times que só precisam organizar o mês. **Decisão final da Home após 6–10 entrevistas e testes com protótipo**, não hoje.

---

## 3. Arquitetura recomendada após a linha de base

### Frontend e PWA

- **Angular 22 standalone + TypeScript, zoneless, OnPush default e Signal Forms**, evoluindo a estrutura já separada por features (`home`, `onboarding`, `invites`, `social`, `plan`) com lazy loading conforme novos domínios entrarem: `teams`, `finance`, `tasks`, `matches`.
- State com **Signals + stores por domínio** usando `@Service()` (já aplicado no código); `computed` para derivados e `resource`/`httpResource` para leituras assíncronas quando houver backend. NgRx SignalStore só se a complexidade de cache/eventos offline justificar adicionar dependência.
- PWA instalável, service worker para app shell/assets, e estratégia específica para dados mutáveis: GET com rede primeiro e cache curto; mutações críticas de dinheiro **nunca** enfileiradas cegamente como se estivessem confirmadas. Rascunhos de partida/conteúdo podem ter fila local com estado “pendente de sincronização”.
- “Mínimo de nativo” agora: Web APIs (Contact Picker, Web Share, Clipboard, Notifications) com fallback explícito. Se push confiável em iOS, links universalos ou agenda forem bloqueadores reais após os testes, encapsular a mesma Angular em **Capacitor** — não reescrever o frontend.

### Backend definido: Go 1.27+ (ainda não implementado nesta etapa)

**Stack decidida pelo fundador (não reabrir NestJS/Fastify/Prisma no MVP):** monólito modular em **Go 1.27+**, na pasta `server/` na raiz do repo (módulo Go próprio em `server/go.mod`, com directive `go 1.27` — último patch 1.27.x estável na máquina). Estrutura simples: `server/cmd/api/main.go` para composição manual e `server/internal/<dominio>/` (`auth`, `teams`, `booking`, `ledger`, `tasks`) para pacotes pequenos por domínio, mais `server/migrations/` para SQL versionado.

- **HTTP com stdlib:** `net/http` com `http.ServeMux` (rotas com método e parâmetros, ex.: `"GET /api/teams/{teamId}/charges"` e `r.PathValue("teamId")`). Sem Gin, Echo ou chi no MVP.
- **Banco e migrações:** PostgreSQL com `github.com/jackc/pgx/v5` (`pgxpool`) e SQL explícito parametrizado (`$1`, `$2`), sem ORM pesado/reflexivo; migrations `goose` em SQL puro, nunca destrutivas sem revisão humana. Concorrência em banco protegida por transações (`BEGIN/COMMIT`) e constraints (`UNIQUE`) reais — nunca confiar em trava só no código Go.
- **API e contrato:** REST documentada em `docs/arch/openapi-slice1.yaml` (escrito ANTES de paralelizar Front e Backend), autenticação por sessão/JWT de curta duração + refresh seguro (cookie HttpOnly/Secure/SameSite quando servido no mesmo domínio via reverse proxy), PostgreSQL gerenciado para backups e logs estruturados (`log/slog` da stdlib) sem dados sensíveis.
- **Testes e simplicidade evolutiva:** testes unitários com `testing` + `net/http/httptest` (incluindo teste obrigatório de acesso cross-team esperando 403/404) e integração com Postgres real via Docker Compose. Comandos de aceite: `cd server && go vet ./... && go test ./...` (mais `gofmt` limpo). Doutrina: regra dos 2 usos para abstrair, tipos concretos (sem generic methods do Go 1.27 em regra de negócio), zero biblioteca nova sem autorização na issue.

- **Auth inicial:** código ou magic link por e-mail (Resend, SES ou equivalente — escolher por custo e reputação). Telefone/SMS entra se pesquisa mostrar que as organizadoras preferem telefone. Códigos com hash, expiração curta (ex.: 10 min), tentativas limitadas e rate limit por conta/IP/dispositivo.
- **Multi-tenancy:** todo recurso pertence a `teamId` e passa por autorização de membership no servidor. Nunca confiar em `teamId` enviado pelo front sem checar permissão.
- **Papéis distintos de responsabilidades:**
  - **Papéis de governança fixos da equipe:** presidência, vice, tesouraria, secretaria/diretoria, coordenação de mídia. Ligados a RBAC e poderes (ex.: só tesoureira aprova lançamento manual; dois fatores/quórum em configurações futuras).
  - **Responsabilidades por evento/jogo (tarefas):** quem leva a bola, quem busca coletes, quem paga/entrega o aluguel no dia, quem leva o caixa físico, quem faz súmula. Essas tarefas são rotativas e têm `assigneeId`, data, status e confirmação — **não devem virar roles fixos de RBAC**. Essa distinção evita erro de modelagem.

### Modelo de dados mínimo

`Team`, `User`, `Membership`, `PermissionRole`, `ConsentRecord`, `Invitation`, `Venue`, `FieldBooking` (data, valor combinado, vencimento, fornecedor), `Charge`/`Obligation` (cobrança de mensalidade/rateio ou obrigação interna), `LedgerEntry` (livro-caixa interno imutável, com estornos por lançamento de reversão), `Payment` (status do provedor), `StripeAccount/CustomerRef`, `WebhookEvent` (id único para idempotência), `TaskDefinition`, `TaskOccurrence`, `Match`, `MatchEvent`, `ContentDraft`, `ContentPublication`.

**Recorte da Migração 1 (Slice do MVP):** apesar da lista de domínio completa acima, a primeira migration SQL do `server/` deve conter **no máximo 9 tabelas** estritamente ligadas ao fluxo "membros + jogo da semana + rateio/baixa manual do aluguel + tarefas do dia" (ex.: `users`, `teams`, `memberships`, `game_sessions`/`field_bookings`, `charges`, `ledger_entries`, `task_occurrences` e controle mínimo de sessão/OTP). Tabelas de Stripe/webhooks avançados, `MatchEvent` e conteúdo publicado ficam para migrações posteriores.

**Saldo do time ≠ saldo Stripe.** O saldo interno é uma projeção do livro-caixa do time (inclui dinheiro em espécie, caixa bancário e ajustes confirmados). O saldo Stripe é apenas um dos lugares onde há recursos liquidados, ainda sujeito a disponibilidade de repasse/taxas. Conciliar os dois exige registrar taxas e repasses; nunca somar tudo num número só.

### Fluxo Stripe / Pix (fato documental + regra de arquitetura)

A documentação oficial da Stripe confirma:

- Pix opera em **BRL** e está listado para contas comerciais de países elegíveis, incluindo **Brazil**, além de outros; a elegibilidade efetiva deve ser conferida no painel da conta. Valor mínimo de **BRL 0,50** e limite padrão por transação equivalente a USD 3.000 (em BRL), com configurações que podem variar. Estornos podem ser solicitados em até 90 dias.
- Checkout completo e Payment Links são caminhos recomendados. Para pagamento único doméstico em Pix, a documentação alerta que a **página hospedada de faturas (hosted invoice)** não aceita Pix; use Checkout ou Payment Links para esse caso.
- A documentação de produto descreve recorrência via **Pix Automático** em condições específicas (mandato, aviso prévio e tempo de confirmação), enquanto outra página de suporte resumida lista recorrência Pix como não suportada. **Trate isso como incerteza prática:** valide no painel e com o suporte/condição contratual da conta antes de prometer mensalidade automática.
- Fontes: [Stripe Pix — documentação](https://docs.stripe.com/payments/pix) e [métodos aceitos no Brasil](https://support.stripe.com/questions/accepted-payment-methods-in-brazil).

**Arquitetura segura de confirmação de pagamento:**

1. Backend autenticado cria a cobrança/lançamento como `PENDING` e cria uma Stripe Checkout Session em BRL (modo teste primeiro).
2. Pessoa paga no checkout hospedado da Stripe. Chaves secretas nunca vão ao Angular nem a prompts de agentes.
3. A confirmação vem exclusivamente do **webhook da Stripe**, com verificação criptográfica de assinatura no corpo bruto da requisição.
4. Cada `event.id` é gravado em tabela com restrição única (idempotência). Reenvio de webhook não duplica entrada no caixa.
5. Em transação de banco: atualizar `Payment`, inserir `LedgerEntry` e registrar `WebhookEvent` como processado. O status da página de retorno do navegador é informativo, não prova de pagamento.
6. LLM nenhum decide que pagamento foi confirmado. Bots de infraestrutura executam regras determinísticas; LLM só ajuda a escrever código, testes e resumos.

**Decisão jurídica/financeira antes de repassar dinheiro:** pagar o aluguel direto ao locador e receber mensalidades dos sócios no caixa do próprio time são fluxos diferentes de intermediar dinheiro de vários times. Se o Futebas for receber/repassar recursos de terceiros, pesquisar **Stripe Connect**, conta conectada, suporte Pix em contas conectadas, CPF/CNPJ, tributos, termos e eventual licença/parceiro institucional. Não assumir que “colocar Stripe” resolve repasse regulatório.

### LGPD, privacidade e conteúdo

- Lista de contatos envolve dados pessoais de quem ainda nem é usuária. Princípios de segurança: minimização (só nome, telefone/e-mail escolhidos), finalidade clara, transparência, base legal avaliada com responsável jurídico, retenção curta e canal de exclusão. Não subir a agenda inteira silenciosamente a servidor.
- Convite deve ser enviado por ação do próprio membro para pessoa que espera esse contato. Registrar `opt-in` quando a pessoa entrar e permitir saída fácil.
- Termos de uso e política de privacidade precisam existir antes do beta público com dados reais. Este plano não substitui parecer jurídico/contábil.

---

## 4. Squad agêntico: poucos agentes simultâneos, contratos claros

Não abrir 12 agentes editando o mesmo repositório ao mesmo tempo. O backend tem **um único implementador**: o especialista `go-developer` (Go 1.27+). O agente `backend-payments` em TypeScript foi aposentado — não o crie nem o chame. Estrutura recomendada:

### 1 orquestrador + 4 linhas de especialidade sob demanda

| Papel | Responsabilidade principal | Entregas obrigatórias | Pode decidir sozinho? |
|---|---|---|---|
| **Orchestrator / Tech Lead Agent** (conversa principal no Kimi Code CLI) | Quebrar backlog, criar issues pequenas, definir dependências, revisar integração e gerar relatório diário com evidências | Issue com objetivo, arquivos prováveis, Critérios de Aceite, comando de teste e risco; resumo `standup.md` | Ordem de execução e refatorações pequenas; **não** muda escopo, preço, regra de cobrança ou publica produção |
| **Product + UX Agent** | Entrevistas sintetizadas, jornadas, regras de negócio, wireframes e protótipos Angular | User stories, mapa de estados vazio/carregando/erro/sucesso, perguntas abertas separadas de fatos | Rascunho de UX; você aprova escopo e texto público |
| **Frontend Angular Agent** (`frontend-angular`) | Componentes, PWA, acessibilidade, Web APIs e integração com API | Componentes standalone, estados completos, testes e screenshots 375/1440 | Implementação interna, respeitando contratos da API |
| **Go Backend + Payments Agent** (`go-developer` em `.kimi-code/agents/`) | API Go 1.27+ (`net/http` + `pgx`), banco/migrations SQL, auth/OTP, RBAC por `teamId`, ledger imutável e Stripe/webhooks em modo teste | Migração, testes de autorização, idempotência, contrato OpenAPI e relatório de modo teste | Nunca inventa confirmação financeira; migrações destrutivas exigem revisão humana |
| **Marketing + Research Agent** (2 agentes rodando em sequência, não 5 em paralelo) | Calendário editorial, roteiros, legendas, síntese de entrevistas, lista de parceiros | Lote de conteúdo com fontes, versões por canal, planilha de entrevistas com consentimento | Sugere texto; humano aprova tudo antes de publicar |
| **QA / Red Team / Compliance Reviewer** | Revisão adversarial de PRs, testes mobile, segurança, privacidade e alegações falsas | Relatório com severidade P0–P3, passo de reprodução e evidência | Pode **bloquear merge** por P0/P1 de segurança, permissão, caixa ou segredo exposto |

### Bots determinísticos (código tradicional, não LLM)

1. **CI Bot:** em cada PR roda `npm ci`, lint/typecheck, build, testes e checagem de tamanho do bundle.
2. **Secret & Dependency Bot:** varre chaves `sk_live`, `sk_test` fora do `.env.example`, tokens e dados pessoais nos commits; roda `npm audit` (triar vulnerabilidades de dev vs. runtime — não usar `audit fix --force` cego). Na instalação inicial do Angular CLI foram reportadas 55 vulnerabilidades transitivas, muitas em ferramentas de build; incluir triagem técnica no Dia 4.
3. **Stripe Webhook Worker:** verifica assinatura, grava event.id único, processa de forma idempotente e reprocessa falhas via fila. Não é um “agente que interpreta texto”.
4. **Content Lint Bot:** procura uso de logo/escudo oficial, promessa de patrocínio, dado numérico sem fonte, texto acima do limite e link quebrado. Sinaliza para humano.
5. **CRM/Follow-up Reminder Bot:** cria lembrete interno de retorno de entrevista. **Não envia mensagem para contato de terceiros sem gatilho aprovado.**

### Regras do jogo para evitar caos entre agentes

- Repositório Git com `main` protegida; cada tarefa em worktree isolada (`kimi -w feat-auth-spike`) ou branch curta (`feat/auth-spike`, `feat/ledger-test`). Frontend fica em `src/`, backend Go em `server/` — áreas de arquivos exclusivas por issue. Nada de dois agentes no mesmo arquivo ao mesmo tempo. `cd server && go vet ./... && go test ./...` é o aceite do backend; `npm run test:run` e `npm run build` são os do frontend.
- Componentes e módulos por pasta de domínio. Contrato de API escrito **antes** de Frontend e Backend começarem.
- Issues com template: Contexto → Escopo (o que entra) → Fora de escopo → Critérios de Aceite verificáveis → Comandos de teste → Evidências.
- PRs pequenos (ideal < 400 linhas líquidas). Você mescla no máximo 2–3 vezes por dia, em janelas marcadas, para não viver dentro de PRs.
- Segredos em `.env` local/secret manager do ambiente de staging; agente recebe apenas referência ou chave **test** com escopo mínimo. Nunca colar chave real no chat.
- Todo relatório de agente deve separar: **executado e testado**, **escrito mas não executado** e **bloqueado por dependência externa**.

### Ritmo diário de 5 horas suas (300 min)

14 dias × 5h = **70 horas humanas** no ciclo completo. Isso é intenso; nos dias 7 e 14 o peso é revisão, conversa e decisão (não maratona de código). Se você quis dizer 5h apenas em dias úteis, use **50h (10 dias)** e trate fins de semana como folga ou buffer — nesse caso, corte o protótipo de partida ao vivo do Dia 11, que é extensão e não núcleo.

Distribuição diária sugerida:

- **45 min — Comando do squad:** ler standup do orquestrador, escolher 3 entregas do dia, destravar decisões.
- **90 min — Revisão e integração:** testar builds, rodar scripts de aceite, ler PRs pequenos e mesclar.
- **90 min — Mercado e usuárias:** entrevistas, testes moderados, convites para piloto ou conversas com locadores.
- **60 min — Marketing e comunidade:** aprovar conteúdo, publicar manualmente e responder comentários/parceiros.
- **15 min — Fechamento:** registrar métricas, bloqueios e ordem de execução dos agentes na noite/manhã seguinte.

---

## 5. Cronograma executável — 14 dias

As metas abaixo usam três etiquetas:
- **C — Compromisso sob nosso controle:** depende principalmente de você e dos agentes.
- **G — Meta-hipótese externa:** objetivo razoável, mas depende de agenda ou adesão de pessoas; não prometer como fato.
- **X — Condicional externo/técnico:** credenciais, aprovação de conta Stripe, provedor de e-mail/SMS ou infraestrutura.

### Semana 1 — Fundação, pesquisa e linha de base

| Dia | Seu trabalho (5h) | Agentes e bots (paralelo/assíncrono) | Entrega do dia e etiqueta |
|---|---|---|---|
| **1 · Fundação** | 1h definir ICP inicial; 2h rodar o template Angular e anotar atritos; 2h mapear 20 gestoras/times e enviar primeiros convites pessoais | Product escreve hipóteses e roteiro de entrevista; Orchestrator converte roadmap em issues; QA executa matriz PWA/375px | Backlog priorizado, roteiro de 10 perguntas e 20 alvos de entrevista mapeados **(C)** |
| **2 · Papéis e escuta** | 2h fazer 2 entrevistas; 1,5h revisar papéis fixos vs. tarefas por jogo; 1,5h aprovar fluxo de convite e consentimento | Research sintetiza falas com evidências e citação; UX desenha jornada por papel; Legal/Security prepara rascunho de consentimento e retenção | Síntese honesta (inclusive divergências), matriz de papéis v0.1 e texto de consentimento **(entregas C; número de entrevistas é G)** |
| **3 · Identidade real no teste** | 1,5h testar Chrome Android e Safari/desktop; 1h escolher provedor de e-mail transacional; 2,5h revisar testes de agenda e mensagens | Go Backend (`go-developer`) faz spike de OTP em Go com hash, expiração e rate limit; Frontend conecta provedor atrás de feature flag; QA testa contas inválidas e reenvio | Relatório de compatibilidade **(C)**; e-mail real chegando em sandbox **(X: credencial do provedor)** |
| **4 · Arquitetura do MVP** | 1h escolher caixa + aluguel como hipótese principal de Home; 2h aprovar modelo de dados; 2h fazer 2 entrevistas e fechar backlog do Slice Caixa | Arquitetura escreve ADR (Angular 22, Go 1.27+ em `server/`, Postgres) e corta a migração 1 para ≤9 tabelas; Product transforma achados em histórias; DevOps prepara ambiente de staging isolado | ADR, DER textual, regras de ledger e backlog de caixa **(C)** |
| **5 · Dinheiro sem fantasia** | 1h verificar país, CNPJ/CPF, Pix, Connect e recorrência no painel Stripe real; 2h separar saldo interno e saldo Stripe; 2h aprovar calendário editorial de 2 semanas | Payments mapeia Checkout/Pix e Connect; Content Agent gera 6 legendas e 2 roteiros curtos com fontes; Bot de conteúdo sinaliza risco de marca | Documento de elegibilidade da conta (pode concluir “Pix não habilitado ainda”) **(C/X para habilitar)**; 6 legendas e 2 roteiros aprovados **(C)** |
| **6 · Primeira prova pública** | 2h produzir/revisar artes em lote; 1,5h publicar 2 peças manualmente; 1,5h testar healthcheck do backend em staging | Go Backend entrega schema SQL inicial (migrations `goose`), `GET /healthz` em `net/http` e auth skeleton; Design/Tech monta 2 templates reutilizáveis; Social Agent prepara calendário de aprovação | Staging acessível **(C se conta de hosting existir; caso contrário pacote Docker Compose local C)**; 2 publicações manuais **(C)** |
| **7 · Revisão semanal** | 1h auditar o que está pronto de fato; 2h fazer 5ª entrevista ou teste moderado de 20 min; 2h revisar e mesclar só PRs verdes e pequenos | QA roda regressão mobile/acessibilidade e checagem PWA; Red Team procura riscos LGPD e auth; Orchestrator consolida burndown real | Demo da semana 1 gravada e escopo da semana 2 congelado **(C)** |

### Semana 2 — Vertical slice, conteúdo consistente e pilotos

| Dia | Seu trabalho (5h) | Agentes e bots | Entrega do dia e etiqueta |
|---|---|---|---|
| **8 · Time e permissões** | 1,5h testar 2 usuárias de teste; 2h validar RBAC tesoureira/presidência/jogadora; 1,5h publicar 1 conteúdo baseado numa dor ouvida | Backend entrega sessões e memberships com autorização por `teamId`; Frontend conecta login real por feature flag sem apagar mock; QA testa tentativa de acesso cross-team | Login persistido + RBAC básico em staging **(C se Dia 6 destravou; senão permanece local com especificação testada)**; 1 publicação **(C)** |
| **9 · Slice Caixa** | 2h validar rateio/baixa manual com uma tesoureira; 1,5h testar Checkout em modo teste e Pix somente se habilitado; 1,5h preparar 2 peças de transparência financeira | Go Backend (`go-developer`) implementa ledger imutável, saldo e estorno transacional em SQL; `go-developer` cria Checkout Session de teste (SDK oficial Go `stripe-go` se aprovado na issue) e webhook com assinatura verificada e `event.id` idempotente em transação SQL; Frontend mostra extrato; QA testa duplicidade de webhook | Extrato funcional com testes de concorrência/idempotência **(C)**; Stripe Checkout/Pix teste **(X: habilitação da conta)**; 2 peças prontas **(C)** |
| **10 · Tarefas sem burocracia** | 1,5h definir 5 tarefas recorrentes; 2h testar protótipo de escala/troca; 1,5h fazer 5 convites pessoais para piloto assistido | Product escreve regras de recorrência; Frontend cria protótipo atrás de feature flag; CRM Bot apenas atualiza planilha interna de follow-up | Protótipo de tarefas separado de RBAC + 5 convites humanos enviados **(C)** |
| **11 · Partida como prova** | 2h testar placar/cronômetro/eventos; 1,5h revisar necessidade de offline no campo; 1,5h entrevistar jogadoras ou responsáveis de mídia até alcançar ~6–8 pessoas | Match Agent modela eventos (gol, cartão, substituição, período, pausa); Frontend entrega POC isolada da Home; QA testa perda de conexão | Protótipo demonstrável de partida **(C, como POC)**. Não integrar ainda placar público nem estatística ao vivo complexa |
| **12 · Testes de usabilidade** | 2h conduzir 2 testes moderados; 1,5h corrigir apenas P0/fricção de primeira sessão; 1,5h revisar lote de conteúdo e página de interesse | QA prioriza bugs por evidência; Analytics Agent define eventos mínimos sem PII excessiva; Product/Marketing prepara landing/lista de espera | P0 do fluxo principal zerados **(C)**; página de piloto pronta ou publicada **(C/X se domínio/hospedagem pública exigir conta)** |
| **13 · Parcerias e smoke test** | 2h apresentar one-pager a 3 coletivos/times; 2h rodar demo ponta a ponta; 1h publicar bastidor do desenvolvimento | Partnership Agent personaliza propostas; QA executa smoke suite; DevOps escreve checklist de deploy/rollback | 3 propostas entregues por você **(C)**; interesse de 2 times **(G)**; smoke test verde **(C)** |
| **14 · Demo Day e foco** | 1h revisar indicadores; 2h realizar Demo Day interno gravado; 2h decidir módulo principal da Home e orçamento dos 30 dias | Orchestrator monta dossiê de evidências e links; Product recomenda próxima aposta com prós/contras; Marketing entrega retrospectiva editorial | v0.2 congelada, decisão fundamentada para preencher a Home e backlog de 30 dias **(C)** |

---

## 6. Metas alcançáveis para o fim de 2 semanas

### Compromissos sob seu controle (C)

- Template Angular PWA da fundação testado (já entregue neste passo) e evoluído apenas em slices pequenos, com build reproduzível.
- 20 contatos qualificados mapeados e pelo menos 20 abordagens pessoais feitas por você (a resposta não é controlada, o envio é).
- Roteiro de pesquisa consistente, notas padronizadas e síntese das entrevistas realizadas sem “fabricar consenso”.
- 12 peças com texto aprovado; **8 publicadas manualmente** nos canais que você conseguir operar (ex.: 4 no Instagram, 2 sequências de status do WhatsApp, 2 posts curtos/reels ou carrosséis — quantidade ajustável à sua capacidade real). Nada de exigir 3 posts/dia.
- 1 ADR de arquitetura, modelo de dados do domínio e matriz RBAC revisados.
- Livro-caixa e saldo interno com testes básicos em staging **se** o backend estiver viável até o Dia 6; caso contrário, mantém-se POC local claramente rotulada e atraso de backend registrado sem esconder.
- 3 propostas de piloto assistido entregues a times/coletivos.

### Alvos de resultado — hipóteses externas, não garantias (G)

- **6 a 10 entrevistas realizadas** até o Dia 14 (mínimo útil para decidir padrões; ideal alcançar 10 ao longo das próximas semanas).
- **3 times/coletivos topando testar o protótipo** com acompanhamento de você nas próximas 2 semanas.
- **20 contatos qualificados na lista de espera** (gestoras, tesoureiras, jogadoras ou organizadores com papel claro), em vez de centenas de seguidores genéricos.
- Indicadores de conteúdo: medir **respostas qualificadas, compartilhamentos em grupos privados e cliques para conversa/entrevista** por peça. Curtidas e seguidores entram só como contexto secundário.

### O que NÃO prometer em 14 dias

- Aplicativo nativo publicado na App Store/Google Play.
- Sistema financeiro em produção processando dinheiro de terceiros, com recorrência automática garantida, antes de elegibilidade Stripe/Pix, regras legais e conciliação estarem validados.
- Integração automática multirrede com Instagram/TikTok funcionando sem revisão de API.
- “Tela cheia de estatísticas” como prova de valor antes de alguém usar. Por isso a Home continua vazia.

---

## 7. Plano de marketing e conteúdo — estratégia pequena e executável

### Posicionamento de trabalho

**Ideia central:** o Futebas existe para quem sustenta o time fora das quatro linhas — quem paga o campo, organiza a lista, escolhe quem leva a bola, presta contas e cria visibilidade. Foco em mulheres que fazem o futebol amador acontecer, sem retratá-las apenas como torcedoras.

**Tom de voz:** próximo, prático e respeitoso. Menos “tecnologia revolucionária”, mais linguagem real de grupo de time. Mostrar resolução concreta de microproblemas (“quem leva a bola sábado?”, “como prestar conta do aluguel sem parecer cobrança pessoal?”).

### Três séries editoriais + janela Brasil 2027

1. **“Quem leva a bola?” (rotina e tarefas)** — enquetes e listas curtas sobre papéis rotativos; mostra o futuro módulo de tarefas e convida comentários com histórias reais.
2. **“Caixa aberto, confiança inteira” (finanças)** — educação simples sobre rateio, aluguel, recibo, transparência e separação entre dinheiro pessoal e dinheiro do time. Sem prometer rentabilidade, isenção fiscal ou sistema financeiro pronto.
3. **“Bastidores de quem organiza” (pessoas)** — mini-histórias ou relatos anônimos de tesoureiras/presidentas; mostra a pessoa por trás da gestão e humaniza a marca.
4. **Linha editorial “Brasil 2027 no campo local”** — fatos oficiais datados (24 jun–25 jul de 2027) conectados à pergunta: qual infraestrutura o futebol feminino de base precisa agora? Sempre texto original, fonte citada e aviso de independência quando necessário.

### Cadência de 2 semanas

- **3 publicações principais por semana** (ex.: terça carrossel/checklist, quinta vídeo curto com roteiro de 20–35 s, sábado história/enquete nos Stories). Mais **1 sequência curta de WhatsApp Status por semana** para público próximo.
- **Roteiro de conteúdo com agentes:** agente pesquisa/fonte → agente redige 2 variações → Bot de revisão sinaliza afirmação sem fonte, marca registrada ou promessa de produto → você aprova em lote (30–45 min) → você ou pessoa designada publica manualmente.
- **Distribuição:** WhatsApp é canal de conversa e grupos — não tratar como mural para spam. Instagram serve para vitrine e narrativa visual; Reels/TikTok para alcance de bastidores; LinkedIn pode funcionar para parcerias, negócios e potenciais apoiadores institucionais, secundário nesta fase.
- **Mídia paga:** R$ 0 nestas duas semanas, como recomendação. Antes de validar mensagem, público e página de destino, tráfego pago compra métrica cara sem prova de retenção.

### Funil simples da duas semanas

Conteúdo ou grupo local → conversa direta (“posso te ouvir 15 min sobre como vocês dividem campo e caixa?”) → entrevista → convite para testar protótipo → teste agendado de 20 minutos → decisão do módulo principal. Um único link/formulário de inscrição deve perguntar: cidade, nome do time/coletivo, papel, tamanho aproximado do elenco, principal dor (campo, caixa, tarefas, jogo ou conteúdo) e canal preferido.

---

## 8. Cronograma por departamento após a linha de base

Horizontes de **30 e 60–90 dias** para orientar o orçamento e o backlog depois que os 14 dias fecharem. Não são promessas de data fixa; dependem da capacidade real e do resultado das entrevistas.

| Departamento | Semanas 3–6 (pós-sprint) | Dias 60–90 (escala do produto validado) | Indicador de saúde (sem métrica de vaidade) |
|---|---|---|---|
| **Desenvolvimento / Backend / Plataforma** | Consolidar backend Go 1.27+ + Postgres, auth real por e-mail, RBAC por time, convites rastreados; entregar módulo vencedor (projeção: Financeiro/Aluguel) com ledger, recibos e Stripe Checkout em teste → produção limitada quando aprovado; auditoria de acessibilidade e PWA | Escala de tarefas recorrentes, módulo Partida (placar, tempo, eventos, funcionamento offline e reconciliação), testes de carga moderada e observabilidade (logs, métricas, alertas) | Tempo de abertura no 3G, taxa de crash/erro, % de testes críticos passando em CI, latência de escrita e zero divergência de conciliação conhecida |
| **Produto & UX** | Fechar persona primária e segunda persona (ex.: tesoureira vs. capitã); wireflows de onboarding → primeira cobrança/tarefa; entregar a primeira versão da Home preenchida pelo módulo vencedor | Jornadas multi-equipe e papéis delegáveis; pesquisa contínua com ciclo mensal; acessibilidade e linguagem simples testadas com usuárias reais | % de novos grupos que completam a 1ª ação útil em 24h; retenção semanal dos times piloto; número de tarefas concluídas sem ajuda do fundador |
| **Marketing & Conteúdo** | Operar calendário de 3 publicações/semana; criar banco de 10 perguntas frequentes sobre gestão do time; testar 2 séries visuais; coletar depoimentos autorizados do piloto | Guia aberto/gratuito de organização de time feminino (lead magnet útil, sem spam); kit de imprensa independente; preparação editorial de calendário 2027 com linhas específicas por cidade/fase | Custo por entrevista/agendamento qualificado; taxa de conteúdo → conversa; % do tráfego ou leads vindos de indicação/orgânico vs. impulsionado |
| **Comunidade & Parcerias** | Programa-piloto de 3–5 times com canal direto de feedback; mapear 10 coletivos, escolinhas ou ligas amadoras para parcerias; manual do gestor em 1 página | Programa de embaixadoras com regras transparentes (sem pirâmide nem promessa financeira); parcerias com organizadores de torneios, locadores de quadra/campo e marcas que queiram apoiar futebol feminino com contrato claro | Número de times ativos (não só instalados), reuniões de parceria que avançam para piloto, taxa de resposta a suporte dentro do SLA combinado |
| **Financeiro, Pagamentos & Jurídico** | Confirmar modelo societário/fiscal, conta Stripe e meios habilitados; definir preço (gratuito piloto vs. assinatura por time) por disposição de pagamento; termos, privacidade, política de reembolso e conciliação Stripe × ledger | Avaliar Stripe Billing/Pix Automático **apenas** após validar comportamento real da conta; procedimentos para inadimplência, contestação, estorno e saída de dados; revisão tributária periódica | Taxa de falha em cobranças, tempo de conciliação semanal, divergências abertas, % de usuárias entendendo taxas antes de pagar |
| **QA, Segurança & Dados** | CI obrigatório, testes E2E nos fluxos de auth/convite/cobrança, controle de permissões cross-team e pentest leve; schema de analytics mínimo | Testes de carga de dias de jogo, simulação de caos em webhooks/offline, revisão LGPD de retenção/eliminação e painéis de saúde de negócio por coorte (sem ranking público indevido) | Cobertura das jornadas críticas (não perseguir % de linhas), incidentes por mês, tempo de recuperação e eventos com consentimento/rastreabilidade documentados |

---

## 9. Governança de custo e tempo dos agentes

- Comece cada sessão de agente com um issue de escopo pequeno. Se um agente passar de ~2 iterações falhando no mesmo teste ou ambiente, pare e chame o orquestrador/humano com o log — não deixe loop consumir tokens.
- Agrupe conteúdo em lotes (6 legendas por vez) em vez de abrir uma conversa por post.
- Use modelos rápidos/baratos para renomeação, testes repetitivos, formatação e rascunhos; reserve revisão arquitetural e pagamentos para o modelo/revisor mais cuidadoso. A estratégia “modelo de planejamento forte → modelo mais rápido executando specs bem fechadas” só funciona bem quando os Critérios de Aceite e testes estão explícitos; caso contrário o modelo executor amplifica ambiguidades rapidamente.
- Rode processos pesados de build em CI/ambiente previsível. Neste workspace específico, o build em `/mnt/agents` usa o script auxiliar documentado no `README.md` para contornar o filesystem `drive9`.

## 10. Decisões que só você (humano) deve tomar

1. Quem é a primeira cliente ideal: time amador de mulheres, escolinha, coletivo ou liga? (Hipótese inicial: time/coletivo amador organizado por mulheres.)
2. O dinheiro entra na conta do time, na conta de uma pessoa ou passa pela conta do Futebas? (A última opção muda radicalmente compliance, Stripe Connect e risco.)
3. E-mail como primeiro fator de confirmação ou telefone/SMS obrigatório? (Recomendação econômica: e-mail primeiro, telefone opcional; validar preferência real nas entrevistas.)
4. Home recebe primeiro Financeiro ou Tarefas — baseado nas entrevistas, não no que rende melhor vídeo.
5. Quando tirar a flag de demonstração e permitir dados financeiros reais. Critério mínimo: auth real, backend autorizado, testes de webhook, política de backup e termos publicados.
