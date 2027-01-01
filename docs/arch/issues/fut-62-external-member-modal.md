# FUT-62 — Modal isolado de cadastro de membro externo (`ExternalMemberModal`) + service próprio

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-62-external-modal --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`) e `app/node_modules` disponível (symlink ou `npm ci`).
> **Pré-condição obrigatória:** nenhuma de merge para codar (usa endpoint `POST /api/teams/{teamId}/externals` **já existente** desde FUT-25; contrato conhecido abaixo). Pode rodar em paralelo com todas as issues da Wave 1 e Wave 2. Integração na Home Racha será feita por **FUT-65**.

Implemente SOMENTE a issue FUT-62 abaixo.

Leia apenas (PROIBIDO ler `docs/mvp/BACKLOG.md`, cronogramas ou varrer o repo): `app/AGENTS.md`, `app/src/app/features/rachas/racha-detail/racha-detail-api.service.ts` (apenas referência de URL/headers do POST `/externals` — **proibido editar**), `app/src/app/features/rachas/racha-detail/racha-detail.model.ts` (tipo `ExternalParticipant` — **não editar**), e `app/src/app/features/rachas/task-payment/task-payment-modal.ts` (referência do padrão de modal acessível do repo: foco, Esc, trap Tab simples, restoreFocus, role=dialog — **não editar**).

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-62`
- Título: Modal autocontido `ExternalMemberModal` para cadastrar pessoa sem conta reutilizando `POST /externals`
- História: Como integrante do racha mensal, quero abrir um modal a partir de um botão acima da lista de membros para cadastrar alguém sem conta no app, para mantê-la visível na tabela de mensalistas sem poluir os detalhes do racha.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto: O cadastro de externo hoje é um form inline dentro de `Detalhe do racha`. O backend já tem `POST /api/teams/{teamId}/externals` com body `{ nickname }` (2–80 chars) retornando `ExternalParticipant` e permitido a membro do racha. Para não disputar arquivos com FUT-64 (`racha-detail/**`), este componente terá **service HTTP próprio na sua pasta**. A lista de externos na tabela será montada na integração FUT-65.

## Escopo (implemente exatamente isto)

1. **Service isolado (`external-member-api.service.ts` na pasta):**
   - Classe `ExternalMemberApiService` com decorator `@Service()` (de `@angular/core`, conforme convenção do projeto — mesmo padrão de `PaymentTasksApiService`/`RachaDetailApiService`), `inject(HttpClient)` e leitura de token via `AuthService` (`inject(AuthService)` e `auth.getAccessToken()` em `headers(): Record<string,string>`, adicionando `Authorization: Bearer <token>` quando houver — igual aos services vizinhos).
   - Interface local exportada (ou reutilizar tipo mínimo local, **sem** importar `racha-detail.model` se preferir desacoplar — import type de leitura é permitido, mas definir interface local mínima evita acoplamento):
     ```ts
     export interface ExternalMemberItem {
       id: string;
       nickname: string;
       active?: boolean;
     }
     ```
     (Tipo de retorno real do backend tem esses campos e pode conter outros aditivos — desserializar sem strip.)
   - Método `addExternal(teamId: string, nickname: string): Observable<ExternalMemberItem>` → `this.http.post<ExternalMemberItem>(`/api/teams/${teamId}/externals`, { nickname: nickname.trim() }, { headers: this.headers() })`.

