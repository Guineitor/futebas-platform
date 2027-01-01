# FUT-60 — `TeamConfigPanel`: edição de `scheduleSlots` (dias + horários por dia) no mensal

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-60-config-slots --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`) e `app/node_modules` disponível.
> **Pré-condição obrigatória:** **FUT-58** e **FUT-53** (contrato OpenAPI `scheduleSlots` no PATCH — para referência, já que testes Angular usam `HttpTestingController`) mergeadas na `main` local. Pode rodar em paralelo com FUT-59 (pasta diferente) e demais issues da Wave 2.

Implemente SOMENTE a issue FUT-60 abaixo.

Leia apenas (PROIBIDO ler `BACKLOG.md` inteiro ou varrer o repo): `app/AGENTS.md`, `app/src/app/features/rachas/team-config/team-config.ts`, `team-config.html`, `team-config.css` e `team-config.spec.ts` (e `racha-detail-config.spec.ts` **somente leitura** para saber o que já existe — não editá-lo fora do permitido), `app/src/app/core/team/team.model.ts` (somente tipos, **não editar**) e `app/src/app/core/team/team-context.ts` (somente tipos/leitura, **não editar**).

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-60`
- Título: Edição de `scheduleSlots` (pares dia + horário) no modal Configurar do racha mensal
- História: Como presidente de um racha mensal, quero corrigir os horários individuais dos dias da semana depois de criado o racha, para manter a agenda de reservas fiel à quadra sem recriar o grupo.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto: `TeamConfigPanel` (`team-config/`) abre modal de edição com campos por role (presidente edita agenda/`weekdays`/`rentAmount` etc.; tesoureira só `memberMonthlyFeeCents` e `applyToCurrentMonth`) e chama `TeamApiService.updateTeamConfig` (`PATCH`). No Lote 7 o PATCH aceita `scheduleSlots` (`ScheduleSlot[]`) e sincroniza `weekdays`/`weekday`/`start_time` no backend; sem enviar `scheduleSlots` coerente, editar dias/horários na configuração perderia horários individuais. **Não alterar o fluxo de virada de tipo (`switch-frequency`)** — decisão fechada do Lote 6.

## Escopo (implemente exatamente isto)

1. **Modelo de edição (`EditConfigModel` em `team-config.ts`):**
   - Adicionar `scheduleSlots: ScheduleSlot[]` (importar `type { ScheduleSlot }` de `../../../../core/team/team.model` — verificar profundidade relativa real usada nos imports de `../create-racha-form`, que sobe 3 níveis: ajustar corretamente de `team-config/` para `core/team`, ou reutilizar o caminho relativo de `team.model` já importado no arquivo acrescentando `ScheduleSlot` ao import existente).
   - Não adicionar a `SwitchConfigModel` nem mexer no formulário/`switch-frequency` (preservar regras fechadas de derivação do Lote 6).
   - Ao abrir o modal de edição (onde hoje `weekdays` do model de edição é inicializado a partir de `activeTeam()`): inicializar `scheduleSlots` a partir de `activeTeam()?.scheduleSlots` se for array não-vazio; caso contrário, derivar de `activeTeam()?.weekdays` (se vazio, `[activeTeam()?.weekday]` quando não-vazio) com `startTime = activeTeam()?.startTime ?? '20:00'` (e se lista resultante vazia, 1 linha `{ weekday: '', startTime: <startTime do time ou '20:00'> }` para exibir estado inicial editável). Garantir que o signal/model local de edição reflita slots frescos toda vez que o modal abre (evitar estado velho ao trocar de racha).

2. **UI do editor de pares no bloco de edição do mensal (`team-config.html`):**
   - Exibir somente quando o modal de **edição** estiver aberto, `activeTeam()?.paymentFrequency === 'mensal'` e role do usuário no racha ativo for `'presidente'` (exatamente a condição que hoje exibe os checkboxes `weekdays` — seguir a mesma flag/computed de role já existente no componente, substituindo os checkboxes `weekdays` do modo edição mensal pelos pares `dia + horário`).
   - Título/legenda do grupo: **`Dias da semana do racha`** (`<fieldset><legend>Dias da semana do racha</legend>`).
   - Cada linha: `<label for="cfg-slot-weekday-{{$index}}">` + `<select>` (`id` correspondente, `<option value="">Selecione</option>` + 7 dias canônicos com labels amigáveis, binding manual `[value]` + `(change)` chamando método com leitura tipada de `event.target`, sem `ngModel`, sem `name` em `[formField]` — aqui sem `formField` nos controles da lista) e `<label>` + `<input type="time">` (`HH:MM`), e botão remover ícone `LucideX` com `title` e `aria-label` `"Remover dia <n>"` (desabilitado quando houver só 1 linha), touch target ≥44px.
   - Botão `Adicionar dia da semana` com `LucidePlus` (`type="button"`), desabilitado com 7 linhas.
   - Validação local com função pura na própria `team-config/` (não importar de `create-racha-form` para não acoplar pastas): 1..7 linhas, `weekday` canônico não-vazio, sem `weekday` repetido, `startTime` casando `HH:MM`. Exibir `<p class="field-error">` (mensagem curta PT-BR) quando houver erro e usuário tentar salvar (ou após interação) e **bloquear** o envio do `updateTeamConfig` se inválido.

