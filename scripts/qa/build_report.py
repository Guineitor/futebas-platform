#!/usr/bin/env python3
import argparse
import json
from datetime import datetime, timezone
from pathlib import Path


def load_json(p):
    path = Path(p)
    if not path.exists():
        return None
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except Exception as e:
        return {"suite": path.stem, "fatalError": f"JSON invalido: {e}"}


def short(v, limit=360):
    s = json.dumps(v, ensure_ascii=False) if not isinstance(v, str) else v
    s = " ".join(s.split())
    return s if len(s) <= limit else s[: limit - 3] + "..."


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out-dir", required=True)
    ap.add_argument("--run-id", required=True)
    ap.add_argument("--project", required=True)
    ap.add_argument("--duration-sec", type=float, required=True)
    ap.add_argument("--gateway-url", default="")
    ap.add_argument("--angular-url", default="")
    ap.add_argument("--infra-error", action="append", default=[])
    args = ap.parse_args()

    out = Path(args.out_dir)
    run_dir = out / "runs" / args.run_id
    run_dir.mkdir(parents=True, exist_ok=True)

    files = {
        "smoke_gateway_direct": out / "smoke_gateway_direct.json",
        "smoke_angular_proxy": out / "smoke_angular_proxy.json",
        "migration_upgrade": out / "migration_upgrade.json",
        "go_test": out / "go_test.json",
        "e2e_browser": out / "e2e_browser.json",
    }
    raw_dir = run_dir / "raw"
    raw_dir.mkdir(parents=True, exist_ok=True)
    suites = {}
    flat = []
    totals = {"total": 0, "passed": 0, "bug_reproduced": 0, "failed": 0, "failed_infra": 0, "skipped": 0}
    suite_metas = {}

    for key, fpath in files.items():
        data = load_json(fpath)
        if data is not None:
            (raw_dir / fpath.name).write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        else:
            args.infra_error.append(f"Relatorio ausente da suite {key}")
        suites[key] = data
        items = data.get("checks", []) if isinstance(data, dict) else []
        s = {k: 0 for k in ("passed", "bug_reproduced", "failed", "failed_infra", "skipped")}
        for item in items:
            st = item.get("status", "failed")
            s[st] = s.get(st, 0) + 1
            row = dict(item)
            row["suite"] = f"{key} ({data.get('label', '')})" if key.startswith("smoke") else key
            flat.append(row)
        s["total"] = len(items)
        for st_name in s:
            if st_name != "total":
                totals[st_name] = totals.get(st_name, 0) + s[st_name]
        totals["total"] += s["total"]
    for key in files:
        data = suites.get(key)
        items = data.get("checks", []) if isinstance(data, dict) else []
        ss = {k: sum(1 for x in items if x.get("status") == k) for k in ("passed", "bug_reproduced", "failed", "failed_infra", "skipped")}
        ss["total"] = len(items)
        m = {"summary": ss, "status": (data or {}).get("status") if data else "missing"}
        if key == "go_test" and data:
            m["goSummary"] = data.get("summary")
        if key == "e2e_browser" and data:
            nc = data.get("networkAndConsole", {})
            m["networkAndConsoleCounts"] = {
                "consoleErrors": nc.get("consoleErrorCount", 0), "expectedConsoleErrors": nc.get("expectedConsoleErrorCount", 0), "pageErrors": nc.get("pageErrorCount", 0),
                "unexpectedHttpErrors": nc.get("unexpectedHttpErrorCount", 0), "expectedAuthHttpErrors": nc.get("expectedAuthHttpErrorCount", 0),
            }
            m["consoleErrorsSample"] = nc.get("consoleErrors", [])[:15]
            m["pageErrors"] = nc.get("pageErrors", [])
            m["httpErrorsSample"] = nc.get("httpErrors", [])[:20]
            m["fatalError"] = data.get("fatalError")
        if key == "migration_upgrade" and data:
            m["fatalError"] = data.get("fatalError")
        suite_metas[key] = m

    infra_failed = bool(args.infra_error) or totals["failed_infra"] > 0
    result = {
        "generatedAt": datetime.now(timezone.utc).isoformat(),
        "project": args.project,
        "runId": args.run_id,
        "durationSec": round(args.duration_sec, 2),
        "urls": {"gateway": args.gateway_url, "angular": args.angular_url},
        "infraFailed": infra_failed,
        "infraErrors": args.infra_error,
        "totals": totals,
        "suites": suite_metas,
        "items": flat,
    }
    (out / "results.json").write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    (run_dir / "results.json").write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    lines = [
        "# Relatório de Integração Full-Stack — Futebas QA", "",
        f"- Projeto Compose isolado: `{args.project}`",
        f"- Execução (runId): `{args.run_id}`",
        f"- Duração total do harness: **{args.duration_sec:.1f}s**",
        f"- URLs QA (efêmeras): gateway `{args.gateway_url}`, Angular `{args.angular_url}` (o stack do usuário nas portas padrão não foi tocado)",
        f"- Resultado de infraestrutura: **{'FALHOU' if infra_failed else 'OK'}**",
        f"- Totais consolidados: **{totals['passed']} passed**, **{totals['bug_reproduced']} bug_reproduced**, **{totals['failed']} failed**, **{totals['failed_infra']} failed_infra**, **{totals['skipped']} skipped** (total {totals['total']}).",
        "- Política de exit code: 0 quando stack subiu, todas as suítes rodaram e relatórios foram gravados (bugs não abortam); `--strict` retorna 1 se houver bugs.", "",
        "## Resumo por suíte", "",
        "| Suíte | Status | Passed | Bug reproduzido | Failed | Failed infra | Total |",
        "|---|---|---:|---:|---:|---:|---:|",
    ]
    for key, m in suite_metas.items():
        s = m["summary"]
        lines.append(f"| {key} | {m['status']} | {s.get('passed',0)} | {s.get('bug_reproduced',0)} | {s.get('failed',0)} | {s.get('failed_infra',0)} | {s.get('total',0)} |")

    if args.infra_error:
        lines += ["", "## Erros de infraestrutura/fases", ""] + [f"- {e}" for e in args.infra_error]

    gs = next((m.get("goSummary") for m in [suite_metas["go_test"]] if m.get("goSummary")), None)
    if gs:
        lines += ["", "## Go tests com Postgres QA (`futebas_gotest_qa`)", "",
                  f"- Comando: `go test -p 1 ./... -count=1 -v` (exit code `{gs['exitCode']}`, duração {gs['durationSec']}s).",
                  f"- Linhas `--- PASS`: {gs['passedTestLines']} | `--- FAIL`: {gs['failedTestLines']} | `--- SKIP`: {gs['skippedTestLines']}.",
                  f"- Prova de SQL não pulado: **{gs['sqlProofOk']}** ({gs['requiredSqlTestsChecked']} testes SQL representativos exigidos; ausentes: `{gs['missingRequiredSqlTests']}`; pulados: `{gs['skippedRequiredSqlTests']}`).",
                  f"- Pacotes `ok`: {gs['okPackages']}."]
    else:
        lines += ["", "## Go tests", "", "- Resultado `go_test.json` ausente ou inválido."]

    up = suites.get("migration_upgrade")
    lines += ["", "## Upgrade de schema pré-004 → 004", ""]
    if up:
        lines.append(f"- Banco descartável `{up.get('database')}` com SQL 001–003 real + dados legados; processo gateway separado subiu e reaplicou 004 no restart. Status: `{up.get('status')}` ({short(up.get('summary'))}).")
        if up.get("fatalError"):
            lines.append(f"- Erro fatal: `{up['fatalError']}`.")
    else:
        lines.append("- Relatório de upgrade ausente.")

    if "e2e_browser" in suite_metas:
        nc = suite_metas["e2e_browser"].get("networkAndConsoleCounts", {})
        lines += ["", "## Telemetria de browser (E2E)", "",
                  f"- console.error inesperados: {nc.get('consoleErrors', 0)} (401 intencionais capturados separadamente: {nc.get('expectedConsoleErrors', 0)}) | pageerror: {nc.get('pageErrors', 0)} | HTTP >= 400 inesperados: {nc.get('unexpectedHttpErrors', 0)} (401 esperados no teste de interceptor: {nc.get('expectedAuthHttpErrors', 0)}).",
                  "- Script externo do Google Identity Services isolado com stub local no-op; testes de e-mail usam UI real. GSI fora de escopo.",
                  "- Para testar fluxos de tesoureira, uma 2ª conta foi promovida via `PATCH /api/teams/{id}/members/{userId}/role` pela API porque nenhum componente Angular chama `updateMemberRole` (contorno explícito, também reproduzido como lacuna de UI)."]

    scope_items = [x for x in flat if x.get("category") == "scope_question" and x.get("status") == "passed"]
    if scope_items:
        lines += ["", "## Questões de escopo / decisões documentadas observadas (passaram conforme spec, mas exigem atenção de produto)", ""]
        seen_scope = set()
        for x in scope_items:
            key = x.get("id", x.get("title"))
            if key in seen_scope:
                continue
            seen_scope.add(key)
            lines.append(f"- **{key}**: {short(x.get('actual'), 320)} — {short(x.get('notes'), 260)}")

    bugs = [x for x in flat if x.get("status") in ("bug_reproduced", "failed", "failed_infra")]
    lines += ["", "## Bugs reproduzidos e falhas detalhados", ""]
    if not bugs:
        lines.append("Nenhum bug reproduzido ou falha marcada.")
    for x in bugs:
        lines.append(f"### [{x.get('status')}] {x['suite']} — {x.get('id', x.get('story'))}: {x.get('title', x.get('check', ''))}")
        lines.append(f"- Categoria: `{x.get('category', 'e2e')}` | História: `{x.get('story', '')}`")
        lines.append(f"- Esperado: `{short(x.get('expected'), 240)}`")
        lines.append(f"- Atual: `{short(x.get('actual'), 420)}`")
        lines.append(f"- Evidência: `{short(x.get('evidence'), 420)}`")
        if x.get("screenshot"):
            lines.append(f"- Screenshot: `{x['screenshot']}`")
        if x.get("notes"):
            lines.append(f"- Notas: {x['notes']}")
        lines.append("")

    (out / "summary.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
    (run_dir / "summary.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(json.dumps({"infraFailed": infra_failed, "totals": totals, "outDir": str(out)}, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
