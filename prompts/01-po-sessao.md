# Prompt da Sessão 1 — PO Agêntico (Portão 1)

> COMO USAR: o cronograma já está em `docs/Cronograma-Futebas-14-dias.md`.
> No terminal, na raiz do repo, rode `kimi --plan --agent po` (modo plano + perfil PO na sessão principal, sem subagentes).
> Modelo: K3.2 Flash `high` (`/model` e `/effort` uma única vez, no início). NÃO troque modelo nem effort no meio da sessão.

Leia apenas: `app/AGENTS.md`, `docs/FEATURE_LOGIN.md`, `docs/AI_CONTEXT.md`, as seções 2, 3, 4 e 5 de `docs/Cronograma-Futebas-14-dias.md` (linhas 37 a 195; não leia as outras linhas) e liste via Glob apenas `gateway/internal/**/*.go` e `app/src/app/features/*`. Não varra o resto do repositório.

Decisões fixas do fundador (não reabra sem evidência forte de mercado; stack, pastas e auth já são fatos do repo):
- Todo backend fica em **Go 1.27+ no módulo existente `gateway/`** (`futebas/gateway`), implementado pelo especialista `go-developer`. **Não planeje `server/` novo**, nem NestJS/Fastify/Prisma ou backend Node. Frontend Angular 22 em **`app/`** (`app/src/`), implementado por `frontend-angular`.
- **Auth já implementada — reaproveitar, não refazer:** e-mail/senha + Google/Apple com JWT Bearer (access/refresh rotativo em `gateway/internal/auth`, `gateway/internal/token` e `/auth/...`) e login Angular em `app/`. Não proponha magic link/OTP, troca para cookie HttpOnly nem reescrita de autenticação. Novas rotas privadas devem usar o middleware JWT existente.
- Queremos engajar mulheres em peladas, rachas e babas femininas (majoritariamente em quadras society alugadas, sem excluir quadra comunitária), além de times/coletivos femininos. Mecanismo de retenção: **Racha Âncora** (grupo fixo de 8–12 mulheres + convidadas, horário previsível, lista fechada 48h antes para não sobrar aluguel a pagar, acolhimento de quem nunca jogou ali).
- MVP em 14 dias com você humano limitado a 5h/dia. **Baixa manual do pagamento Pix direto registrada pela tesoureira** já serve o piloto; Stripe Checkout/webhook só entra em modo teste atrás de feature flag e nunca bloqueia o piloto. NÃO fazer marketplace aberto de rachas. NÃO incluir placar/estatísticas ao vivo no núcleo do MVP.

Sua tarefa nesta sessão (modo plano): proponha um plano de escrita para DOIS arquivos curtos, sem criar nenhum outro arquivo:
- `docs/mvp/PRD-MVP.md`: até 4 páginas. ICP primário e secundário, 1 jornada principal ponta a ponta ("organizar o jogo desta semana e fechar o rateio do aluguel"), DENTRO e FORA de escopo para 14 dias, critérios objetivos de sucesso do piloto assistido com 3 rachas/babas femininos, e seção "Fatos vs Hipóteses vs Decisões para Guilherme" (máximo 5 perguntas de decisão).
- `docs/mvp/BACKLOG.md`: 8 a 12 issues pequenas ordenadas, cada uma com: `ID` (`FUT-01`...), `Título`, `Agente responsável` (`go-developer` para tudo em `gateway/`; `frontend-angular` para tudo em `app/`; nunca outro agente de backend), `Contexto (2 linhas)`, `Escopo`, `Fora de escopo`, `Arquivos permitidos` (ex.: `gateway/internal/booking/**` ou `app/src/app/features/booking/**`), `Critérios de Aceite verificáveis (3 a 5 bullets — para backend inclua teste de acesso cross-team quando houver dado de time)`, `Comando de teste` (`cd gateway && go vet ./... && go test ./...` para Go; `cd app && npm run test:run` para Angular — indicar o foco específico de pacote quando couber), `Depende de` e `Pode rodar em paralelo com quais IDs` (sem sobrepor arquivos).

Após eu aprovar o plano no modo plano, grave apenas esses dois arquivos e pare. Não escreva código e não chame subagentes.