3. **Payload do PATCH de edição (`updateTeamConfig`):**
   - Ao salvar edição de racha **mensal** por **presidente**: incluir `scheduleSlots` (array normalizado `{ weekday, startTime }` na ordem das linhas) **e** manter sincronizados `weekdays` (lista dos weekdays canônicos na ordem), `weekday` (`slots[0].weekday`) e `startTime` (`slots[0].startTime`) no objeto enviado ao `updateTeamConfig`, junto dos demais campos que o PATCH atual já envia (não remover campos que o painel hoje envia). Se o PATCH atual já envia `weekdays`, substituir o valor pelo derivado dos slots; se também envia `startTime`/`weekday` ou não envia, garantir que envie os valores sincronizados — atenção: incluir `weekday`/`startTime` no body **somente se** `UpdateTeamConfigRequest` os aceitar sem erro de compilação TS; verificar em `team.model.ts` (leitura) quais campos existem em `UpdateTeamConfigRequest`: `weekdays` existe; se `weekday`/`startTime` não existirem no tipo TS, usar spread tipado local `const body: UpdateTeamConfigRequest & { weekday: string; startTime: string }` (tipo composto explícito, **sem `any` e sem cast `as any`** — ou objeto passado a variável tipada com a interseção aceita pelo parâmetro do método se `updateTeamConfig` aceita `UpdateTeamConfigRequest`, objeto variável com campos extras é estruturalmente compatível em TS quando não houver excess property check direto no literal). Preferir montar variável intermediária tipada `const body: UpdateTeamConfigRequest = { ...camposAtuais, scheduleSlots: slots, weekdays: wdays }` e só incluir `weekday`/`startTime` se constarem no tipo.
   - Para **tesoureira** (modal não mostra editor de agenda) e para racha **diária**: enviar exatamente o payload que o painel já envia hoje (não incluir `scheduleSlots` nem alterar `weekdays` da diária).
   - Sucesso do PATCH: manter fechamento do modal e emissão de `changed` exatamente como hoje (para `RachaDetail`/`TeamContext` recarregarem).

4. **Testes em `team-config.spec.ts` (pasta permitida — ajustar só testes do mensal admin):**
   - Abrir configuração como `presidente` em racha mensal que tem `scheduleSlots` terça 10:00 / quinta 22:00 → inputs exibem os horários corretos; trocar horário de quinta para 21:30 e salvar dispara `PATCH` com `scheduleSlots` atualizado, `weekdays: ['terça-feira','quinta-feira']` e os demais campos esperados. Se racha mensal só tiver `weekdays` legado (sem `scheduleSlots`), fallback usa `startTime` do racha e envia slots válidos.
   - Impedir salvar com dias repetidos ou horário inválido (não emite PATCH e mostra erro).
   - Modal da tesoureira não mostra `Dias da semana do racha` e seu PATCH continua enviando apenas os campos permitidos atuais. Diária continua com UI/payload de hoje.

## Fora de escopo

- Editar `create-racha-form/**`, `core/team/**`, `rachas.ts/html`, `racha-detail/**` (incluindo `racha-detail-config.spec.ts` — se algum spec fora da pasta quebrar por assert antigo de checkboxes no mensal, **não editá-lo**: pare e reporte na seção de handoff para ajuste na integração FUT-65/Tech Lead — mas como FUT-64 mexe em `racha-detail`, priorize deixar seletores/estrutura clara e liste qualquer spec externo afetado no handoff), `switch-frequency`, `gateway/**`.
- Mudar regras de derivação de tipo ou valores financeiros.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/rachas/team-config/**` (ts, html, css e specs desta pasta; nada fora)

## Critérios de Aceite verificáveis

- Presidente editando racha mensal vê `Dias da semana do racha` preenchido com os pares `scheduleSlots` atuais (ou fallback de `weekdays` + `startTime`) e pode adicionar/remover/editar pares dia+horário (1–7, sem dia repetido) salvando via PATCH com `scheduleSlots` e `weekdays` coerentes.
- Valores inválidos (dia repetido/vazio, horário vazio) bloqueiam o PATCH e mostram mensagem de erro clara; tesoureira não vê o editor de agenda e mantém payload restrito atual; racha `lockedAt` mantém regra atual de botão/modal de edição.
- Controles com labels associadas e touch targets ≥44px, sem `any`/`ngModel`/NG8022; `cd app && npm run test:run` e `cd app && npm run build` passam (ou bloqueio de spec fora da pasta reportado explicitamente com nome do arquivo).
- **Racha diária mantém o comportamento atual**: painel de configuração de racha diária mantém campos, labels, validações e corpo de PATCH exatamente como antes (sem `scheduleSlots`).

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/features/rachas/team-config/*.spec.ts' --watch=false` (e rodar também `team-config` + verificar compilação com `npm run build`).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`. Se `npm run test:run` falhar exclusivamente em spec **fora** de `team-config/**` que exige editar arquivo proibido, reportar como bloqueio não-verificado/parcial com o nome exato do spec (não editar o arquivo proibido e nunca esconder falha).

## Regras de execução e handoff

1. Ler `app/AGENTS.md` antes de editar: zoneless, Signal Forms com regra NG8022, sem `ngModel`/`any`/emoji, Lucide literal importado em `imports`.
2. Se precisar de alteração fora de `team-config/**`, NÃO altere: pare e registre bloqueio. Não editar `app/AGENTS.md`.
3. Sem `git push`, merge ou commit em `main`. Cuidado com symlink de `node_modules`. Deixar alterações na worktree.
4. Rode testes focados durante o trabalho e UMA vez o aceite completo no final; informe resultado real (nunca invente teste passando).
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
