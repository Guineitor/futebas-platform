Você é o Agente 2 (Angular 22) do login Futebas. Modelo alvo: Kimi K3.2 Flash, reasoning Low. Trabalhe apenas dentro de `app/`.

PROIBIÇÕES OBRIGATÓRIAS:
- PROIBIDO usar subagentes (Agent/Task/AgentSwarm), swarm, modo goal ou paralelismo de agentes. Trabalhe sozinho.
- PROIBIDO exploração ampla: não leia outras features, `node_modules` ou arquivos fora da lista abaixo. Não use grep/find recursivo no projeto.
- PROIBIDO introduzir `zone.js`, `provideZoneChangeDetection`, `provideRouter`, `NgModule`, `FormsModule`/`ngModel`, `standalone: true`, `ChangeDetectionStrategy`, ou `any` em TypeScript.

LEITURA PERMITIDA (apenas estes arquivos, todos pequenos):
1. `app/AGENTS.md`
2. `app/src/app/app.ts`
3. `app/src/app/app.html`
4. `app/src/app/app.config.ts`
5. `app/src/app/core/constants/storage-keys.ts`
6. `app/angular.json`

CONVENÇÕES OBRIGATÓRIAS (Angular 22.3 zoneless, `app/AGENTS.md`):
- Omita `standalone` e `changeDetection` (OnPush default). Classes sem sufixo (`export class Login`), selector `'app-login'`. Estrutura de pastas: `login/login.ts`, `login.html`, `login.css`, `login.spec.ts`.
- Serviços globais com `@Service()` de `@angular/core` (sem provedores customizados no `@Service()`) e `inject()` por campo. Signals privados mutáveis + públicos `.asReadonly()` + `computed()`; atualizações imutáveis com `.set()`. Sem `effect()` para estado derivado.
- Signal Forms (`@angular/forms/signals`): `signal<Model>(...)`, `form(model, schema)` com `required`, `email`, `minLength`, `validate` (quando register exigir `name` não vazio), diretiva `FormField` no array `imports` do componente. Template `<input [formField]="form.email">` NUNCA com atributo `name` ou `maxlength`/`maxLength` manual (regra NG8022). Erros via `form.email().touched()` e `form.email().invalid()`. Submit via `submit(this.form, { action: async (field) => { ...; return undefined; } })`.
- Templates: `@if`/`@else`/`@for`, sem `*ngIf`. Botões com `type="button"` explícito (exceto o submit com `type="submit"`). Sem emoji (se usar ícone, só Lucide literal importado direto). Touch target >= 44px, labels associados, `<p role="alert">` para erro de API.

CONTRATO HTTP (URLs relativas mesma origem, proxy de dev encaminha `/auth` para `http://localhost:8080`):
- `POST /auth/google` body `{ idToken: string }` -> `200 AuthResponse`
- `POST /auth/apple` body `{ idToken: string, name?: string }` -> `200 AuthResponse`
- `POST /auth/email/register` body `{ email: string, password: string, name: string }` -> `200 AuthResponse`
- `POST /auth/email/login` body `{ email: string, password: string }` -> `200 AuthResponse`
- `POST /auth/refresh` body `{ refreshToken: string }` -> `200 AuthResponse`
- `POST /auth/logout` body `{ refreshToken: string }` -> `204`
- `GET /auth/me` (Bearer) -> `200 { user: AuthUser }`
- Tipos: `AuthResponse = { accessToken: string; refreshToken: string; expiresIn: number; user: AuthUser }`; `AuthUser = { id: string; email: string; name: string; avatarUrl?: string; provider: 'google' | 'apple' | 'email' }`.
- Erro JSON: `{ error: { code: string; message: string } }`. Na UI, mostre `err.error?.error?.message` com type guard seguro (fallback `'Falha ao entrar. Tente novamente.'`).

