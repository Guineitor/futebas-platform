# Issue P3-04 — Erro de validação de `paymentDueDay` aparece sem `.touched()` no formulário de criar racha

> **Formato:** issue individual de bug/melhoria de severidade P3 criada a partir de achados reais de pareceres `qa-reviewer` de sessões anteriores, validada contra `main` (`87c14c6`) em 2026-12-29. Sem `.github/ISSUE_TEMPLATE` no projeto e sem GitHub CLI instalado — arquivo individual no padrão de `docs/arch/issues/`.
> **Status de execução:** Correção incluída integralmente em FUT-33 (mesma pasta `create-racha-form/**`). Não executar em paralelo com FUT-33.

- **ID:** `P3-04`
- **Severidade:** P3 (UX — feedback prematuro enquanto a pessoa digita/edita o campo; default `'10'` inicial é válido)
- **Agente responsável:** `frontend-angular`
- **Absorvida por:** FUT-33 (esta correção JÁ está nos critérios/escopo daquela história no BACKLOG — ver `docs/mvp/BACKLOG.md`)
- **Origem (evidência em log):** Parecer de `qa-reviewer` standalone na branch `fut-15-form-periodicidade` (`8941cfd`), sessão `session_e8d9f3af-2444-4b2c-92b7-c96a6c5bad47` em `2026-12-29 04:26:25` (também em `bash-jxxk7im1/output.log` e `.squad-logs/squad-qa-reviewer-1798528986.log`). Texto original: `P3: create-racha-form.html:25 exibe o erro com .invalid() sem .touched() (diverge do padrão de name/rentAmount nas linhas 6/55). Correção: usar createForm.paymentDueDay().touched() && createForm.paymentDueDay().invalid() (após marcar touched no submit)... Não bloqueia (default '10' é válido e os testes passam).`

## Descrição

No template do formulário de criação de racha, o bloco de erro do dia de vencimento (`paymentDueDay`) checa somente `.invalid()`, ao contrário dos demais campos (`name` na linha 6 e `rentAmount` na linha 55) que exigem `.touched() && .invalid()`. Com default `'10'` o formulário abre sem erro, mas ao mudar para mensal e apagar/alterar o campo para valor inválido a mensagem surge imediatamente no `input`, antes mesmo de blur ou tentativa de submit.

## Passos de reprodução

1. Renderizar `<app-create-racha-form>` e selecionar Periodicidade = `'Mensal'` (`paymentFrequency = 'mensal'`).
2. Localizar o input `#team-payment-due-day` (default `'10'`).
3. Limpar o valor ou digitar `'0'`/`'29'` disparando apenas evento `input` (sem `blur`/`focusout` e sem clicar em submit).
4. Observar que `.field-error` já está visível no DOM imediatamente durante a edição, enquanto `name`/`rentAmount` só mostram após touched.

## Comportamento atual (verificado no código)

`app/src/app/features/rachas/create-racha-form/create-racha-form.html:25` contém `@if (createForm.paymentDueDay().invalid()) {`, divergindo de `:6` e `:55` que usam `.touched() && .invalid()`.

## Comportamento esperado

Erro de `paymentDueDay` só é renderizado quando `createForm.paymentDueDay().touched() && createForm.paymentDueDay().invalid()`, e uma tentativa de submit inválido marca o campo/form touched para que a mensagem apareça e o POST seja bloqueado.

## Critérios de aceite da correção

- Condição do erro em `create-racha-form.html` exige `.touched()` além de `.invalid()`.
- Teste Vitest comprova que digitar valor inválido sem blur/touched NÃO mostra erro, após blur mostra erro, e clicar em submit inválido mostra erro e não dispara POST.
- `cd app && npm run test:run` e `cd app && npm run build` passam 100%.

- Arquivos permitidos: `app/src/app/features/rachas/create-racha-form/create-racha-form.html`, `app/src/app/features/rachas/create-racha-form/create-racha-form.spec.ts` (ou spec existente na mesma pasta) e, somente se preciso para marcar touched no submit padrão do form, `create-racha-form.ts`
- Comando de teste: `cd app && npm run test:run && cd app && npm run build`

## Prompt para o agente de IA

> **AVISO DE NÃO DUPLICIDADE:** esta P3 já é executada dentro de **FUT-33**. Para aplicar a correção oficial, use o prompt da própria FUT-33 (`fut-33-valor-avulso-form`). O prompt abaixo serve SOMENTE se você quiser executar esta P3 **isoladamente ANTES de abrir FUT-33** (worktree própria da `main` anterior a FUT-33, nunca em paralelo com ela); se FUT-33 já estiver mergeada, não gere diff artificial — apenas valide com os testes e reporte já corrigida.

```text
Use em sessão NOVA: kimi -w p3-04-dueday-touched --agent frontend-angular
Modelo: K3.2 Flash, /effort high. Não chame subagentes. Proibido git push, merge ou commit em main.
Ambiente: Node 22.22.3+ (nvm use); crie symlink app/node_modules apontando para o node_modules do repo principal antes de rodar npm.
Implemente SOMENTE a correção P3-04 abaixo.
Leia apenas: `app/src/app/features/rachas/create-racha-form/create-racha-form.html`, `app/src/app/features/rachas/create-racha-form/create-racha-form.spec.ts` (ou spec existente na mesma pasta) e, somente se preciso para marcar touched no submit padrão do form, `create-racha-form.ts` (e testes do mesmo diretório), docs/mvp/BACKLOG.md (regras do Lote 5) e, para Angular, app/AGENTS.md. Não varra o repositório nem edite OpenAPI/gateway se for frontend (ou app/ se for backend).
Agente/papel: frontend-angular
Título: Erro de validação de `paymentDueDay` aparece sem `.touched()` no formulário de criar racha
Severidade: P3
Escopo desta correção: Ajustar condição em `create-racha-form.html` para `createForm.paymentDueDay().touched() && createForm.paymentDueDay().invalid()`. Verificar como o `submit(...)` de Signal Forms usado em `create-racha-form.ts` marca touched em tentativa de submit inválida (testar de fato clicando no submit inválido no spec) e garantir cobertura dos 3 cenários. Não editar nada fora de `create-racha-form/`.
Comportamento esperado: Erro de `paymentDueDay` só é renderizado quando `createForm.paymentDueDay().touched() && createForm.paymentDueDay().invalid()`, e uma tentativa de submit inválido marca o campo/form touched para que a mensagem apareça e o POST seja bloqueado.
Critérios de aceite: Condição do erro em `create-racha-form.html` exige `.touched()` além de `.invalid()`. | Teste Vitest comprova que digitar valor inválido sem blur/touched NÃO mostra erro, após blur mostra erro, e clicar em submit inválido mostra erro e não dispara POST. | `cd app && npm run test:run` e `cd app && npm run build` passam 100%.
Regras invioláveis: Angular 22 zoneless, padrão 2025, Signal Forms sem name/maxlength manual com [formField], zero any/ngModel/emoji/provideRouter, ícones Lucide literais, touch targets ≥44px, Vitest com provideHttpClientTesting e httpMock.verify().
Comando de aceite: cd app && npm run test:run && cd app && npm run build
Proibido editar arquivos fora da lista "Arquivos permitidos" — se precisar, pare e reporte bloqueio. Rode testes focados durante desenvolvimento e UMA vez o comando completo de aceite no fim, reportando resultado real em handoff ≤15 linhas (Status / Entregue testado / Não verificado / Arquivos / Testes e resultado / Bloqueio).
```
