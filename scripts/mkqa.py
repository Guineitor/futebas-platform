#!/usr/bin/env python3
"""Gera prompt padronizado de QA isolado (qa-reviewer) com portao de integracao Docker rebuildado.

Uso:
  python3 scripts/mkqa.py <ID> <arquivo-issue.md> <go|fe|full> [opcoes]

Opcoes:
  --worktree NOME       Nome/caminho da worktree revisada (padrao: diretorio atual)
  --out-dir DIR         Diretorio de saida do .md (padrao: /tmp/qa-prompts)
  --test-db-url URL     TEST_DATABASE_URL para go test (ou env TEST_DATABASE_URL)
  --integration         Forca portao de integracao Docker (default: ligado p/ go/full, desligado p/ fe)
  --no-integration      Desliga portao de integracao Docker
  --p3 ARQUIVO.md       Verifica correcao de issue P3 absorvida
  --check-backlog       Exige checar secao do ID em docs/mvp/BACKLOG.md (auto p/ IDs FUT-*)
  --extra TEXTO         Requisitos extras de verificacao
"""
import argparse
import os
from pathlib import Path
import shlex

p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
p.add_argument('issue_id')
p.add_argument('issue_file')
p.add_argument('kind', choices=['go', 'fe', 'full'])
p.add_argument('--worktree', default=Path.cwd().name)
p.add_argument('--out-dir', default='/tmp/qa-prompts')
p.add_argument('--test-db-url', default=os.environ.get('TEST_DATABASE_URL', ''))
p.add_argument('--p3', default='')
p.add_argument('--check-backlog', action='store_true')
p.add_argument('--extra', default='')
flags = p.add_mutually_exclusive_group()
flags.add_argument('--integration', action='store_true')
flags.add_argument('--no-integration', action='store_true')
args = p.parse_args()

issue_name = Path(args.issue_file).name
worktree = args.worktree
slug = ''.join(c.lower() if c.isalnum() or c in '-_' else '-' for c in f'{worktree}-{args.issue_id}').strip('-')
check_backlog = args.check_backlog or args.issue_id.upper().startswith('FUT-')

integration = (args.kind in ('go', 'full'))
if args.integration:
    integration = True
if args.no_integration:
    integration = False

gate_title = ('OBRIGATORIO nesta issue' if integration
              else 'opcional — avaliar obrigatoriedade conforme diff tocar HTTP/SQL; verificar se --no-integration foi intencional')

steps = []
if args.kind in ('go', 'full'):
    if args.test_db_url:
        db_cmd = f'cd gateway && TEST_DATABASE_URL={shlex.quote(args.test_db_url)} go test -p 1 ./... -count=1'
    else:
        db_cmd = ('criar banco descartavel exclusivo no Postgres do projeto QA (ex.: subir Postgres isolado com '
                  '`docker run -d --name futebas-qa-pg-<suf> -e POSTGRES_USER=futebas -e POSTGRES_PASSWORD=futebas '
                  '-e POSTGRES_DB=futebas_qa -p 127.0.0.1::5432 postgres:16-alpine`, descobrir porta com '
                  '`docker port futebas-qa-pg-<suf> 5432` e remover esse container `-f` ao final) e rodar '
                  '`cd gateway && TEST_DATABASE_URL=<url-esse-banco> go test -p 1 ./... -count=1`')
    steps.append(f'cd gateway && gofmt -l . (vazio), go vet ./... e go build ./... OK; {db_cmd} — confira que testes SQL NAO foram pulados por falta de TEST_DATABASE_URL.')
if args.kind in ('fe', 'full'):
    steps.append('cd app && npm run test:run e cd app && npm run build.')