ARQUIVOS A CRIAR (caminhos relativos a `app/src/app/`):
- `core/auth/auth.model.ts`: tipos `AuthUser`, `AuthResponse`, `AuthTokens` (`accessToken`, `refreshToken`).
- `core/auth/auth.config.ts`: `export interface AuthConfig { googleClientId: string; appleClientId: string; appleRedirectUri: string }` e `export const AUTH_CONFIG = new InjectionToken<AuthConfig>('AUTH_CONFIG', { factory: () => ({ googleClientId: '', appleClientId: '', appleRedirectUri: window.location.origin }) })`.
- `core/auth/oauth-loader.ts`: carregamento sob demanda de scripts (`https://accounts.google.com/gsi/client` e `https://appleid.cdn-apple.com/appleauth/static/jsapi/appleid/1/en_US/appleid.auth.js`) com Promise cacheada por script (não duplicar `<script>` no DOM; rejeitar se `onerror`). Declare interfaces mínimas para os objetos globais (`google.accounts.id`, `AppleID.auth`) sem usar `any` (leitura via `window` estendido com interface ou cast para interface local, nunca `any`). Exporte funções `loadGoogleIdentity(): Promise<GoogleIdApi>` e `loadAppleAuth(): Promise<AppleAuthApi>` (tipos exportados para facilitar mock nos testes).
- `core/auth/auth.service.ts`: `@Service() export class AuthService`.
  - Signals: `private readonly userState = signal<AuthUser | null>(null)`, `readonly user = this.userState.asReadonly()`, `readonly isAuthenticated = computed(() => this.userState() !== null)`, `private readonly initializingState = signal(false)` e `readonly initializing = this.initializingState.asReadonly()`. Exponha `getAccessToken(): string | null` (lê token salvo em memória/localStorage).
  - Tokens no `localStorage` sob chave `STORAGE_KEYS.authTokens` (valor JSON `{ accessToken, refreshToken }`). Métodos privados `saveTokens`, `clearTokens`, `getStoredTokens` usando try/catch em JSON.parse.
  - `constructor` chama `restoreSession()`: se houver `refreshToken` salvo, `initializingState.set(true)` e chama `refresh()`; sempre finaliza `initializingState.set(false)` em `finally`. Sem refresh salvo, `initializing` inicia `false` e não faz HTTP.
  - Métodos retornando Promise: `loginWithEmail(email, password)`, `registerWithEmail(email, password, name)`, `loginWithGoogle(idToken: string)`, `loginWithApple(idToken: string, name?: string)`, `logout(): Promise<void>` (chama `/auth/logout` best-effort com try/catch e sempre limpa localStorage + `userState.set(null)`), `refresh(): Promise<string>` (retorna novo `accessToken`; single-flight: se já houver refresh em andamento, retorna a MESMA Promise compartilhada para evitar rotação duplicada concorrente no backend).
  - Use `firstValueFrom(this.http.post<AuthResponse>(...))` do `HttpClient` (`inject(HttpClient)`). Toda falha de autenticação limpa tokens e `userState`.
- `core/auth/auth.interceptor.ts`: `export const authInterceptor: HttpInterceptorFn = ...`.
  - Rotas públicas sem Bearer: `/auth/google`, `/auth/apple`, `/auth/email/register`, `/auth/email/login`, `/auth/refresh`.
  - Demais URLs começando com `/auth/`: anexa `Authorization: Bearer <accessToken>` se houver token via `auth.getAccessToken()`.
  - Em `401` (`catchError` + `HttpErrorResponse`) em rota protegida: garanta no máximo 1 retry por request usando `HttpContextToken<boolean>` (`RETRIED`), chame `auth.refresh()` e reenvie `req` com novo Bearer (`from(...)`/`switchMap` do RxJS); se `refresh()` rejeitar, limpe sessão local e propague o erro.
