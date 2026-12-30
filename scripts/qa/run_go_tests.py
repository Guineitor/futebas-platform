#!/usr/bin/env python3
import argparse
import json
import re
import subprocess
import time
from pathlib import Path


def sh(cmd, **kw):
    return subprocess.run(cmd, capture_output=True, text=True, **kw)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--pg-container", required=True)
    ap.add_argument("--project", required=True)
    ap.add_argument("--pg-host-port", required=True)
    ap.add_argument("--gateway-dir", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--log-out", required=True)
    args = ap.parse_args()

    assert args.project.startswith("futebas-qa-")
    label = sh(["docker", "inspect", "-f", '{{ index .Config.Labels "com.docker.compose.project" }}', args.pg_container]).stdout.strip()
    if label != args.project or not label.startswith("futebas-qa-"):
        print(f"Recusando TEST_DATABASE_URL: container project={label} != {args.project}")
        return 2

    db_name = "futebas_gotest_qa"
    assert re.fullmatch(r"futebas_gotest_qa", db_name)
    sh(["docker", "exec", "-i", args.pg_container, "psql", "-U", "futebas", "-d", "postgres", "-v", "ON_ERROR_STOP=1", "-c", f'DROP DATABASE IF EXISTS "{db_name}" WITH (FORCE)'])
    created = sh(["docker", "exec", "-i", args.pg_container, "psql", "-U", "futebas", "-d", "postgres", "-v", "ON_ERROR_STOP=1", "-c", f'CREATE DATABASE "{db_name}"'])
    if created.returncode != 0:
        print("CREATE DATABASE gotest falhou:", created.stderr)
        return 2

    url = f"postgres://futebas:futebas@127.0.0.1:{args.pg_host_port}/{db_name}?sslmode=disable"
    import os
    env = dict(os.environ, TEST_DATABASE_URL=url)
    started = time.time()
    try:
        proc = subprocess.run(["go", "test", "-p", "1", "./...", "-count=1", "-v"], cwd=args.gateway_dir, env=env,
                              capture_output=True, text=True, timeout=1200)
        rc = proc.returncode
        output = proc.stdout + ("\n[stderr]\n" + proc.stderr if proc.stderr else "")
    except subprocess.TimeoutExpired as e:
        rc = 124
        output = (e.stdout or "") + "\nTIMEOUT apos 1200s\n"

    Path(args.log_out).write_text(output, encoding="utf-8")
    duration = time.time() - started
    pass_lines = re.findall(r"^--- PASS: (\S+)", output, flags=re.M)
    skip_lines = re.findall(r"^--- SKIP: (\S+)", output, flags=re.M)
    fail_lines = re.findall(r"^--- FAIL: (\S+)", output, flags=re.M)

    required_sql_tests = [
        "TestLote5Migration004IntegracaoPostgres",
        "TestPaymentMigration003IntegracaoPostgres",
        "TestExternalsCreateSyncSQLPostgres",
        "TestExternalsDeleteEffectsSQLPostgres",
        "TestPgRepositoryIntegration",
        "TestSchedulePostgresIntegration",
        "TestPgRateioSomaExataConcorrenteEIsolamentoContabil",
        "TestPG_SettleConcorrenteEReverse",
        "TestPgAvulsosFluxoCompletoIsolamentoESnapshot",
        "TestPgConcurrentUpsertIsolationAndAccounting",
        "TestPgGetPurePostIdempotentAndFullCycle",
    ]
    # Subtestes tambem podem existir; checar linha --- PASS: exata ou prefixo nome/sub
    passed_set = set(pass_lines)
    missing = [t for t in required_sql_tests if not any(p == t or p.startswith(t + "/") for p in passed_set)]
    skipped_required = [t for t in required_sql_tests if any(s == t or s.startswith(t + "/") for s in skip_lines)]
    sql_proof_ok = not missing and not skipped_required and "TEST_DATABASE_URL" not in "".join(
        block for block in output.split("=== RUN") if "--- SKIP:" in block
    )
    sql_packages_ok = re.findall(r"^ok\s+\S+", output, flags=re.M)
    summary = {
        "exitCode": rc, "goTestPassed": rc == 0, "durationSec": round(duration, 2),
        "passedTestLines": len(pass_lines), "skippedTestLines": len(skip_lines), "failedTestLines": len(fail_lines),
        "failedTests": fail_lines, "skippedTests": skip_lines[:50], "okPackages": len(sql_packages_ok),
        "requiredSqlTestsChecked": len(required_sql_tests), "missingRequiredSqlTests": missing,
        "skippedRequiredSqlTests": skipped_required, "sqlProofOk": sql_proof_ok,
    }
    payload = {"suite": "go_test", "status": "passed" if rc == 0 and sql_proof_ok else "failed", "testDatabase": db_name,
               "pgHostPort": int(args.pg_host_port), "command": "TEST_DATABASE_URL=<postgres QA efemero> go test -p 1 ./... -count=1 -v",
               "summary": summary, "checks": [
                   {"id": "GO_TEST_SUITE_EXIT_0", "story": "Go-SQL", "title": "go test -p 1 ./... -count=1 passa contra Postgres QA",
                    "category": "regressao", "status": "passed" if rc == 0 else "failed", "expected": "exitCode 0",
                    "actual": {"exitCode": rc, "failedTests": fail_lines[:30]}, "evidence": {"okPackages": len(sql_packages_ok)}, "notes": ""},
                   {"id": "GO_TEST_SQL_NOT_SKIPPED", "story": "Go-SQL", "title": "Testes SQL de integração executados e não pulados",
                    "category": "regressao", "status": "passed" if sql_proof_ok else "failed", "expected": "11 testes SQL representativos PASS e 0 SKIP por TEST_DATABASE_URL",
                    "actual": {"missing": missing, "skippedRequired": skipped_required, "totalSkipLines": len(skip_lines)},
                    "evidence": {"required": required_sql_tests}, "notes": "TEST_DATABASE_URL apontava para futebas_gotest_qa no container postgres do projeto QA."},
               ], "logFile": str(Path(args.log_out).resolve())}
    Path(args.out).write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print("[go-test]", json.dumps(summary, ensure_ascii=False), flush=True)
    sh(["docker", "exec", "-i", args.pg_container, "psql", "-U", "futebas", "-d", "postgres", "-c", f'DROP DATABASE IF EXISTS "{db_name}" WITH (FORCE)'])
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
