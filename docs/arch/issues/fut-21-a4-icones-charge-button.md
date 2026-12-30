# FUT-21 — `ChargeButton` com ícones Lucide `HandCoins` (cobrar) e `Copy` (copiar) lado a lado à direita

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-21-icones-charge-button --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`). Crie symlink `app/node_modules` para o `node_modules` do repo principal na worktree (ou rode `npm ci`) antes de testar.
> Pode rodar em paralelo na mesma base com: FUT-19, FUT-20, FUT-22, FUT-23 (arquivos permitidos disjuntos — não invada pastas dos vizinhos). **Pré-condição:** docs deste Lote 5 (`BACKLOG.md`, `PLANO-LOTE5.md` e `docs/arch/issues/*`) commitados na `main` local com `git add` explícito, árvore de código limpa.

Implemente SOMENTE a issue FUT-21 abaixo.

Leia apenas: `app/AGENTS.md`, `app/src/app/features/rachas/charge-button/**`, `app/src/app/features/rachas/rachas.html` (só o trecho de `<app-charge-button>` — leitura), `docs/mvp/BACKLOG.md` (só FUT-21). Não leia `AGENTS.md` da raiz (não existe), não releia cronogramas inteiros nem varra o repo; não leia pastas de outros domínios além do estritamente indicado para leitura de padrão.

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-21`
- Título: `ChargeButton` com ícones Lucide `HandCoins` (cobrar) e `Copy` (copiar) lado a lado à direita
- História: Como presidente ou tesoureira, quero ver ícones compactos e claros de cobrar e copiar lado a lado na linha do membro devedor para economizar espaço sem perder a função nem a acessibilidade.
- Contexto:
  `ChargeButton` (`app/src/app/features/rachas/charge-button/`) hoje renderiza dois botões de texto (`Cobrar pagamento da quadra` e `Copiar mensagem`) com deep link `wa.me/?text=` sem telefone e fallback de clipboard.
  A integração na lista (`rachas.html`) já decide a visibilidade (`presidente|tesoureira` e linha `PENDING`), e não será editada nesta história.

## Escopo (implemente exatamente isto)

- Editar apenas `app/src/app/features/rachas/charge-button/**`: `charge-button.ts`, `charge-button.html`, `charge-button.css` e `charge-button.spec.ts` (manter `whatsapp-message.ts` e seu teste se existirem, sem mudar o texto do template nem a URL).
- Importar literalmente `LucideHandCoins` e `LucideCopy` de `@lucide/angular` (ambos confirmados existentes na versão instalada `1.96.0`) e declarar diretamente no array `imports` do `@Component` (sem spread de arrays compartilhados, sem emoji).
- Substituir o conteúdo visual dos dois `<button>` por ícones `<svg lucideHandCoins ...>` e `<svg lucideCopy ...>`: remover os textos visíveis `'Cobrar pagamento da quadra'` e `'Copiar mensagem'` de dentro dos botões (usar ícone apenas com `aria-label` descritivo e `title` nativo).
- Botão 1 (cobrar WhatsApp, continua chamando `openWhatsapp()`): `aria-label` dinâmico `"Cobrar pagamento de " + memberName()` (ou `'Cobrar pagamento da quadra'` + nome — conter `'Cobrar pagamento'` e o nome), `title="Cobrar pagamento da quadra"`, ícone `LucideHandCoins`.
- Botão 2 (copiar mensagem, continua chamando `copyMessage()`): `aria-label` dinâmico `"Copiar mensagem de cobrança de " + memberName()` (contendo `'Copiar mensagem'`), `title="Copiar mensagem"`, ícone `LucideCopy`.
- Layout: container dos botões com `display: inline-flex; flex-direction: row; align-items: center; justify-content: flex-end; gap: ...` para ficarem **lado a lado, nesta ordem (`HandCoins` depois `Copy`), alinhados à direita**; ambos com `type="button"`, `min-width: 44px`, `min-height: 44px` (44x44px), `:focus-visible` visível e sem quebrar linha/scroll horizontal a 375px.
- Manter exatamente os inputs existentes (`memberName`, `referenceDate`, `amountCents`), `message` computed, `buildChargeMessage`, `buildWhatsappUrl`, `window.open(..., '_blank', 'noopener')` e toda a lógica de `copyFeedback` (`role="status"`, texto `'Mensagem copiada'`) e `copyFallback` (texto completo visível quando clipboard falha/indisponível) — pode renderizar feedback/fallback abaixo do grupo dos ícones.
- Reescrever/atualizar `charge-button.spec.ts`: localizar botões por `aria-label`/`button` (não mais por texto visível), testar ordem dos 2 botões no DOM (primeiro cobrar, segundo copiar), presença de `svg[lucideHandCoins]` e `svg[lucideCopy]`, atributos `title`, dimensões/classe, clique no cobrar abrindo `window.open` 1x com URL `https://wa.me/?text=` exata e sem telefone, clique no copiar chamando `writeText` com a mensagem exata e exibindo `'Mensagem copiada'`, e fallback visível sem promise rejection não tratada quando `writeText` rejeita ou `clipboard` é undefined.

### Regras invioláveis do papel (Lote 5)
- Angular 22.3 zoneless, OnPush implícito (omitir `standalone` e `changeDetection`), classe sem sufixo `Component`, `fileNameStyleGuide: "2025"` (`nome.ts`/`nome.html`/`nome.css`/`nome.spec.ts`), `@Service()` + `inject()` para serviços globais de pasta, signal privado + `asReadonly()`/`computed()` e atualizações imutáveis `.set()`/`.update()`.
- Signal Forms (`@angular/forms/signals`): `signal` de model + `form(model, schema)` + `FormField` em `imports`; em `[formField]` NUNCA escrever `name`/`maxlength`/`maxLength` no HTML (usar validação no schema — regra NG8022). Proibido `FormsModule`/`ngModel`, `*ngIf`/`*ngFor` (`@if`/`@for`), `any` (`unknown` + type guards/interfaces), emoji como ícone e `provideRouter`/`RouterOutlet`.
- Ícones de `@lucide/angular` importados literalmente como classe (ex.: `LucideHandCoins`) e declarados diretamente no `imports` do `@Component`, usados como `<svg lucideHandCoins [size]="20" aria-hidden="true"></svg>`.
- Roles no racha ativo lidas de `TeamContext.activeRole()` (`'presidente' | 'tesoureira' | 'membro'`) — nunca papel global nem inferido de outro time. `paymentFrequency` pode ser opcional em `Team` legado: usar fallback `'diaria'` quando ausente, sem `any`.
- Touch targets ≥44px (44x44px em botões só de ícone), `:focus-visible` visível, labels associados a inputs/selects, `type="button"` em botões de ação, layout sem scroll horizontal a 375px. Testes Vitest com `provideHttpClientTesting`, DOM real, `await fixture.whenStable()` e `httpMock.verify()` no `afterEach` (limpar mocks globais/`vi.restoreAllMocks()`).

## Fora de escopo

- Não editar `rachas.ts`, `rachas.html`, `rachas.css`, `rachas.spec.ts`, `summary/**` nem qualquer arquivo fora de `charge-button/`.
- Não alterar o texto da mensagem de cobrança (`buildChargeMessage`) nem adicionar telefone, papel/RBAC ou HTTP ao componente.
- Não adicionar o modal/ação de pagamento por tarefa aqui (fica em `task-payment/**` e na integração FUT-35).
- Não editar nenhum arquivo de outra história em paralelo neste lote; não tocar `docs/**` (exceto onde explicitamente permitido acima).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/rachas/charge-button/**` (somente esta pasta)

## Critérios de Aceite verificáveis

- Os botões de cobrar e copiar renderizam apenas os ícones Lucide `LucideHandCoins` e `LucideCopy` (na ordem cobrar → copiar) num grupo lado a lado alinhado à direita, com `title`, `aria-label` acessível contendo a ação e ≥44x44px, sem emoji.
- Clicar no ícone cobrar abre `https://wa.me/?text=<encodeURIComponent(mensagem fixa)>` em nova aba (`'_blank'`, `'noopener'`) sem número de telefone na URL; clicar no copiar copia a mesma mensagem e mostra `'Mensagem copiada'` em `role="status"` (ou fallback legível quando clipboard falha).
- Props públicas (`memberName`, `referenceDate`, `amountCents`) e seletor `app-charge-button` permanecem compatíveis com `rachas.html` sem precisar editar o pai.
- `cd app && npm run test:run` passa 100% (incluindo specs legados de `rachas` que usam `ChargeButton` — se algum spec legado fora de `charge-button/` consultar pelo texto antigo do botão, NÃO editar o spec legado fora da pasta: ver seção de nota no prompt e reportar/implementar compatibilidade apenas se necessário — ver `prompt_extra`).
- `cd app && npm run build` passa, sem `any`/`ngModel` e com CSS encapsulado sem overflow a 375px.

## Comando de teste e aceite

- Comando(s) de aceite: `cd app && npm run test:run && cd app && npm run build` (no Linux/bash execute separadamente cada `cd ... && ...` necessário sem repetir `cd` redundante inválido).

## Regras de execução e handoff

1. Se precisar de alteração fora da sua lista de arquivos permitidos (contrato OpenAPI, migration já congelada, `main.go` fora da função permitida, arquivo de outro domínio), NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Backend reutiliza auth JWT (`auth.AuthMiddleware`, `auth.UserIDFromContext`) e `pgx` SQL parametrizado; frontend reutiliza `AuthService`/`TeamContext` existentes sem reescrevê-los. Não adicione dependências novas.
3. Durante o desenvolvimento, rode comandos focados (Go: `cd gateway && go test ./internal/<pacote>/...`; Angular: `cd app && npx ng test --include='...' --watch=false` ou `npx vitest run <arquivo>` conforme scripts de `app/package.json` — verifique `app/package.json` para o script correto). Não repita build completo/E2E inteiro a cada edição.
4. No final, rode UMA vez os comandos de aceite completos desta issue (`cd gateway && go vet ./... && go test ./... && go build ./...` para Go; `cd app && npm run test:run && cd app && npm run build` para Angular) e informe o resultado real. Nunca invente teste passando nem omita falha causada por fora do escopo — declare o que ficou bloqueado/não verificado com a saída real.
5. Proibido `git push`, merge em `main` ou commit em `main`. Não rode `git add -A` com `node_modules` symlinkado. Deixe as alterações na worktree para `qa-reviewer` e humano/Tech Lead revisarem.
6. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.

## Notas específicas de execução para esta issue

Antes de codar, rode `grep -rn "Cobrar pagamento\|Copiar mensagem" app/src/app --include='*.spec.ts'` só para mapear quais specs legados referenciam os textos dos botões. Não edite specs fora de `charge-button/**`. Use `aria-label` e `title` contendo exatamente as ações (`'Cobrar pagamento'` e `'Copiar mensagem'`) para manter acessibilidade e testes por papel/nome acessível. Se ao rodar a suíte completa algum spec legado fora de `charge-button/` falhar APENAS por esperar o texto visível antigo que esta issue remove, mantenha a implementação correta conforme critérios e reporte no handoff o spec e a linha exatos com a saída real (a integração FUT-34/35 fará ajuste final de specs vizinhos se necessário), deixando 100% dos specs dentro de `charge-button/**` verdes.
