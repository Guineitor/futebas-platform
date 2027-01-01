# FUT-58 — Tipos `ScheduleSlot` e `scheduleSlots` em `core/team` (Angular)

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-58-team-slots-types --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high` (ou `low` apenas se for só tipos — manter `high` por simplicidade). Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`). Crie symlink `app/node_modules` para o `node_modules` do repo principal na worktree (ou rode `npm ci`) antes de testar.
> Pode rodar em paralelo na mesma base com: **FUT-53** (`go-developer` em `gateway/`). Nenhuma pré-condição de merge — `scheduleSlots` em TS é opcional e retrocompatível.

Implemente SOMENTE a issue FUT-58 abaixo.

Leia apenas (PROIBIDO ler `docs/mvp/BACKLOG.md` ou varrer o repo): `app/AGENTS.md` e `app/src/app/core/team/team.model.ts`, `app/src/app/core/team/team-api.service.ts` e o spec de `team-api` existente na mesma pasta (localizar com Glob `app/src/app/core/team/*.spec.ts` e ler apenas o spec do `TeamApiService`).

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-58`
- Título: Tipos opcionais `ScheduleSlot` e `scheduleSlots` nos modelos `Team`, `CreateTeamRequest` e `UpdateTeamConfigRequest`
- História: Como desenvolvedora das telas de racha mensal, quero tipos centralizados para os pares dia e horário em `core/team`, para enviar e ler horários próprios por dia sem duplicar interfaces nem quebrar literais existentes.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto: `core/team/team.model.ts` já concentra `Team`, `CreateTeamRequest`, `UpdateTeamConfigRequest` e usa campos novos opcionais (convenção de FUT-38) para que literais legados de `Team` em specs continuem compilando. `TeamApiService` já faz POST/PATCH repassando o body tipado com Bearer via `headers()`.

## Escopo (implemente exatamente isto)

1. Em `app/src/app/core/team/team.model.ts`:
   - Exportar interface `ScheduleSlot` com exatamente dois campos obrigatórios:
     ```ts
     export interface ScheduleSlot {
       weekday: string;
       startTime: string;
     }
     ```
   - Adicionar propriedade **opcional** `scheduleSlots?: ScheduleSlot[]` em:
     - `Team`
     - `CreateTeamRequest`
     - `UpdateTeamConfigRequest` (nome exato do schema usado pelo `updateTeamConfig` — confirmar em `team.model.ts`)
   - Não remover, renomear nem tornar obrigatório nenhum campo existente (`weekday`, `weekdays`, `startTime`, etc. permanecem como estão). Nenhum campo adicionado a `SwitchFrequencyRequest` (fora de escopo).
2. Verificar `team-api.service.ts` (somente leitura — **não editar**): `createTeam` e `updateTeamConfig` já enviam o objeto recebido como body; não duplicar métodos nem criar novos endpoints.
3. Em spec dentro de `app/src/app/core/team/` (arquivo spec novo `team-schedule-slots.spec.ts` ou acréscimo ao spec existente de `TeamApiService` — preferir **arquivo novo** `team-schedule-slots.spec.ts` para não conflitar com ninguém e não tocar specs legados):
   - Teste com `HttpTestingController` (`provideHttpClient()` + `provideHttpClientTesting()`, ou `provideHttpClientTesting` conforme padrão dos specs da pasta): chamar `createTeam` com `CreateTeamRequest` contendo `scheduleSlots: [{ weekday: 'terça-feira', startTime: '10:00' }, { weekday: 'quinta-feira', startTime: '22:00' }]` e verificar que `req.request.body.scheduleSlots` é enviado exatamente assim; chamar `updateTeamConfig` com `scheduleSlots` e verificar PATCH em `/api/teams/{id}` com o body exato.
   - Teste de tipos/compilação: atribuir literal legado de `Team` sem `scheduleSlots` a uma variável tipada `Team` continua válido; mock de resposta HTTP `flush({ ...teamSemSlots, scheduleSlots: [...] })` desserializa tipado.
   - Chamar `afterEach(() => httpMock.verify())` e usar `inject()` no setup do TestBed conforme padrão Angular 22 do projeto.

## Fora de escopo

- Editar `team-api.service.ts`, `team-context.ts`, `team.model.ts` além do campo opcional acima, componentes de `features/**`, `gateway/**` ou dependências em `package.json`.
- Tornar `scheduleSlots` obrigatório ou criar validador no service HTTP.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/core/team/team.model.ts` (somente adição de `ScheduleSlot` e `scheduleSlots?`)
- `app/src/app/core/team/team-schedule-slots.spec.ts` (novo arquivo — nada mais em `core/team` precisa ser editado)

## Critérios de Aceite verificáveis

- `ScheduleSlot` exportado com `weekday: string` e `startTime: string`; `scheduleSlots?: ScheduleSlot[]` opcional presente em `Team`, `CreateTeamRequest` e `UpdateTeamConfigRequest`; literais legados sem `scheduleSlots` compilam sem alteração.
- Testes com `HttpTestingController` provam que `createTeam` e `updateTeamConfig` enviam `scheduleSlots` intacto no JSON com header Bearer do serviço existente.
- Nenhum `any` usado; `cd app && npm run test:run` e `cd app && npm run build` passam (Node 22 via `nvm use`).
- **Racha diária mantém o comportamento atual**: nenhum campo obrigatório novo é exigido no payload da diária e nenhum método de `TeamApiService` muda de comportamento quando `scheduleSlots` está ausente.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/core/team/*.spec.ts' --watch=false` (ou script vitest equivalente de `app/package.json` — conferir scripts em `package.json` só leitura se necessário).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`.

## Regras de execução e handoff

1. Se precisar editar `team-api.service.ts` ou qualquer arquivo fora de `Arquivos permitidos`, NÃO altere: pare, registre bloqueio e sugira issue separada.
2. Seguir `app/AGENTS.md`: zoneless, OnPush implícito, sem `any`, sem `ngModel`, sem `provideRouter`.
3. Sem `git push`, merge ou commit em `main`. Cuidado com symlink de `node_modules` (`git add` nunca incluir `node_modules`). Deixar alterações na worktree.
4. No final, rode UMA vez o aceite completo e informe resultado real em 1 linha. Nunca invente teste passando.
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
