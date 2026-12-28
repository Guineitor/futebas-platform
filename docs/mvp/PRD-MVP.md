# PRD do MVP — Futebas (14 dias)

## 1. Visão e recorte

Fazer mulheres jogarem mais vezes, com menos atrito para organizar o jogo e fechar o caixa do aluguel. Foco em peladas, rachas e babas femininos (prioritariamente em quadras society alugadas por horário, sem excluir quadra comunitária) e em times/coletivos femininos organizados por mulheres.

Mecanismo de retenção: **Racha Âncora** — grupo fixo de 8–12 mulheres mais convidadas, horário semanal previsível, lista fechada 48 horas antes do início para evitar sobra de aluguel sem rateio e acolhimento explícito de quem nunca jogou naquele grupo.

Fato de mercado: a Copa do Mundo Feminina FIFA 2027 ocorre no Brasil de 24 de junho a 25 de julho de 2027 (fonte oficial FIFA citada em `docs/Cronograma-Futebas-14-dias.md`, seção 2). Isso dá horizonte de conversa pública, não garante adoção nem assinatura. O Futebas se posiciona de forma independente, sem logo oficial, escudos ou linguagem de patrocínio.

## 2. ICP (perfil de cliente ideal)

- **Primário:** organizadora ou tesoureira de um racha/baba feminino recorrente (Racha Âncora em formação ou existente) em quadra society alugada com horário previsível. Acumula três dores simultâneas: juntar o valor do aluguel, cobrar e mostrar saldo sem constrangimento e distribuir tarefas repetitivas (bola, coletes, chave, pagamento do campo). Tem 8–12 presenças esperadas e convida reservas.
- **Secundário:** jogadoras fixas e convidadas/iniciantes que precisam saber onde e quando é o jogo, quanto custa, confirmar presença com um toque e receber orientação de acolhimento; além de times/coletivos femininos liderados por mulheres com a mesma rotina semanal que reutilizam o mesmo fluxo sem mudança de produto.

## 3. Jornada principal ponta a ponta: "organizar o jogo desta semana e fechar o rateio do aluguel"

1. **Entrar:** a organizadora entra com o login já existente (e-mail/senha ou Google/Apple, JWT Bearer com refresh rotativo). Nenhum fluxo novo de autenticação é criado.
2. **Criar ou entrar no racha:** ela cria o Racha Âncora (nome, dia/horário previsível, quadra habitual, valor padrão do aluguel) ou entra em um racha existente informando o **código de convite** copiado pela organizadora. O código é compartilhado manualmente por ela; o app não importa agenda de contatos nem envia mensagens externas automáticas.
3. **Organizar o jogo da semana:** o sistema propõe a próxima data a partir do horário previsível (ou ela cria a data manualmente), com local e valor do aluguel. Cada jogo tem `closesAt = startsAt - 48h`.
4. **Confirmar presença e acolher:** membros confirmam ou recusam presença (`RSVP`). A organizadora pode registrar presença de convidadas sem conta no app (por nome) e marcar quem vai pela primeira vez (`isFirstTime`). O cartão mostra confirmadas e referência da faixa 8–12, além do texto "Primeira vez jogando com a gente?" com orientações práticas.
5. **Fechar a lista 48h antes:** ao chegar em `closesAt`, novas entradas são recusadas (`409 LIST_CLOSED`) e a tela exibe lista fechada; cancelamentos continuam permitidos e atualizam a contagem. O estado de fechada é derivado do horário atual, sem depender de job/cron.
6. **Gerar o rateio:** pela tesoureira, sob comando explícito e idempotente, o app gera as cobranças do aluguel dividindo `rentAmountCents` igualmente entre as confirmadas naquele momento (centavos restantes distribuídos de forma determinística para que a soma das cobranças seja exatamente o aluguel; reexecução não duplica cobranças).
7. **Pagar e dar baixa Pix:** as jogadoras pagam via Pix direto para a tesoureira/chave combinada fora do app. A tesoureira registra a **baixa manual do Pix** no app (ação exclusiva do papel `tesoureira`), com confirmação e proteção contra duplo clique. O backend grava status da cobrança e entrada no livro-caixa na mesma transação.
8. **Ver saldo e estornar:** todas as membros do racha veem o **saldo interno** (`SUM` do livro-caixa) e o extrato. Saldo interno é sempre separado de qualquer saldo Stripe. Erro ou pagamento revertido gera **estorno por lançamento de reversão** (entradas do ledger nunca são editadas nem apagadas).
9. **Distribuir as tarefas do dia:** as 5 tarefas rotativas (`bola`, `coletes`, `pagar_aluguel`, `levar_caixa`, `sumula`) ficam abertas para qualquer membra do racha assumir ("Eu levo"), concluir e confirmar. Tarefa tem `assigneeId` e status, e **não** vira papel de RBAC.