- `features/login/login.ts`, `login.html`, `login.css`:
  - Componente `Login` com `selector: 'app-login'`, `templateUrl: './login.html'`, `styleUrl: './login.css'`.
  - Signal `mode = signal<'login' | 'register'>('login')`; model Signal Form `{ email: '', password: '', name: '' }` com `email` (`required`, `email`), `password` (`required`, `minLength(8)` usando validadores de `@angular/forms/signals`), e `validate` no schema exigindo `name.trim().length > 0` quando `mode() === 'register'`. Container do botão Google via `viewChild<ElementRef<HTMLDivElement>>`.
  - Ao inicializar (ou via `effect` para integração imperativa externa): se `googleClientId` configurado, carrega GIS, chama `google.accounts.id.initialize({ client_id, callback: (resp) => { void this.onGoogleCredential(resp.credential); } })` e `google.accounts.id.renderButton(el, { theme: 'outline', size: 'large', width: 280 })`. Se vazio, botão "Continuar com Google" desabilitado com nota curta "Configure googleClientId para ativar".
  - Botão Apple (`type="button"`): se `appleClientId` configurado, carrega Apple JS, chama `AppleID.auth.init({ clientId, scope: 'name email', redirectURI, usePopup: true })` (guardado por flag para init único), `signIn()` -> extrai `auth.id_token` e nome de `user?.name` (`givenName`/`familyName`) se presente -> chama `auth.loginWithApple`. Se vazio, botão desabilitado com nota curta.
  - Form Signal Form para e-mail/senha/nome + botão `type="button"` alternando `login`/`register`. Em submit válido, chama `loginWithEmail` ou `registerWithEmail`. Capture erro no `action` em signal privado `errorMessage` (exponha readonly) e retorne `undefined` tanto em sucesso quanto em erro tratado (sem lançar exceção não tratada).
- `features/login/login.spec.ts` e `core/auth/auth.service.spec.ts`: Vitest + TestBed (`provideHttpClient()`, `provideHttpClientTesting()`), `localStorage.clear()` em `beforeEach`, sem `toBeFalse` (use `toBe(false)`). Cubra: login e-mail feliz salva tokens e seta user, 401 exibe mensagem sem salvar tokens, senha < 8 inválida não chama HTTP, interceptor anexa Bearer e faz refresh single-flight em 401, `restoreSession` sem token não faz HTTP.

ARQUIVOS A EDITAR (somente estes, além dos novos acima):
- `app/src/app/core/constants/storage-keys.ts`: adicionar `authTokens: 'futebas.auth.tokens.v1'` ao objeto `STORAGE_KEYS`.
- `app/src/app/app.config.ts`: adicionar `provideHttpClient(withInterceptors([authInterceptor]))` aos providers. Manter `provideServiceWorker` existente. NÃO adicionar `provideRouter`.
- `app/src/app/app.ts` e `app/src/app/app.html`: injetar `AuthService` em `App` (`protected readonly auth = inject(AuthService)`), importar `Login` em `imports` de `App`, e alterar a cadeia de renderização para: `@if (auth.initializing()) { } @else if (!auth.isAuthenticated()) { <app-login/> } @else if (!onboarding.completed()) { <app-onboarding/> } @else { <app-shell/> }` (mantendo o splash existente e `<app-overlays/>`, sem piscar login durante `initializing()`, com HTML balanceado).
- `app/angular.json`: em `projects.futebas.architect.serve`, adicionar `"options": { "proxyConfig": "proxy.conf.json" }` preservando `configurations` e `defaultConfiguration` existentes.
- `app/proxy.conf.json` (novo): `{ "/auth": { "target": "http://localhost:8080", "secure": false, "changeOrigin": true } }`.

VERIFICAÇÃO OBRIGATÓRIA (em `app/`, com Node 22 — rode `source ~/.nvm/nvm.sh && nvm use` se `node -v` não for v22):
- `npm run build` (deve passar; CSS `login.css` < 4 kB).
- `npm run test:run` (todos os testes passam, incluindo os existentes).

RESPOSTA FINAL CURTA (sem colar código completo, máximo 12 linhas): liste arquivos criados/editados, resultado exato dos 2 comandos e limitações conhecidas (ex.: OAuth real exige Client IDs).
