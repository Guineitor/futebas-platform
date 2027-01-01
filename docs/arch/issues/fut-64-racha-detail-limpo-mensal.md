# FUT-64 — `RachaDetail` sem bola e sem cadastro/lista de externos no mensal (diária preservada)

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-64-racha-detail-mensal --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`) e `app/node_modules` disponível (symlink ou `npm ci`).
> Pode rodar em paralelo com todas as issues da Wave 1 e Wave 2 (FUT-53..63, FUT-66, FUT-68) — você só edita `racha-detail/**`. A movimentação da section para baixo da lista e abertura do modal externo são feitas por **FUT-65** (`rachas.html`).

Implemente SOMENTE a issue FUT-64 abaixo.

Leia apenas (PROIBIDO ler `docs/mvp/BACKLOG.md`, cronogramas ou varrer o repo): `app/AGENTS.md` e todos os arquivos dentro de `app/src/app/features/rachas/racha-detail/` (`racha-detail.ts`, `racha-detail.html`, `racha-detail.css`, `racha-detail.spec.ts`, `racha-detail-config.spec.ts`, `racha-detail.model.ts`, `racha-detail-api.service.ts`, `invite-message.ts` e demais specs desta pasta via Glob `app/src/app/features/rachas/racha-detail/*.spec.ts`). Não ler `rachas.ts/html` (a integração é FUT-65).

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-64`
- Título: `RachaDetail` no mensal exibe apenas dados do racha/configuração (sem `Quem tá com a bola` e sem seção de externos), mantendo diária intacta
- História: Como organizadora de um racha mensal, quero o Detalhe do racha apenas com as informações do racha e sem blocos de bola ou cadastro de pessoas sem conta, para deixar a tela mais limpa quando essas ações estiverem direto na lista de membros.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto: `racha-detail.html` hoje contém `.ball-section` (`Quem tá com a bola`, select e `Salvar bola`, linhas 76–108) e `.externals-section` (`Pessoas sem conta no app`, lista de externos e form inline de novo externo, linhas 110–159). O componente já tem computed/método `isMonthly()` usado no próprio template (`racha-detail.html:33,48,60`). No Lote 7, no mensal a bola passa a ser ícone na linha da tabela de membros e o externo é cadastrado por botão + modal acima da tabela, aparecendo na própria tabela com selo `Externo`. Na **diária**, bola e externos continuam exclusivamente dentro de `Detalhe do racha` e **precisam continuar existindo lá**.

## Escopo (implemente exatamente isto)

1. **Template (`racha-detail.html`):**
   - Envolver o bloco `.ball-section` inteiro em `@if (!isMonthly()) { ... }` (usando o `isMonthly()` já existente no componente).
   - Envolver a `<section class="externals-section" aria-labelledby="externals-title">...</section>` inteira em `@if (!isMonthly()) { ... }` — no mensal ela some completamente (incluindo lista de nicknames com convidar/remover e o `<form class="external-form">`).
   - **Manter** dentro da section `.racha-detail` (sempre visíveis conforme regra de colapso `expanded()` atual — não alterar botão accordion `Detalhe do racha` nem comportamento de expandir/recolher): `.team-facts` (`dl`), `.detail-modality`, `.monthly-details` (quando mensal — incluindo `weekdaysLabel`, `expectedMembers` e `memberMonthlyFee` como já estão) e `<app-team-config-panel />` (o painel de config continua funcionando via `TeamContext` interno).
   - Opcional (apenas se não quebrar specs): na linha `.detail-weekdays` continuar usando `weekdaysLabel()` como está (não alterar formato de datas/labels para evitar quebra de specs).
   - Ajustar mensagem de estado vazio dentro de `.externals-section`? Não é necessário pois a section inteira fica apenas para diária (`@if (!isMonthly())`).

2. **Classe TypeScript (`racha-detail.ts`) — preservar compatibilidade de compilação com `rachas.html` até FUT-65:**
   - **Não remover** os campos públicos existentes `readonly team`, `readonly canEditBall = input<boolean>(false)` e `readonly externalsChanged = output<void>()` (pois `rachas.html` continua passando `[team]` e `[canEditBall]` e `(externalsChanged)` nesta branch paralela até FUT-65).
   - Manter métodos `saveBall`, `addExternal`, `removeExternal` etc. declarados/compilando (usados pelo branch `!isMonthly()` da diária) — não remover lógica da diária nem serviços. Se algum método privado ficar sem uso por ser exclusivo de template (não é o caso pois o branch diário continua usando todos), não remover.

3. **Testes dentro de `racha-detail/` (atualizar/adicionar nos arquivos da pasta):**
   - Ajustar apenas cenários **mensais** em `racha-detail.spec.ts` que esperavam `.ball-section`/`.externals-section` no mensal: agora esses testes devem provar que, com `paymentFrequency: 'mensal'`, o DOM (mesmo com o accordion expandido — clicar no botão `Detalhe do racha` se `expanded` inicia false!) **não** contém `.ball-section`, texto `Quem tá com a bola`, `.externals-section`, form `#external-nickname` nem o botão `Salvar bola`, e **continua** exibindo `Detalhe do racha`, dados do racha, modalidade e `<app-team-config-panel>` quando aplicável.
   - Adicionar/garantir teste explícito para `paymentFrequency: 'diaria'` expandido: **contém** `.ball-section`, label `Escolher quem fica com a bola`, `.externals-section` e form `#external-nickname` funcionando (ex.: adicionar externo continua chamando service/POST `/externals` e emitindo `externalsChanged` na diária — manter o teste legado desse fluxo com team diário!). Se algum teste legado de `saveBall`/`addExternal` usava `team` default mensal (Lote 6 mudou default do form, mas o fixture de teste do `RachaDetail` pode ter `paymentFrequency` explícita `'diaria'` ou `'mensal'` — verificar fixture local e garantir que os testes de interação de bola/externos rodem com `paymentFrequency: 'diaria'` para provar não-regressão da diária).
   - `racha-detail-config.spec.ts`: manter passando (o `<app-team-config-panel />` continua renderizado nos dois modos como antes).

## Fora de escopo

- Editar `rachas.ts`, `rachas.html`, `rachas.css`, specs na raiz de `rachas/` (`rachas.spec.ts`, etc.), `members-table/**`, `external-modal/**`, `team-config/**` (mesmo que queira mudar nada lá — outro agente está lá em FUT-60), `core/**` ou `gateway/**`.
- Remover `canEditBall` input, `externalsChanged` output, chamadas de `setBallHolder`/`addExternal`/`removeExternal` do componente (são usados na diária).
- Mover posição do `<app-racha-detail>` no `rachas.html` (fica para FUT-65).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/rachas/racha-detail/**` (ts, html, css e **somente specs dentro desta pasta**; nada fora)

## Critérios de Aceite verificáveis

- Com `team.paymentFrequency === 'mensal'` e accordion `Detalhe do racha` expandido, o DOM renderiza os dados do racha, modalidade/detalhes mensais e `app-team-config-panel`, mas **não** renderiza `.ball-section` nem `.externals-section` (sem select de bola, sem `Salvar bola`, sem form nem lista de externos dentro do detalhe).
- Componente mantém `input` `canEditBall` e `output` `externalsChanged` e demais métodos compilando sem `any`, para integração posterior em FUT-65.
- Specs de `racha-detail/**` atualizados cobrindo presença de bola/externos no detalhe para diária e ausência no mensal, e `cd app && npm run test:run` e `cd app && npm run build` passam.
- **Racha diária mantém o comportamento atual**: com `paymentFrequency === 'diaria'`, `Detalhe do racha` continua exibindo e permitindo usar integralmente a seção `Quem tá com a bola` e a seção `Pessoas sem conta no app` (cadastro, convite e remoção de externos) exatamente como antes.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/features/rachas/racha-detail/*.spec.ts' --watch=false` (ou script vitest equivalente).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`.
- Nota sobre worktrees paralelas: sua worktree parte de `main` antes de FUT-60 mergear. Se no seu branch `npm run test:run` passar tudo, ótimo. Se algo fora de `racha-detail/**` falhar por alteração prévia já mergeada na base `main` de FUT-60 (improvável, pois FUT-60 mergeia depois), NÃO edite o arquivo fora da pasta: registre o nome do spec e o erro exato no handoff.

## Regras de execução e handoff

1. Ler `app/AGENTS.md` antes de editar: template `@if`/`@for`, sem `any`, sem `ngModel`, botões `type="button"` quando não submit.
2. Editar SOMENTE arquivos dentro de `app/src/app/features/rachas/racha-detail/**`. Qualquer necessidade fora dela → parar e reportar bloqueio.
3. Sem `git push`, merge ou commit em `main`. Cuidado com symlink `node_modules`. Deixar alterações na worktree.
4. No final, rode UMA vez o aceite completo e reporte resultado real (nunca invente teste passando).
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
