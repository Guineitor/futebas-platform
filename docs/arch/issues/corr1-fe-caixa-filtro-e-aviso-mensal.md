# Issue CORR1-FE-CAIXA — Caixa sem rateio por jogo no mensal, seletor upcoming=true e RBAC presidente+tesoureira

- **ID:** `CORR1-FE-CAIXA` (parte FE de `P1-02` + alinhamento RBAC Caixa)
- **Status:** Concluída (mergeada na `main` em 2026-12-31)
- **Severidade:** P1
- **Agente responsável:** `frontend-angular`
- **Origem:** `docs/arch/issues/p1-02-caixa-cobra-aluguel-mensal-por-jogo.md` (Caixa chamava `GET /games` sem `upcoming=true`, selecionava `games[0]` que pode ser jogo passado e permitia "Gerar rateio" no mensal) + decisão PO: backend bloqueia `GenerateCharges` no mensal com `422 MONTHLY_USE_MONTHLY_FEES` e passa a aceitar `presidente` OU `tesoureira` nas ações do ledger.

## História
Como tesoureira ou presidente, quero que a aba Caixa mostre apenas jogos futuros para cobrança por jogo no racha diário e, no racha mensal, me oriente a usar a mensalidade em vez de gerar cobrança por jogo duplicada.

## Escopo
1. **API de jogos do Caixa (`app/src/app/features/caixa/caixa-api.service.ts`):** `listGames(teamId)` passa a chamar `GET /api/teams/{teamId}/games?upcoming=true` (via `HttpParams` ou query string usando padrão do arquivo), para o seletor não listar jogos passados antigos. Verifique impacto nos testes/consumidores de `CaixaApiService.listGames` dentro de `caixa/**` e ajuste-os.
2. **Seleção de jogo em `caixa.ts`:** nunca deixar `games[0]` antigo pré-selecionado silenciosamente; com `upcoming=true` os jogos são futuros — ordenar por `startsAt` crescente (mais próximo primeiro) se ainda não vierem ordenados e manter o primeiro futuro selecionado por padrão, limpando seleção se a lista vier vazia. Preservar fluxos de gerar/listar charges, dar baixa, estornar e trava de botões existentes.
3. **Racha mensal (`paymentFrequency === 'mensal'` do time ativo):**
   - Ocultar botão/ação **"Gerar rateio"** (botão que chama `POST .../games/{gameId}/charges`) para TODOS os papéis no mensal, independentemente do jogo selecionado, e exibir bloco/nota informativa clara (ex.: classe `.monthly-rateio-info` com `role="status"` ou texto visível) explicando que em racha mensal a cobrança do aluguel do ciclo é feita pela **mensalidade** (Home Racha), não por rateio por jogo.
   - Se backend responder `422` com código `MONTHLY_USE_MONTHLY_FEES` (ex.: corrida de estado antigo), mapear mensagem amigável orientando usar mensalidade em vez de erro genérico.
   - Histórico de cobranças já existentes, se já renderizado via `ListCharges`, pode continuar visível se não houver botão de gerar rateio (ou esconder seção de rateio de jogo quando mensal sem destruir visualização de saldo/extrato do ledger). Saldo/extrato (`GetLedger`) continua aparecendo para todos os membros conforme regra atual.
4. **RBAC das ações do Caixa:** em `caixa.ts`/`caixa.html`, onde hoje botões de Gerar rateio / Dar baixa / Estornar exigem `activeRole() === 'tesoureira'`, passar a aceitar **`presidente` OU `tesoureira`** (`membro` continua sem esses botões de escrita). No mensal, botões de dar baixa/estornar charges por jogo ficam ocultos se a seção de rateio for mensal estiver oculta, ou disponíveis para charges históricas — escolha consistente documentada no spec (recomendado: manter baixa/estorno de charges históricas visíveis apenas para pres/tes).

## Fora de escopo
- Alterar `monthly-fees` ou `rachas/**` (outro lane FE está trabalhando lá em paralelo), `gateway/**`, `scripts/**`, novas rotas ou contratos HTTP além do query param `upcoming=true`.

