# Prompt da Sessão 1 — PO Agêntico (Portão 1)

> COMO USAR: copie `Cronograma-Futebas-14-dias.md` (já atualizado para Go 1.27+) para `docs/Cronograma-Futebas-14-dias.md` na raiz do seu repo.
> No terminal, rode `kimi --plan` (modo plano: lê sem alterar até você aprovar). Abra sessão nova.
> Modelo sugerido: K3.2 Flash HIGH (ou K3.1 Pro HIGH só nesta sessão de decisão).
> Cole o texto abaixo. NÃO troque de modelo nem de effort no meio desta sessão.

Leia apenas: `AGENTS.md`, as seções 2, 3, 4 e 5 de `docs/Cronograma-Futebas-14-dias.md` (não leia as outras seções) e a lista de arquivos de `src/app/features/`.

Decisões fixas do fundador (não reabra sem evidência forte de mercado; a stack é decisão técnica já tomada):
- Todo backend será **Go 1.27+** na pasta `server/`, implementado pelo especialista `go-developer` — não preveja NestJS/Fastify/Prisma nem backend Node. Frontend continua Angular 22 em `src/`.
- Queremos engajar mulheres em peladas, rachas e babas femininas (majoritariamente em quadras society alugadas, sem excluir quadra comunitária), além de times/coletivos femininos. Mecanismo de retenção: **Racha Âncora** (grupo fixo de 8–12 mulheres + convidadas, horário previsível, lista fechada 48h antes para não sobrar aluguel a pagar, acolhimento de quem nunca jogou ali).
- MVP em 14 dias com você humano limitado a 5h/dia. **Baixa manual do pagamento Pix direto registrada pela tesoureira** já serve o piloto; Stripe Checkout/webhook só entra em modo teste atrás de feature flag e nunca bloqueia o piloto. NÃO fazer marketplace aberto de rachas. NÃO incluir placar/estatísticas ao vivo no núcleo do MVP. Login por e-mail (magic link/OTP real via API Go); Apple OAuth e Google OAuth ficam para depois do MVP (Google opcional só se o fluxo Go de e-mail já estiver estável).

Sua tarefa nesta sessão (modo plano): proponha um plano de escrita para DOIS arquivos curtos, sem criar nenhum outro arquivo:
- `docs/mvp/PRD-MVP.md`: até 4 páginas. ICP primário e secundário, 1 jornada principal ponta a ponta ("organizar o jogo desta semana e fechar o rateio do aluguel"), DENTRO e FORA de escopo para 14 dias, critérios objetivos de sucesso do piloto assistido com 3 rachas/babas femininos, e seção "Fatos vs Hipóteses vs Decisões para Guilherme" (máximo 5 perguntas de decisão).
- `docs/mvp/BACKLOG.md`: 8 a 12 issues pequenas ordenadas, cada uma com: `ID` (`FUT-01`...), `Título`, `Agente responsável` (`go-developer` para tudo em `server/`; `frontend-angular` para tudo em `src/`; nunca outro agente de backend), `Contexto (2 linhas)`, `Escopo`, `Fora de escopo`, `Arquivos permitidos`, `Critérios de Aceite verificáveis (3 a 5 bullets — para backend inclua teste de acesso cross-team quando houver dado de time)`, `Comando de teste` (`cd server && go vet ./... && go test ./...` para Go; `npm run test:run` para Angular — indicar o foco específico de pacote se couber), `Depende de` e `Pode rodar em paralelo com quais IDs` (sem sobrepor arquivos).

Após eu aprovar o plano no modo plano, grave apenas esses dois arquivos e pare. Não escreva código e não chame subagentes.
