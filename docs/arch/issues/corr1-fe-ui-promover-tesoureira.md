# Issue CORR1-FE-ROLE — UI para presidente gerenciar papel de membros (promover tesoureira) e baixa por presidente na Home Racha

- **ID:** `CORR1-FE-ROLE` (executa parte FE de `P1-01` e alinha `canSettleMonthly` à decisão PO)
- **Status:** Concluída (mergeada na `main` em 2026-12-31)
- **Severidade:** P1
- **Agente responsável:** `frontend-angular`
- **Origem:** `docs/arch/issues/p1-01-sem-ui-promover-tesoureira.md` (reproduzido em E2E real) + decisão PO de 2026-12-30: backend `fees`/`ledger` passa a aceitar `presidente` OU `tesoureira`, e `UpdateRole` rejeita rebaixar o último presidente com `409 LAST_PRESIDENT_REQUIRED`.

## História
Como presidente do racha, quero definir um membro como tesoureira (ou rebaixar para membro) pela tela, sem precisar chamar API manualmente, e também conseguir dar baixa de mensalidade quando necessário.

## Escopo
1. Na lista de membros da Home Racha (`app/src/app/features/rachas/rachas.html`, perto de `.role-badge` em `ul.members-list li`), quando `teamContext.activeRole() === 'presidente'` (ou computed equivalente já usado no componente), exibir um controle de papel por linha de membro:
   - Usar `<select>` nativo com classe estável `.member-role-select`, label/`aria-label` acessível contendo `"Papel"` (ex.: `[attr.aria-label]="'Papel de ' + member.name"`), sem `ngModel`/`FormsModule`. Opções `presidente`, `tesoureira`, `membro` com labels legíveis (`roleLabel(...)` existente). Não precisa usar Signal Forms pois é seletor de ação direta por linha (não formulário de edição); usar binding `[value]`/`[selected]` e handler tipado `(change)="onRoleChange(member, $event)"` lendo `(event.target as HTMLSelectElement).value` dentro do TS (sem `$any` no template). Touch target >=44px, sem scroll horizontal em 375px.
   - Para o próprio presidente logado (ou o único presidente), pode exibir o seletor ou badge — mas se rebaixamento for tentado e backend responder `409`/`LAST_PRESIDENT_REQUIRED`, exibir mensagem de erro amigável (ex.: `"Não é possível rebaixar o último presidente do racha. Promova outro membro primeiro."`) sem deixar a UI inconsistente.
2. Chamar `TeamApiService.updateMemberRole(teamId, member.userId, role)` (já existe em `app/src/app/core/team/team-api.service.ts:52`, não recriar serviço; `Role` type existente). Enquanto a requisição estiver em andamento, desabilitar apenas o seletor daquela linha (signal imutável, ex.: `updatingRoleUserId = signal<string | null>(null)`). Em sucesso: atualizar estado local imutavelmente (ou recarregar via recurso/método já usado pela lista para refletir novo papel) e garantir que badges de papel e permissões derivadas (`isTreasurer`/member list) reflitam o novo papel sem reload de página; mensagem de sucesso existente ou feedback visível. Em erro (400/403/404/409/rede): reverter/selecionar o valor real do membro e exibir erro visível acessível (`role="alert"`).
3. **Alinhar `canSettleMonthly`** em `rachas.ts` (e qualquer computed de exibição de `button.settle-monthly-btn` que hoje exige só `tesoureira`) para permitir **`presidente` OU `tesoureira`**, já que o backend passa a aceitar ambos. Manter `pay-task-btn` para pres/tes como está.
4. Não alterar layout das sections colapsáveis, bola, externos ou pagamento por tarefa (exceto o mínimo necessário se classes compartilhadas).

## Fora de escopo
- Qualquer pasta fora de `rachas.ts/.html/.css` e specs listados abaixo (não tocar em `caixa/**`, `racha-detail/**`, `task-payment/**`, `gateway/**`, `scripts/**`).
- Regras novas de backend, transferência complexa de presidência em 2 etapas (apenas mensagem de erro quando 409).

## Arquivos permitidos (pode criar/editar SOMENTE estes)
- `app/src/app/features/rachas/rachas.ts`
- `app/src/app/features/rachas/rachas.html`
- `app/src/app/features/rachas/rachas.css`
- `app/src/app/features/rachas/rachas.spec.ts` (ou criar `app/src/app/features/rachas/rachas-role-management.spec.ts` novo)
- `app/src/app/features/rachas/rachas-app.spec.ts` / `rachas-settle-lock.spec.ts` / `rachas-externals-integration.spec.ts` / `rachas-task-payment.spec.ts` (**apenas** se algum teste existente quebrar por causa do novo controle ou de `canSettleMonthly` permitir presidente — ajustar a expectativa para a nova regra aprovada sem enfraquecer outras verificações)