2. **Componente (`external-member-modal.ts`, selector `app-external-member-modal`):**
   - Arquivos `external-member-modal.ts`, `.html`, `.css` na pasta `external-member-modal/`, sem `standalone: true` explícito, OnPush implícito.
   - Inputs/outputs:
     - `open = input<boolean>(false);`
     - `teamId = input.required<string>();` (ou `input<string>('')` — usar `input<string>('')` para permitir binding fácil e guardar `if (!this.teamId())` no submit; escolher `input.required<string>()` igual ao `TaskPaymentModal` pois FUT-65 já tem `activeTeamId`, mas para testes do pai usar default `''` simplifica — **usar `input<string>('')`**).
     - `closed = output<void>();`
     - `saved = output<ExternalMemberItem>();` (emite o externo retornado pelo POST; **não auto-fecha** — convenção do `TaskPaymentModal`: pai recebe `saved`, fecha modal setando `open=false` e recarrega lista).
   - Form com Signal Forms (`signal<{ nickname: string }>({ nickname: '' })` + `form(model, schema)` + `FormField` em `imports`), validação `validate(path.nickname, ...)`: valor `value().trim()` com comprimento entre 2 e 80 caracteres (`len < 2 || len > 80` → erro `{ kind: 'nicknameLength', message: 'Informe um nome ou apelido de 2 a 80 caracteres.' }`). Input HTML com `[formField]="form.nickname"` e **sem** `name`/`maxlength` manual (regra NG8022); `<label for="external-member-nickname">Nome ou apelido da pessoa sem conta</label>` e `<input id="external-member-nickname" type="text" [formField]="form.nickname" />`. Erro de campo exibido quando `form.nickname().touched() && form.nickname().invalid()`.
   - Botões: `type="submit"` label `Adicionar pessoa sem conta` (ou `Adicionar externo` — usar `Adicionar membro externo` como label principal do botão submit para coerência com o botão que abre) com `[disabled]="submitting()"` e botão secundário `type="button"` `Cancelar` (ou fechar `X` com `LucideX`, `aria-label="Fechar modal"`) que chama `close()` se `!submitting()`.
   - Submit via `submit(this.form, { action: async (field) => ... })` (padrão do repo):
     - Se `submitting()` retornar; se `!teamId()` exibir erro e abortar.
     - `nickname = field().value().trim()`; setar `submitting.set(true)`, `errorMessage.set('')`; `await firstValueFrom(this.api.addExternal(this.teamId(), nickname))` → emitir `saved(item)` (pai fecha e recarrega). Em caso de erro HTTP extrair `err.error.error.message` quando string (padrão `apiErrorMessage` do `task-payment-modal.ts`) com fallback `'Não foi possível cadastrar a pessoa sem conta. Tente novamente.'` e manter modal aberto com `<p role="alert">`. Em `finally` `submitting.set(false)`.
   - Acessibilidade e foco (espelhar padrão de `task-payment-modal.ts` sem copiar bugs):
     - Quando `open()` renderiza backdrop + `<section #panel class="external-modal-panel" role="dialog" aria-modal="true" aria-labelledby="external-modal-title">` com `<h2 id="external-modal-title">Adicionar membro externo</h2>`.
     - Implementar `AfterViewChecked` (ou `effect` após render) gerenciando transição aberto/fechado (`dialogActive` flag): ao abrir capturar `document.activeElement` como trigger, focar botão fechar ou input `#external-member-nickname`; ao fechar ou destruir componente aberto, restaurar foco ao trigger se ainda estiver no `document`.
     - Host listeners: `'(document:keydown.escape)': 'onEscape()'` (chama `close()` apenas se `open() && !submitting()`) e `'(document:keydown)'` para trap simples de Tab dentro do painel (mesma lógica de `focusables()` do `TaskPaymentModal` — pode copiar os métodos privados adaptando seletores). Backdrop click (no `<div class="backdrop" (click)="onBackdropClick($event)">` fechando quando `event.target === event.currentTarget`) chama `close()` quando `!submitting()`.
     - Ao fechar/limpar (ou quando `open()` passa de false para true em nova abertura), resetar `model` para `{ nickname: '' }` e `errorMessage` para `''` — usar `linkedSignal`/`effect` com `untracked` ou reset dentro de `close()` + ao transicionar para aberto para abrir sempre limpo.

3. **CSS minimalista (`external-member-modal.css`):**
   - Backdrop fixo (`position: fixed; inset: 0; background: rgba(15,23,42,0.4); z-index: 70; display: flex; align-items: center; justify-content: center; padding: 1rem;`), painel central limpo sem bordas duras (`background: #fff; border-radius: 14px; padding: 1.25rem; width: min(100%, 420px); box-shadow: 0 16px 40px rgba(15,23,42,0.2);`), labels legíveis, input com `min-height: 44px`, botões com `min-height: 44px`, `:focus-visible` visível, `.field-error` em cor vermelha discreta e layout sem overflow horizontal em 375px.

