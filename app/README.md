# Futebas — Template Angular 22.3 PWA (Signals + Zoneless)

Base mobile-first para gestão de times amadores com foco estratégico no futebol feminino no Brasil. O código foi reorganizado a partir do protótipo monolítico para uma arquitetura **por features**, seguindo o `ng new`/`ng generate` oficial do Angular 22.3 (`fileNameStyleGuide: "2025"`), Signals para estado e Signal Forms para formulários.

Documentação complementar na raiz:

- `AGENTS.md`: regras curtas de arquitetura/características para agentes de código;
- `PROMPTS_AGENTES.md`: prompts completos reorganizados para Angular 22, Signals, `@Service()`, Signal Forms, zoneless, Vitest e Playwright;
- `.kimi-code/mcp.json`: configuração pronta do servidor MCP local do Angular CLI para o Kimi Code CLI;
- `CRONOGRAMA.md` e `CREDITS.md`: planejamento de produto e licenças.

## Stack e critérios adotados

- **Angular 22.3.4**, Angular CLI **22.3.2**, TypeScript **6.0.3**, **Node.js `^22.22.3`** (`.nvmrc` incluso).
- **Zoneless de verdade:** sem `zone.js` (pacote desinstalado), sem `zone.js/testing` e sem `provideZoneChangeDetection`. `app.config.ts` usa `provideBrowserGlobalErrorListeners()`, que é o padrão gerado por `ng new` no Angular 22.
- **OnPush default** (nenhum componente usa `ChangeDetectionStrategy.Eager`) e **standalone default** (sem `standalone: true` repetido).
- **Convenção 2025 de arquivos:** componentes em pastas próprias com `nome.ts`, `nome.html` e classes sem sufixo `Component` (`App`, `Home`, `IdentityStep`); `angular.json` sem overrides antigos de 2016 (`type: component`, `typeSeparator: '.'`).
- **Stores com `@Service()`**: singletons globais declarados com o decorator moderno do Angular 22, usando `inject()` por campo (convertidos pelo schematic oficial `@angular/core:service`).
- **Signals para estado:**
  - signals mutáveis privados e leitura pública `asReadonly()` nas stores;
  - `computed()` para derivados (sem flags duplicadas desnecessárias; `profile.verified` representa contato confirmado e `onboarding.completed` representa a conclusão da jornada nesta sessão — conceitos separados e testados);
  - atualizações imutáveis por `.set()`/`.update()`;
  - callbacks de timers, arquivos e Web APIs atualizam Signals diretamente (não dependem de ZoneJS).
- **Signal Forms estáveis** (`@angular/forms/signals`) nos formulários de identidade, OTP, contato manual e compositor de conteúdo. Nenhum uso de `FormsModule`/`ngModel` no app.
- **Runner oficial de testes `@angular/build:unit-test` com Vitest 5 + JSDOM**, sem Karma ou Jasmine. Specs colocados ao lado dos arquivos da feature (`*.spec.ts`).
- **Templates nativos:** `@if`, `@for`, `@switch` com `@let` e `@default never` exaustivo, `[class]` nativo e handlers tipados sem `$any`. Componentes e ícones importados literalmente em `imports` (sem spreads não analisáveis).
- **HTML estrutural corrigido:** a refatoração eliminou tags desbalanceadas que o schematic de controle de fluxo deixou na migração anterior — apenas um `<main>` visível, `mobile-bottom-nav` filha direta de `product-shell` e departamentos dentro da seção correta.

## Estrutura de pastas

```text
src/
└── app/
    ├── app.ts / app.html                 # raiz pequena: splash, onboarding vs shell, overlays
    ├── app.config.ts                     # zoneless default + error listeners + service worker
    ├── core/
    │   ├── constants/storage-keys.ts
    │   ├── platform/browser-api.ts       # interfaces tipadas para Web APIs
    │   ├── shell/shell.store.ts          # view, menu, modais, instalação, Notification
    │   ├── storage/browser-storage.ts    # acesso encapsulado ao localStorage
    │   └── ui/toast.service.ts           # feedback temporário por Signal
    ├── layout/
    │   ├── splash-screen/                # splash-screen.ts / .html (input/output)
    │   ├── app-shell/                    # navegação lateral/superior/inferior e outlet por view
    │   └── app-overlays/                 # modais e toast
    └── features/
        ├── home/                         # home.ts/.html, home.store.ts
        ├── onboarding/
        │   ├── onboarding.ts/.html, onboarding.model.ts, onboarding.store.ts
        │   ├── identity-step/            # Signal Forms + teste de integração zoneless
        │   └── verify-step/              # Signal Forms OTP demonstrativo
        ├── invites/
        │   ├── invites.ts/.html, invites.model.ts, invites.store.ts, invitation-url.ts
        │   ├── manual-contact-form/      # Signal Forms reutilizável por inputs
        │   └── onboarding-invites/       # passo 3 do onboarding
        ├── social/                       # social.ts/.html, model, data, store + Signal Form
        └── plan/                         # plan.ts/.html, model, data, store
```

