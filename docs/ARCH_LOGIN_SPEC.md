# Especificação de Arquitetura — Login Futebas

## 1. Sequência dos 7 fluxos

- **Google**: GIS (`renderButton`) emite ID token no Angular → `POST /auth/google` `{idToken}` → se `GOOGLE_CLIENT_ID` vazio retorna `503 AUTH_PROVIDER_DISABLED` → Service valida assinatura JWKS Google (cache `keyfunc/v3` em memória), `iss` (`accounts.google.com` ou `https://accounts.google.com`), `aud` e `exp` (falha: `400 INVALID_PROVIDER_TOKEN`) → Store busca/cria usuário `provider='google'`, `provider_id=sub`, `avatar_url=picture` → `IssuePair`, grava `refresh_tokens(jti, user_id, expires_at)` e devolve `200 AuthResponse`.
- **Apple**: Apple Sign-in JS (`usePopup: true`) emite ID token → `POST /auth/apple` `{idToken, name?}` → se `APPLE_CLIENT_ID` vazio retorna `503 AUTH_PROVIDER_DISABLED` → Service valida JWKS Apple (`https://appleid.apple.com/auth/keys`, cacheada), `iss=https://appleid.apple.com`, `aud`, `exp` (falha: `400 INVALID_PROVIDER_TOKEN`) → Store busca/cria `provider='apple'`, `provider_id=sub` (`name` do body usado só na criação; fallback = prefixo do e-mail ou `""`; `password_hash=NULL`) → `IssuePair` + insert do `jti` → `200 AuthResponse`.
- **Register**: `POST /auth/email/register` `{email,password,name}` → Handler decodifica JSON (inválido: `400 VALIDATION_ERROR`) → normaliza e-mail (`TrimSpace`+`ToLower`), exige e-mail válido e senha >= 8 (`400 WEAK_PASSWORD`) → bcrypt `DefaultCost` → insere `provider='email'`, `provider_id=NULL`, `password_hash` (conflito unique: `409 EMAIL_EXISTS`) → `IssuePair` + persistência do `jti` → `200 AuthResponse`.
- **Login**: `POST /auth/email/login` `{email,password}` → normaliza e-mail → Store busca usuário → conta inexistente, `password_hash IS NULL` (conta OAuth) ou bcrypt inválido retorna o mesmo `401 INVALID_CREDENTIALS` com mensagem genérica → válido: `IssuePair`, insere novo `jti` em `refresh_tokens` e devolve `200 AuthResponse`.
- **Refresh (rotação)**: `POST /auth/refresh` `{refreshToken}` → `ValidateRefresh` (assinatura HS256, `type="refresh"`, `iss`, `aud`, `exp`) → em transação única no Postgres confere `jti` com `revoked_at IS NULL` e `expires_at > now()` (com lock/condição atômica), marca `revoked_at` do antigo e insere o novo `jti` → `IssuePair` e commit → `200 AuthResponse`; qualquer falha (`jti` revogado, expirado, inexistente ou JWT inválido) faz rollback e retorna `401 INVALID_REFRESH_TOKEN`.
- **Logout**: `POST /auth/logout` `{refreshToken}` → body malformado retorna `400 VALIDATION_ERROR` → com assinatura/tipo válidos (mesmo se `exp` passou) marca `revoked_at` do `jti` se ainda nulo → devolve `204` sempre idempotente (token já revogado/inexistente também retorna `204`).
- **Restore de sessão + 401 single-flight**: na inicialização `AuthService.initializing` começa `true` se houver tokens em `localStorage` (`STORAGE_KEYS.authTokens`, `{accessToken, refreshToken}`); com `refreshToken` chama `POST /auth/refresh`, salva o novo par em sucesso ou limpa storage em falha e termina com `initializing=false` (sem token inicial, `initializing` já é `false`). Interceptor adiciona `Authorization: Bearer` nas chamadas da API exceto em `/auth/google`, `/auth/apple`, `/auth/email/register`, `/auth/email/login` e `/auth/refresh`; ao receber `401` fora dessas rotas chama `AuthService.refresh()` com Promise compartilhada (single-flight), repete a request original **1 vez** com o novo access e, se o refresh falhar, limpa tokens localmente. Em `app.html`: splash enquanto `initializing()`, senão `<app-login/>` se `!isAuthenticated()`, senão `Onboarding`/`AppShell` — sem `provideRouter`.

### Forma das respostas
- `AuthResponse` (`200`): `{accessToken, refreshToken, expiresIn: 900, user: {id, email, name, avatarUrl?, provider}}` (`provider` em `'google'|'apple'|'email'`; `avatarUrl` omitido ou vazio).
- `GET /auth/me` protegido por `AuthMiddleware` → `200 {user}` (`AuthUser`).
- Erro padrão: `{error:{code,message}}`, com `message` curta e segura em PT-BR.

## 2. Claims JWT e ciclo de vida

| Campo | Access (`15 min`) | Refresh (`7 d`) |
|---|---|---|
| `sub` | UUID do usuário | UUID do usuário |
| `type` | `"access"` | `"refresh"` |
| `email`, `name` | presentes | omitidos |
| `jti` (`claims.ID`) | omitido | hex de 16 bytes de `crypto/rand` (32 chars) |
| `iss` / `aud` | `JWT_ISSUER` / `JWT_AUDIENCE` | iguais ao access |
| `iat` / `exp` | emissão / `now+15m` | emissão / `now+7d` |