4. **Testes (`external-member-modal.spec.ts` na pasta com `HttpTestingController` + `provideHttpClient`/`provideHttpClientTesting` e mock de `AuthService.getAccessToken` ou retorno null conforme setup real do `AuthService` — usar `provideHttpClientTesting` e deixar interceptor não aplicado em TestBed unitário padrão do projeto):**
   - Fechado (`open=false`) não renderiza `role="dialog"`; abrir (`open=true`) renderiza dialog com título `Adicionar membro externo` e input rotulado.
   - Nickname com 1 caractere ou >80 não dispara POST, exibe mensagem de validação após submit e mantém dialog aberto.
   - Nickname válido `'Bia Silva'` dispara `POST /api/teams/team-1/externals` com body `{ nickname: 'Bia Silva' }` (testar trim com `' Bia Silva '`), e ao `flush` do item `req.flush({ id: 'e1', nickname: 'Bia Silva', active: true })` emite `saved` com `{ id: 'e1', ... }`, `submitting` volta a false e **não** emite `closed` automaticamente (pai controla fechamento).
   - Erro `400`/`422` do backend (`req.flush({ error: { code: 'VALIDATION_ERROR', message: 'Nome já cadastrado' } }, { status: 422, statusText: 'Unprocessable Entity' })`) exibe mensagem do backend em `[role="alert"]` e mantém modal aberto.
   - Clicar `Cancelar`/fechar ou Esc emite `closed` (e não emite quando `submitting` ainda true — testar Esc durante request pendente não fecha).
   - `httpMock.verify()` em `afterEach` garantindo nenhuma requisição pendente.

## Fora de escopo

- Editar `racha-detail/**` (incluindo `RachaDetailApiService`), `rachas.ts/html/css`, `core/**`, `gateway/**` ou `package.json`.
- Adicionar telefone, e-mail, mensalidade ou função/role customizada no cadastro do externo (contrato é só `nickname`).
- Cadastrar direto na tabela sem abrir modal.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/rachas/external-modal/**` (criar `external-member-modal.ts`, `.html`, `.css`, `external-member-api.service.ts`, `external-member-modal.spec.ts` — nada fora desta pasta)

## Critérios de Aceite verificáveis

- Modal autocontido abre via `open` e exibe título `Adicionar membro externo` e único campo obrigatório de nome/apelido (2–80 caracteres, trim, Signal Forms com label associada e sem `name` manual em `[formField]`).
- Submit válido faz `POST /api/teams/{teamId}/externals` com `{ nickname }` usando Bearer do `AuthService` existente, emite `saved` com o objeto retornado e não auto-fecha; submit inválido bloqueia POST e exibe erro; falha HTTP exibe mensagem em `role="alert"` mantendo o modal aberto.
- Fecha por botão Cancelar/fechar, backdrop e Esc apenas quando não estiver salvando (`submitting`), emite `closed`, tem `role="dialog"`/`aria-modal="true"`/`aria-labelledby`, foco inicial e restauração de foco, touch targets ≥44px.
- Specs com `HttpTestingController` cobrem abertura, validação sem POST, sucesso, erro HTTP e Esc bloqueado durante submit; `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`/`ngModel`/NG8022.
- **Racha diária mantém o comportamento atual**: componente e service novos não alteram nenhum arquivo existente; o form inline de `Detalhe do racha` usado pela diária permanece intocado.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/features/rachas/external-modal/*.spec.ts' --watch=false` (ou script vitest equivalente).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`.

## Regras de execução e handoff

1. Ler `app/AGENTS.md` antes de editar. Regras NG8022, sem `any`/`ngModel`/`standalone: true` manual, Lucide literal se usar ícone, `type="button"` em botões não-submit.
2. Não editar nenhum arquivo fora de `external-modal/**` (especialmente nada em `racha-detail/**` — por isso o service é próprio). Se necessário, pare e reporte.
3. Sem `git push`, merge ou commit em `main`. Cuidado com symlink `node_modules`. Deixar alterações na worktree.
4. No final, rode UMA vez o aceite completo e informe resultado real. Nunca invente teste passando.
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
