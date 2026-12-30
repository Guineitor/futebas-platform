# Issue P3-05 — Trava `settlingUserId` é liberada antes do GET de recarga da baixa terminar

> **Formato:** issue individual de bug/melhoria de severidade P3 criada a partir de achados reais de pareceres `qa-reviewer` de sessões anteriores, validada contra `main` (`87c14c6`) em 2026-12-29. Sem `.github/ISSUE_TEMPLATE` no projeto e sem GitHub CLI instalado — arquivo individual no padrão de `docs/arch/issues/`.
> **Status de execução:** Issue INDEPENDENTE executada em sessão/worktree própria no Lote 5, após FUT-34 e FUT-35 mergeadas (para não disputar `rachas.ts` com as integrações).

- **ID:** `P3-05`
- **Severidade:** P3 (não bloqueia — botões de baixa reabilitam durante recarga de GET; mitigado pela idempotência do POST de settle no backend, mas mantém UX incoerente)
- **Agente responsável:** `frontend-angular`
- **Absorvida por:** não — executar como sessão independente após merge de FUT-34 e FUT-35
- **Origem (evidência em log):** Parecer de `qa-reviewer` standalone na branch `fut-18-cobranca-integracao-home` (`017ae2b`), sessão `session_ab015da0-74e7-4f14-a000-ed4d097d35aa` em `2026-12-29 05:13:51` (`bash-vzoyqadt/output.log` e `.squad-logs/squad-qa-reviewer-1798531839.log`). Também consta no resumo final do orquestrador em `session_3e9c78e5-d1ad-4474-9bf6-d240f8e378a7` (`2026-12-29 06:49:05`): 'na FUT-18, a trava settlingUserId é liberada antes do GET de recarga terminar (rachas.ts:162, mitigado pela idempotência do POST no backend)'. Texto original do parecer: `P3 — rachas.ts:162-166: settlingUserId volta a null logo após summaryResource.reload() (antes do GET terminar), reabilitando botões das demais linhas durante a recarga; sugestão: manter a trava até o reload concluir (não bloqueia: POST de baixa é idempotente no backend).`

## Descrição

Na baixa de mensalidade pela Home Racha, após o `POST .../settle` responder sucesso, o método chama `summaryResource.reload()` — que no Angular `resource` retorna imediatamente e não aguarda o GET terminar — e o bloco `finally` executa `settlingUserIdState.set(null)` em seguida. Como os botões `'Dar baixa'` usam `[disabled]="settlingUserId() !== null"`, eles voltam a ficar habilitados enquanto a recarga GET ainda está em voo e a linha ainda mostra `'Pendente'` com os dados antigos. Durante essa janela a pessoa pode clicar em baixa de outras linhas achando que a primeira já concluiu (ou repetir na mesma, embora o backend seja idempotente).

## Passos de reprodução

1. Autenticar como `tesoureira` de racha `mensal` com pelo menos 2 membros `PENDING` (A e B) e abrir aba Racha da Home.
2. Em teste com `HttpTestingController` (ou DevTools com network throttling): clicar `'Dar baixa'` na linha de A.
3. Responder `200` ao `POST /api/teams/{teamId}/monthly-fees/{userIdA}/settle`, e NÃO responder imediatamente o `GET /api/teams/{teamId}/monthly-fees` subsequente de recarga (deixá-lo pendente).
4. Inspecionar os botões `'Dar baixa'` no DOM nesse instante: hoje estão com `disabled === false` (trava liberada antes do GET terminar).

## Comportamento atual (verificado no código)

`app/src/app/features/rachas/rachas.ts:162-167` (posição em `main` `87c14c6`; linhas exatas devem ser relidas pois FUT-34/35 podem ter deslocado algumas linhas) executa `this.summaryResource.reload();` dentro do `try` e `this.settlingUserIdState.set(null)` em `finally` assim que o POST resolve, sem esperar o GET do resource concluir. `rachas.html` usa `[disabled]="settlingUserId() !== null"` no botão de baixa.

## Comportamento esperado

A trava visual da baixa permanece ativa (`settlingUserId()` não-nulo ou flag equivalente de recarga mantendo todos os botões `'Dar baixa'` desabilitados) até que a recarga GET pós-baixa realmente conclua com a resposta nova do servidor (ou falhe com tratamento de erro). Só depois disso a linha reflete o estado do servidor e os botões são reabilitados (as linhas agora `PAID` já não exibem botão).

## Critérios de aceite da correção

- Teste Vitest segurando a resposta do `GET .../monthly-fees` pós-baixa comprova que, após o flush do `POST` `200`, todos os botões `'Dar baixa'` continuam `[disabled]` (`settlingUserId()` ainda não-nulo) enquanto o GET está pendente.
- Após flush do `GET` `200` com a linha A em `PAID`, o botão da linha A desaparece/some conforme regra de PENDING e os botões das demais linhas `PENDING` voltam a habilitar (e a linha A não mostra mais botão de cobrar).
- Em erro do `POST` ou falha/erro do `GET` de recarga, a trava é liberada em segurança (`settlingUserId` limpo) e mensagem de erro em `role="alert"` exibida sem travar a tela indefinidamente; não cria `any`/`ngModel`.
- `cd app && npm run test:run` e `cd app && npm run build` passam 100%.