## Funcionalidades preservadas

- Splash curta e pulável; onboarding em 3 etapas com verificação de código **simulada e explicitamente rotulada** (nenhum SMS/e-mail real enviado).
- Convites com WhatsApp padrão, Telegram/SMS/e-mail, Contact Picker quando suportado, CSV, manual e compartilhamento nativo.
- Home livre de métricas fictícias, podendo registrar ou limpar apenas uma direção candidata.
- Estúdio/mural de conteúdo com sugestão local de legenda, prévia, rascunho/edição/publicação local, filtros e compartilhamento.
- Plano interativo de 14 dias com 5h humanas/dia, checklist persistente e visão por departamentos.
- PWA com manifest, ícones, fontes locais e service worker; dados apenas no navegador atual.

Limites inalterados: não há backend real, OTP real, Stripe conectado nem publicação automática em redes sociais. Clicar em link de convite não prova entrega. PWA offline guarda o app shell, não sincroniza dados entre dispositivos.

## Como rodar na sua máquina (Node 22)

```bash
nvm use                 # lê .nvmrc (22.22.3)
npm ci
npm start               # desenvolvimento em http://localhost:4200

npm run test:run        # Vitest zoneless, execução única
npm run build           # produção PWA
```

Em máquina comum fora de `/mnt/agents`, `npm run build` chama o `ng build` oficial e garante uma cópia de `dist/index.html` na raiz de `dist/` (além da subpasta que o Angular gera).

### Sobre o script `scripts/build.mjs` no workspace da Kimi

`/mnt/agents` usa o filesystem `drive9`, que interfere no resolvedor do esbuild, e o shell padrão pode estar em Node 20. O script auxiliar prepara (ou reutiliza) um Node 22.22.3 isolado em diretório local ext4, instala `package-lock.json` em área temporária ext4, executa `ng build` sob Node 22 e copia o bundle browser para `dist/index.html`. Fora de `/mnt/agents` ele usa o build Angular direto.

> Se rodar testes unitários **dentro do mount `/mnt/agents`** com Node 20, esbuild pode não resolver `node_modules`. Rode localmente com Node 22 + `npm ci` em ext4; para validação interna da Kimi executamos os mesmos testes na área ext4 de staging com o conteúdo idêntico a `src/` e `angular.json` deste projeto.

## Configuração do MCP Angular no Kimi Code CLI

O arquivo `.kimi-code/mcp.json` já está incluso usando o CLI local (`npx --no-install @angular/cli mcp`). Com Node 22 ativo no shell antes de lançar `kimi`, o Kimi Code CLI lê essa configuração no repositório e solicitará confirmação de confiança para o servidor stdio local. Verifique conexão com `/mcp`. As ferramentas habilitadas estão limitadas a boas práticas, busca na documentação oficial, análise do workspace, migração OnPush/zoneless e execução de alvos. Para mais contexto: https://angular.dev/ai/mcp e https://www.kimi.com/code/docs/en/kimi-code-cli/customization/mcp.html

## Verificações executadas nesta entrega

- Build de produção zoneless (sem chunk `polyfills.js`) — aproximadamente **432 kB** de bundle inicial (**~93 kB** transferidos estimados).
- **8 testes unitários Vitest em 5 arquivos** passaram (stores + Signal Forms/componente zoneless).
- **41 verificações E2E em Chromium** contra o build de produção passaram, cobrindo validação Signal Forms, PWA service worker, todos os fluxos principais, transição de conclusão de onboarding, novo filtro sem `ngModel` e ausência de scroll horizontal em 375, 768 e 1024 px, com **zero erros de console/página/HTTP**.