Requisitos transversais de UX e segurança:
- Toda interface com estados vazio, carregando, erro (mensagem PT-BR curta segura) e sucesso; mobile-first em 375px sem scroll horizontal, touch targets ≥44px, botões com labels e `type` correto, modais/confirmações fecháveis com Esc.
- Multi-tenancy: toda consulta/escrita valida `teamId` contra membership no servidor usando o `userID` do JWT (`UserIDFromContext`). Acesso cross-team retorna 403/404.
- PWA e rede: cache apenas para app shell/leituras seguras; mutações de presença e **qualquer mutação de dinheiro exigem resposta do servidor** e nunca são enfileiradas cegamente offline. Estado de caixa é recarregado do servidor após cada confirmação.

## 4. Escopo em 14 dias (5h/dia humano = 70h)

### DENTRO de escopo
- Reaproveitamento integral da auth JWT existente em `gateway/internal/auth`, `gateway/internal/token` e login Angular (`AuthService`, interceptor, gates por signals), com `AuthMiddleware` em todas as novas rotas `/api/...` e proxy Angular `/api`.
- OpenAPI do slice (`docs/arch/openapi-slice1.yaml`) escrito antes de paralelizar frontend e backend.
- Multi-tenancy e RBAC mínimo com um papel por membership: `presidente` (gerencia papéis/membros do racha), `tesoureira` (gera rateio, dá baixa manual Pix e estorna), `membro` (lê racha, saldo e extrato; faz RSVP; assume tarefas). Criador nasce `presidente` e pode atribuir `tesoureira` a si mesmo ou a outra membra.
- Migração SQL idempotente `002_mvp_slice.sql` com **7 tabelas novas** (limite ≤9): `teams`, `memberships`, `game_sessions`, `game_rsvps`, `charges`, `ledger_entries`, `task_occurrences`. Reutiliza `users` do auth sem alterá-la.
- Domínio Go em pacotes `gateway/internal/team`, `gateway/internal/booking`, `gateway/internal/ledger` e `gateway/internal/tasks`, em stdlib `net/http` + `pgx`, sem framework HTTP novo.
- Frontend Angular 22 zoneless em `app/src/app/features/` (`rachas`, `jogo`, `caixa`, `tarefas`) e `core/team`, com `@Service()`, Signals, Signal Forms, sem `provideRouter` (navegação por signals no shell).

### FORA de escopo
- Marketplace aberto de rachas, busca pública ou descoberta geográfica de grupos.
- Placar, súmula ao vivo, estatísticas ou `MatchEvent` no núcleo (inclusive corta a POC do Dia 11 do cronograma antigo para proteger o caixa).
- Nova pasta `server/` ou backend Node/NestJS/Fastify/Prisma; mudança de auth para OTP/magic link, cookie HttpOnly ou reescrita do login.
- Stripe no caminho do piloto: Checkout/webhook fica fora das issues de 14 dias. Se entrar depois, será em modo teste atrás de feature flag, nunca bloqueando o piloto e em migração posterior.
- Stripe Connect, custódia/intermediação de dinheiro de terceiros, repasses, CNPJ/taxas de plataforma e recorrência Pix Automático.
- Envio automático de cobranças ou mensagens por WhatsApp/SMS/e-mail, importação/sincronização de agenda de contatos (LGPD: minimização e ação da própria usuária).
- App nativo/Capacitor, push confiável iOS, 2FA/quórum de aprovação, vice/secretaria como papéis separados e governança avançada.

## 5. Critérios objetivos de sucesso do piloto assistido (3 rachas/babas femininos)

Etiquetas: **C** = compromisso sob nosso controle; **G** = meta-hipótese externa (medida, não prometida como garantia).