## Critérios de Aceite
1. `presidente` vê `.member-role-select` nas linhas de membros com opção `tesoureira`; `tesoureira` e `membro` logados NÃO veem `.member-role-select`.
2. Ao trocar papel de um membro para `tesoureira`, dispara `PATCH /api/teams/{teamId}/members/{userId}/role` com body `{"role":"tesoureira"}` (verificado com `HttpTestingController`), e após responder 200 + atualização da lista o papel aparece atualizado sem reload manual. Teste 409/403 exibe `role="alert"` e mantém papel antigo.
3. `button.settle-monthly-btn` aparece para `presidente` e `tesoureira` (quando condições de pendência existentes se aplicam) e não aparece para `membro`. Specs atualizados/adicionados cobrindo isso.
4. `cd app && npm run test:run` e `cd app && npm run build` passam reais; regras de `app/AGENTS.md` respeitadas (Angular 22 zoneless, Signals imutáveis, sem `any`/`$any`/`ngModel`).

## Prompt para o agente
```text
Implemente SOMENTE a issue CORR1-FE-ROLE descrita em docs/arch/issues/corr1-fe-ui-promover-tesoureira.md (leia este arquivo primeiro e leia também app/AGENTS.md e README.md do app conforme manda app/AGENTS.md).
Leia apenas: issue, app/AGENTS.md, app/package.json e os arquivos em "Arquivos permitidos" + app/src/app/core/team/team-api.service.ts (leitura para assinatura de updateMemberRole) e models de member/team já importados por rachas.ts (leitura). Não varra o repo.

Agente/papel: frontend-angular (Angular 22.3 zoneless, OnPush default, Signals, sem zone.js, sem ngModel/FormsModule, sem any/$any).
Contexto: backend PATCH /api/teams/{teamId}/members/{userId}/role existe e funciona (só presidente altera; 200 devolve membro atualizado; após outra branch deste lote backend passará a rejeitar rebaixar último presidente com 409 code LAST_PRESIDENT_REQUIRED — trate 409/last_president code na UI). Também trate canSettleMonthly em rachas.ts aceitando presidente ou tesoureira (antes só tesoureira). Backend já aceitará pres/tes na baixa (feito em paralelo).
Detalhes obrigatórios:
- Controle na lista de membros de rachas.html junto ao .role-badge, visível só quando activeRole()==='presidente'. Classe estável .member-role-select e <select> com aria-label contendo "Papel", opções presidentes/tesoureira/membro com values exatos 'presidente'|'tesoureira'|'membro'.
- Chame TeamApiService.updateMemberRole (injete TeamApiService se ainda não estiver injetado). Estado de loading por userId via signal privado e imutável; sem mutar array de members in-place. Recarregue members pelo mecanismo já usado no componente ou atualize signal local de forma imutável para que .role-badge e permissões atualizem.
- Para evitar divergência de <select> após 409/erro, trate seleção de forma controlada (ex.: [value]="member.role" após mudança de estado e novo ciclo de render, ou resetar select.value = member.role no elemento no erro) e mostre mensagem role="alert". Teste no spec tanto fluxo 200 quanto 409/403.
- Não use [formField] nem name manual em select. Ícones Lucide só se já importados (evite adicionar ícone novo se não preciso).

Arquivos permitidos: exatamente os listados na seção Arquivos permitidos da issue. Se precisar tocar outro arquivo, NÃO edite e reporte bloqueio no final.
Execução de testes:
- Use Node 22 (se necessário `nvm use` ou PATH já com node 22 — node -v atual é v22). Não rode npm install (node_modules já existe; na worktree há symlink app/node_modules).
- Comandos focados: cd app && npx ng test --include='src/app/features/rachas/**/*.spec.ts' --watch=false (verifique flag real do builder @angular/build:unit-test; se --include falhar, use npm run test:run). No fim rode UMA vez: cd app && npm run test:run && npm run build e informe resultado real (nº de specs passados/falhados, exit code).
- PROIBIDO git commit/push/merge, editar gateway/, scripts/, Cronograma-Futebas-14-dias.md ou criar outros componentes. Deixe mudanças não commitadas na worktree. Responda ao final com arquivos alterados, decisões e resultado real dos testes/build.
```