steps.append(f'''Portao de integracao em containers Docker ({gate_title}):
   - E PROIBIDO usar `docker compose up -d` sem `--build` ou `docker compose restart` como evidencia (o gateway e compilado dentro da imagem e `restart` reutiliza binario velho).
   - Motivo quando desligado: parametro `--no-integration` informado por quem gerou este prompt (conferir se diff realmente nao toca contrato HTTP/SQL).
   - Nunca rode `docker compose down -v`, `stop` ou `restart` no projeto padrao `futebas-new-app` nem em portas 4200/8080/5432 do usuario.
   - Execute da raiz da worktree: `./scripts/qa-integration.sh --project futebas-qa-{slug}` (o script constroi a imagem nova do gateway, sobe Postgres+Gateway+Angular em projeto isolado `futebas-qa-*` com portas efemeras, valida migrations do projeto, roda smoke HTTP no gateway container e pelo proxy Angular, preflight CORS e E2E browser).
   - Se o diff for de backend/API estreito, tambem vale rodar smoke HTTP pontual contra o gateway do projeto `futebas-qa-{slug}` cobrindo os endpoints da issue (incluindo `OPTIONS` preflight quando houver POST/PATCH/DELETE).
   - Leia o resumo/JSON gerado (informado no stdout do script). Se o harness reproduzir bug que viola AC/contrato da issue, ou se o portao obrigatorio nao puder ser executado, NAO emita `PARECER: APROVADO` sem declarar a falha como P1 (para bug que viola AC/contrato) e veredito `PARECER: BLOQUEADO (P0/P1)`.''')

numbered = []
for i, s in enumerate(steps, start=4):
    numbered.append(f'{i}. Rode na worktree {worktree}: {s}')

n = len(numbered) + 4
extra_blocks = []
if args.p3:
    extra_blocks.append(f'{n}. Verificar explicitamente se o P3 absorvido descrito em `{args.p3}` esta corrigido neste diff (obrigatorio; se nao estiver, e P1/P0 bloqueante).')
    n += 1
if args.extra:
    extra_blocks.append(f'{n}. {args.extra}')

backlog_line = f'\n- Secao `{args.issue_id}` em `docs/mvp/BACKLOG.md` (história e critérios de aceite)' if check_backlog else ''

text = f'''Revisão de QA isolada da branch atual (worktree `{worktree}`), SEM editar arquivos e SEM commitar.
Contexto mínimo de leitura (não varra o repo):
- `docs/arch/issues/{issue_name}` (escopo, regras invioláveis, arquivos permitidos e critérios de aceite){backlog_line}
- Diff: `git diff main...HEAD`, `git log --oneline main..HEAD`, `git status --porcelain`.

Verifique via Bash/Read/Grep:
1. Arquivos alterados estão dentro dos permitidos no prompt da issue (`app/node_modules` symlink não versionado é normal; se versionado, é P0).
2. Todos os critérios de aceite da história e regras invioláveis (Go 1.27 em `gateway/` ou Angular 22 zoneless em `app/`, sem `any`/`ngModel`, RBAC real `presidente`/`tesoureira`/`membro`, contrato `docs/arch/openapi-slice1.yaml` e isolamento de tarefa/saldo quando aplicável) foram atendidos de fato no código.
3. Testes novos cobrem os cenários exigidos (inclusive erros/RBAC) e não foram enfraquecidos/removidos testes antigos para passar.
{chr(10).join(numbered)}
{n+1}. Procure regressões nos consumidores das funções/tipos/rotas alterados (via Grep pontual), colunas SQL ausentes nas migrations e métodos faltantes em CORS.
{n+2}. Reporte TODOS os achados por severidade (P0, P1, P2, P3) com `arquivo:linha` e sugestão curta de correção. Mesmo quando aprovado, liste explicitamente P2/P3 restantes (ou `P2: nenhum` / `P3: nenhum`).
{chr(10).join(extra_blocks)}

Seja objetivo (parecer total <= 45 linhas, citando resultados reais dos comandos e do portao de integracao). Termine obrigatoriamente com a ultima linha exatamente:
`PARECER: APROVADO` (quando nao houver P0/P1 e portao obrigatorio passou) ou `PARECER: BLOQUEADO (P0/P1)`.
'''

out_dir = Path(args.out_dir)
out_dir.mkdir(parents=True, exist_ok=True)
out = out_dir / f'{slug}-qa.md'
out.write_text(text, encoding='utf-8')
print(out)