- Assinatura HS256 com chave `JWT_SECRET` (>= 32 bytes); parser exige `jwt.WithValidMethods([]string{"HS256"})`, `iss`, `aud` e `exp`.
- Access é stateless e expira em 15 min; refresh só é aceito se JWT válido **e** `jti` ativo/não expirado em `refresh_tokens` (ou revogado via logout).
- Ciclo: emissão grava `jti` + `expires_at` → rotação troca atomicamente `jti` antigo pelo novo → logout/reuso revoga ou rejeita sem reemitir.

## 3. Tabela de responsabilidades

| Camada / pacote | Responsabilidade | Não faz |
|---|---|---|
| Angular `AuthService` | Estado com signals privados (`isAuthenticated`, `initializing`, `user`) + leitura readonly; login Google/Apple/e-mail, `refresh()` single-flight, logout local e remoto, `restoreSession()`, persistência JSON em `localStorage` | Validar assinaturas JWT |
| Angular `authInterceptor` | Bearer fora das rotas públicas; tratar `401` com 1 refresh compartilhado e 1 retry; limpar sessão se refresh falhar | Reenviar infinitamente |
| Angular `Login` | UI em `features/login/` (Signal Forms, `@Service()` injetado via `inject()`, sem `any`); aciona SDKs GIS/Apple e métodos do `AuthService` | Guardar tokens fora do `AuthService` |
| Handler HTTP (`internal/auth/handler.go`) | ServeMux Go 1.22 (`"POST /auth/..."`, `"GET /auth/me"`), decode/encode JSON, validação sintática básica, mapeamento de erros sentinelas para status/`code` exatos | Regras de negócio, SQL ou bcrypt |
| Service / Store pgx (`service.go`) | Validação OAuth JWKS (`keyfunc/v3` cacheado), bcrypt, normalização de e-mail, usuários via `pgxpool`, transações de refresh/logout, chamadas a `token.Manager` | HTTP status ou headers |
| Middleware (`middleware.go`) | `AuthMiddleware` extrai `Authorization: Bearer`, chama `ValidateAccess` (falha: `401 UNAUTHORIZED`) e grava `claims.Subject` no contexto; `UserIDFromContext` recupera | Buscar usuário no banco a cada request |
| `internal/token` (puro, sem HTTP/DB) | `NewManager(secret, issuer, audience)`, `NewManagerFromEnv()`, `IssuePair(userID,email,name) (Pair,error)`, `ValidateAccess(raw) (*Claims,error)`, `ValidateRefresh(raw) (*Claims,error)`; constantes `AccessTTL`, `RefreshTTL`, `TypeAccess`, `TypeRefresh`; tipos `Claims`, `Pair` e `ErrInvalidToken` | Ler `localStorage`, consultar Postgres ou fazer revogação |

## 4. Ameaças e mitigações

| Ameaça | Mitigação |
|---|---|
| XSS / roubo de tokens em `localStorage` | Templates Angular escapam por padrão (sem `innerHTML` inseguro); access de vida curta (15 min); refresh com rotação e revogação limita janela de abuso |
| Replay de refresh roubado | Rotação atômica com `jti` persistido; após a primeira troca o `jti` antigo tem `revoked_at` e replay recebe `401 INVALID_REFRESH_TOKEN` |
| Enumeração de e-mail | Login por senha retorna sempre `401 INVALID_CREDENTIALS` com mensagem genérica para e-mail inexistente, senha errada ou conta OAuth (`409 EMAIL_EXISTS` fica restrito ao contrato de register) |
| Conta OAuth autenticada por senha | Contas OAuth têm `password_hash NULL`; login por senha rejeita `password_hash IS NULL` e só OAuth JWKS válido autentica esse provedor |
| Confusão de algoritmo JWT (`alg confusion`) | `jwt.WithValidMethods([]string{"HS256"})`, chave simétrica >= 32 bytes, validação obrigatória de `iss`, `aud`, `exp` e checagem explícita de `type` |

## 5. Checklist de variáveis de ambiente

- `JWT_SECRET` — obrigatória, >= 32 bytes; boot falha sem ela (nunca commitar valor real).
- `JWT_ISSUER` — opcional, default `futebas-gateway`.
- `JWT_AUDIENCE` — opcional, default `futebas-app`.
- `DATABASE_URL` — default local `postgres://futebas:futebas@localhost:5432/futebas?sslmode=disable`; pool `pgx/v5` e DDL `//go:embed` idempotente aplicado no boot.
- `GOOGLE_CLIENT_ID` — Client ID OAuth Google; vazio desativa provider (`503 AUTH_PROVIDER_DISABLED`).
- `APPLE_CLIENT_ID` — Services ID Apple (ex.: `com.futebas.web`); vazio desativa provider (`503 AUTH_PROVIDER_DISABLED`).
- `PORT` — porta HTTP do gateway, default `8080`.
- `CORS_ALLOWED_ORIGIN` — vazio por padrão (sem headers CORS; em dev proxy `/auth` do Angular para `localhost:8080`); se preenchido, envia apenas essa origin exata, nunca `*`.