- Arquivos permitidos: `app/src/app/features/rachas/rachas.ts` (apenas o método de baixa/trava e helpers estritamente necessários), `app/src/app/features/rachas/rachas.html` (apenas se necessário ajustar binding `[disabled]` para incluir flag de recarga de baixa), `app/src/app/features/rachas/rachas-settle-lock.spec.ts` (spec novo focado nesta regressão — preferível a mexer em `app.spec.ts`), `app/src/app/features/rachas/rachas.spec.ts` (SOMENTE ajuste mínimo de mock se algum teste existente assumia a liberação prematura da trava, preservando o resto das asserções)
- Comando de teste: `cd app && npm run test:run && cd app && npm run build`

## Prompt para o agente de IA

> **QUANDO EXECUTAR:** somente depois do merge de FUT-34 e FUT-35 na `main` local (evita conflito em `rachas.ts`). Se FUT-36 ainda estiver aberta em paralelo, esta P3 NÃO edita `app.spec.ts`, portanto não conflita com FUT-36 (`features/jogo/**`).

```text
Use em sessão NOVA: kimi -w p3-05-trava-settling-reload --agent frontend-angular
Modelo: K3.2 Flash, /effort high. Não chame subagentes. Proibido git push, merge ou commit em main.
Ambiente: Node 22.22.3+ (nvm use); crie symlink app/node_modules apontando para o node_modules do repo principal antes de rodar npm.
Implemente SOMENTE a correção P3-05 abaixo.
Leia apenas: `app/src/app/features/rachas/rachas.ts` (apenas o método de baixa/trava e helpers estritamente necessários), `app/src/app/features/rachas/rachas.html` (apenas se necessário ajustar binding `[disabled]` para incluir flag de recarga de baixa), `app/src/app/features/rachas/rachas-settle-lock.spec.ts` (spec novo focado nesta regressão — preferível a mexer em `app.spec.ts`), `app/src/app/features/rachas/rachas.spec.ts` (SOMENTE ajuste mínimo de mock se algum teste existente assumia a liberação prematura da trava, preservando o resto das asserções) (e testes do mesmo diretório), docs/mvp/BACKLOG.md (regras do Lote 5) e, para Angular, app/AGENTS.md. Não varra o repositório nem edite OpenAPI/gateway se for frontend (ou app/ se for backend).
Agente/papel: frontend-angular
Título: Trava `settlingUserId` é liberada antes do GET de recarga da baixa terminar
Severidade: P3
Escopo desta correção: Implementar correção mínima e limpa sem usar gambiarras de `setTimeout` para esperar rede: em vez de chamar `summaryResource.reload()` síncrono sem aguardar, pode (a) usar o próprio `summaryResource.isLoading()` combinado no `computed` de `settlingActive` / binding `[disabled]="settlingUserId() !== null || settlingReloading()"` — cuidado com ciclos síncronos: o Angular `resource` só muda `isLoading` de forma assíncrona/microtask, então testar exatamente quando `isLoading` vira true após `.reload()`! Opção (b) MAIS determinística e recomendada: carregar os dados de resumo mensal via um método loader explícito com `firstValueFrom`/`HttpClient` (`Observable.toPromise` evitado; usar `firstValueFrom` de `rxjs`) para o `GET /monthly-fees` que você consegue `await` dentro de `try { await ... } finally { settlingUserIdState.set(null) }` — assim a trava cai literalmente depois da resposta do GET (e do refresh da store/signal de resumo) com garantia temporal real, sem adivinhar microtasks do resource. Se refatorar o carregamento mensal para loader explícito, mantenha compatível o restante de `rachas.ts` (diário continua igual; specs existentes passando) ou mantenha `resource` e sincronize com uma promise de conclusão do reload — escolha o padrão mais simples e prove com o teste do GET pendente segurado no `HttpTestingController`.
Comportamento esperado: A trava visual da baixa permanece ativa (`settlingUserId()` não-nulo ou flag equivalente de recarga mantendo todos os botões `'Dar baixa'` desabilitados) até que a recarga GET pós-baixa realmente conclua com a resposta nova do servidor (ou falhe com tratamento de erro). Só depois disso a linha reflete o estado do servidor e os botões são reabilitados (as linhas agora `PAID` já não exibem botão).
Critérios de aceite: Teste Vitest segurando a resposta do `GET .../monthly-fees` pós-baixa comprova que, após o flush do `POST` `200`, todos os botões `'Dar baixa'` continuam `[disabled]` (`settlingUserId()` ainda não-nulo) enquanto o GET está pendente. | Após flush do `GET` `200` com a linha A em `PAID`, o botão da linha A desaparece/some conforme regra de PENDING e os botões das demais linhas `PENDING` voltam a habilitar (e a linha A não mostra mais botão de cobrar). | Em erro do `POST` ou falha/erro do `GET` de recarga, a trava é liberada em segurança (`settlingUserId` limpo) e mensagem de erro em `role="alert"` exibida sem travar a tela indefinidamente; não cria `any`/`ngModel`. | `cd app && npm run test:run` e `cd app && npm run build` passam 100%.
Regras invioláveis: Angular 22 zoneless, padrão 2025, Signal Forms sem name/maxlength manual com [formField], zero any/ngModel/emoji/provideRouter, ícones Lucide literais, touch targets ≥44px, Vitest com provideHttpClientTesting e httpMock.verify().
Comando de aceite: cd app && npm run test:run && cd app && npm run build
Proibido editar arquivos fora da lista "Arquivos permitidos" — se precisar, pare e reporte bloqueio. Rode testes focados durante desenvolvimento e UMA vez o comando completo de aceite no fim, reportando resultado real em handoff ≤15 linhas (Status / Entregue testado / Não verificado / Arquivos / Testes e resultado / Bloqueio).
```