- **(C) Engenharia verde:** `cd gateway && go vet ./... && go test ./...`, `cd app && npm run build` e `cd app && npm run test:run` passando na `main` integrada.
- **(C) Segurança e isolamento:** zero bugs P0/P1 abertos de auth, permissão, tenant ou caixa; 100% das rotas com dado de time com teste cross-team esperando 403/404; ausência de segredos ou chaves reais no repositório.
- **(C) Integridade financeira:** dupla baixa e duplo estorno bloqueados por constraint/transação em teste; soma das cobranças do rateio igual ao aluguel ao centavo; saldo exibido igual à soma do `ledger_entries` em todos os cenários testados.
- **(G) Adoção real das 3 tesoureiras:** 3 rachas/babas femininos concluem pelo menos 1 ciclo semanal completo real no app (jogo aberto → lista fechada → rateio → baixa manual) durante a janela de piloto.
- **(G) Uso pelo grupo e corte 48h:** em cada ciclo piloto, ≥1 rateio por racha tem todas as baixas Pix conferidas sem divergência de valor; ≥80% das presenças confirmadas até o fechamento são feitas pela própria jogadora (RSVP self-service), não digitadas pela organizadora.
- **(G) Economia de trabalho e retenção percebida:** fechamento do rateio + baixas da semana leva ≤10 minutos de tempo ativo da tesoureira (medido em sessão assistida); pelo menos 2 das 3 tesoureiras respondem "sim" à pergunta "você usaria para fechar o próximo jogo do seu racha?".

## 6. Fatos vs Hipóteses vs Decisões para Guilherme

### Fatos (verificados em docs do repo)
- Backend existente é `gateway/` (módulo `futebas/gateway`, Go, `net/http` + `pgx`) com `auth` e `token` implementados e login Angular em `app/` funcionando com JWT Bearer e refresh rotativo.
- A Copa Feminina 2027 é no Brasil de 24/06 a 25/07/2027 (FIFA); proibido uso não licenciado de marca/escudos.
- Documentação Stripe citada no cronograma confirma Pix em BRL para contas elegíveis (mínimo BRL 0,50) e apresenta divergência sobre recorrência via Pix Automático (exige validação no painel antes de prometer).
- Orçamento humano: 14 dias a 5h/dia (70h). O backend deve ser único por domínio sob `go-developer`; `frontend-angular` cuida de `app/`.

### Hipóteses (a validar no piloto e nas entrevistas)
- Caixa (aluguel/rateio) + tarefas é uma dor de maior frequência semanal do que placar/partida ao vivo; a escolha final da Home ainda deve ser revista após 6–10 entrevistas/testes.
- O corte de lista em 48h + previsibilidade de horário do Racha Âncora reduz prejuízo de aluguel e aumenta retorno semanal.
- Pix manual direto para a tesoureira com baixa registrada no app resolve o financeiro do piloto sem Stripe, sem custódia e sem fricção regulatória.
- Três papéis simples (`presidente`, `tesoureira`, `membro`) e código de convite são suficientes sem burocratizar a entrada.

### Decisões para Guilherme (máximo 5 — recomendações prontas para não travar)
1. **D1 — Módulo backend:** confirmo oficialmente que todo o backend do MVP fica em `gateway/` (descartando `server/` citado no texto antigo do cronograma)? **Recomendação:** sim, fato já decidido no repositório.
2. **D2 — Papéis e permissão de caixa:** confirmo RBAC mínimo com 1 papel por membership (`presidente`, `tesoureira`, `membro`), sendo baixa/estorno **exclusivos de `tesoureira`** e `presidente` podendo atribuir/reatribuir papéis? **Recomendação:** sim; a organizadora solo pode se promover a `tesoureira` quando quiser lançar.
3. **D3 — Entrada de membros no piloto:** convite por **código do racha** (`invite_code`) copiado pela organizadora e usado por usuárias já autenticadas (`POST /api/teams/join`), em vez de importação de contatos ou envio de convites por e-mail? **Recomendação:** sim, código de convite — simples, LGPD-friendly e sem tabela extra.
4. **D4 — Regra do corte de 48h e rateio:** após `closesAt`, bloquear novas entradas (`409 LIST_CLOSED`) e permitir cancelamentos, com rateio disparado manualmente e de forma idempotente pela tesoureira (snapshot das confirmadas na hora, sem cron)? **Recomendação:** sim.
5. **D5 — Stripe nos 14 dias:** manter Stripe Checkout/webhook totalmente fora das 10 issues deste ciclo, mesmo em modo teste, protegendo as 70 horas humanas? **Recomendação:** sim; teste Stripe em modo teste atrás de feature flag fica para um ciclo posterior com migração própria.