## Arquivos permitidos (pode criar/editar SOMENTE estes)
- `app/src/app/features/caixa/**` (`caixa.ts`, `caixa.html`, `caixa.css`, `caixa-api.service.ts`, `caixa.model.ts` se necessário, `caixa-test-utils.ts` e todos os `*.spec.ts` dessa pasta)

## Critérios de Aceite
1. `listGames` chama `/api/teams/{teamId}/games` com `upcoming=true` (spec com `HttpTestingController` verificando `req.urlWithParams` contém `upcoming=true`). Jogos passados não são pré-selecionados; seleção padrão é o jogo futuro mais próximo (`startsAt` mais cedo).
2. Em time mensal, não existe botão que dispara `POST .../games/{id}/charges` ("Gerar rateio") e aparece orientação visível `.monthly-rateio-info` mencionando mensalidade; `POST` não é chamado. Se `422 MONTHLY_USE_MONTHLY_FEES` ocorrer, mensagem amigável aparece sem erro não tratado.
3. Em time diário, `presidente` e `tesoureira` veem e usam ações de rateio/baixa/estorno; `membro` não vê botões de escrita e `ListCharges`/`GetLedger` continuam carregando.
4. `cd app && npm run test:run` e `cd app && npm run build` passam de verdade; zero `any`/`$any`/`ngModel`; HTML balanceado.

## Prompt para o agente
```text
Implemente SOMENTE a issue CORR1-FE-CAIXA descrita em docs/arch/issues/corr1-fe-caixa-filtro-e-aviso-mensal.md (leia este arquivo primeiro, junto com app/AGENTS.md e README.md do app conforme manda app/AGENTS.md).
Leia apenas: issue, app/AGENTS.md, app/package.json, arquivos de app/src/app/features/caixa/ e os tipos/serviços de contexto de team já importados por caixa.ts (leitura pontual, ex.: como ler paymentFrequency do activeTeam via teamContext). Não varra o repo.

Agente/papel: frontend-angular (Angular 22 zoneless, Signals imutáveis, sem zone.js/ngModel/any/$any).
Contexto: time ativo tem paymentFrequency ('mensal'|'diaria') acessível via teamContext.activeTeam() (verificar campo exato lido em caixa.ts). Backend paralelo mudará GenerateCharges para recusar mensal (422 MONTHLY_USE_MONTHLY_FEES) e aceitar pres/tes em ledger.
Pontos exigidos:
- listGames com upcoming=true (HttpParams para consistência). Ordenar futuros por startsAt ASC e selecionar o primeiro (sem selecionar passado). Limpar gameId selecionado quando lista vazia.
- No mensal ocultar ação "Gerar rateio" e mostrar .monthly-rateio-info explicando que no mensal a cobrança do aluguel é feita pela mensalidade na Home Racha. Tratar erro com code 'MONTHLY_USE_MONTHLY_FEES' com mensagem amigável (ler formato de erro da API usado em caixa.ts, ex.: err.error?.error?.code ou err.error?.code — confira formato no código existente).
- Botões de escrita (gerar rateio no diário, dar baixa, estornar) visíveis para presidente OU tesoureira; membro sem botões de escrita. Ajuste specs existentes em caixa/*.spec.ts e caixa-test-utils.ts que mockavam GET /games sem upcoming ou esperavam pres 403 na UI para refletirem a nova regra aprovada, SEM enfraquecer cobertura de erros.

Arquivos permitidos: SOMENTE app/src/app/features/caixa/**. Se precisar editar fora, pare e reporte.
Testes: node 22 disponível (v22.23.4); não rodar npm install. Rode focado cd app && npx ng test --include='src/app/features/caixa/*.spec.ts' --watch=false durante o ajuste e UMA vez no fim cd app && npm run test:run && npm run build. Informe resultado real (exit code, nº de testes).
PROIBIDO git commit/push/merge ou editar fora de caixa/. Deixe alterações na worktree. Entregue resumo objetivo com arquivos alterados e resultados reais.
```
