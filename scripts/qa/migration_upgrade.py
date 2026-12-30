#!/usr/bin/env python3
import argparse
import base64
import hashlib
import hmac
import json
import re
import subprocess
import time
import urllib.error
import urllib.request
import uuid
from datetime import datetime, timezone
from pathlib import Path


def sh(cmd, input_text=None, timeout=120, check=True):
    p = subprocess.run(cmd, input=input_text, capture_output=True, text=True, timeout=timeout)
    if check and p.returncode != 0:
        raise RuntimeError(f"cmd {cmd[:4]} rc={p.returncode}: {p.stderr.strip()}")
    return p


def psql(pg_container, db, sql=None, file_text=None):
    cmd = ["docker", "exec", "-i", pg_container, "psql", "-U", "futebas", "-d", db, "-v", "ON_ERROR_STOP=1", "-At", "-c", sql] if sql is not None else [
        "docker", "exec", "-i", pg_container, "psql", "-U", "futebas", "-d", db, "-v", "ON_ERROR_STOP=1", "-f", "-"
    ]
    return sh(cmd, input_text=file_text).stdout.strip()


def b64url(raw):
    return base64.urlsafe_b64encode(raw).decode().rstrip("=")


def access_jwt(user_id, email, secret):
    now = int(time.time())
    header = b64url(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
    payload = b64url(json.dumps({
        "sub": user_id, "email": email, "type": "access",
        "iss": "futebas-gateway", "aud": ["futebas-app"], "iat": now, "exp": now + 3600,
    }, separators=(",", ":")).encode())
    sig = b64url(hmac.new(secret.encode(), f"{header}.{payload}".encode(), hashlib.sha256).digest())
    return f"{header}.{payload}.{sig}"


def http_get(url, token=None):
    req = urllib.request.Request(url, headers={"Authorization": f"Bearer {token}"} if token else {})
    try:
        with urllib.request.urlopen(req, timeout=5) as r:
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()
    except Exception as e:
        return 0, str(e)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", required=True)
    ap.add_argument("--pg-container", required=True)
    ap.add_argument("--project", required=True)
    ap.add_argument("--image", required=True)
    ap.add_argument("--jwt-secret", required=True)
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    assert args.project.startswith("futebas-qa-"), args.project
    labels = sh(["docker", "inspect", "-f", '{{ index .Config.Labels "com.docker.compose.project" }}', args.pg_container]).stdout.strip()
    assert labels == args.project and labels.startswith("futebas-qa-"), (labels, args.project)
    assert re.fullmatch(r"[A-Za-z0-9_./:@-]+", args.image), args.image

    suffix = f"{int(time.time())}_{uuid.uuid4().hex[:6]}"
    db_name = f"futebas_upgrade_test_{suffix}"
    cid_name = f"{args.project}-upg-{suffix[-6:]}"
    assert cid_name.startswith("futebas-qa-")
    network = sh(["docker", "inspect", "-f", '{{range $k,$v := .NetworkSettings.Networks}}{{$k}}{{end}}', args.pg_container]).stdout.strip().split()[0]

    root = Path(args.root)
    migrations = [
        root / "gateway/internal/auth/migrations/001_init.sql",
        root / "gateway/internal/team/migrations/002_mvp_slice.sql",
        root / "gateway/internal/team/migrations/003_payment_periodicity.sql",
    ]
    out_path = Path(args.out)
    checks = []
    started = datetime.now(timezone.utc).isoformat()

    def add(name, ok, expected, actual, evidence):
        checks.append({"id": name, "story": "Migration-004-Upgrade", "title": name, "category": "regressao",
                       "status": "passed" if ok else "failed", "expected": expected, "actual": actual,
                       "evidence": evidence, "notes": "Banco legado pré-004 real atualizado por processo gateway isolado."})

    user1, user2 = str(uuid.uuid4()), str(uuid.uuid4())
    team_id, game_id = str(uuid.uuid4()), str(uuid.uuid4())
    email1 = f"pre004.{suffix}@example.com"
    token = access_jwt(user1, email1, args.jwt_secret)
    base_port = None
    container_started = False
    try:
        psql(args.pg_container, "postgres", sql=f'CREATE DATABASE "{db_name}"')
        for mf in migrations:
            psql(args.pg_container, db_name, file_text=mf.read_text(encoding="utf-8"))

        psql(args.pg_container, db_name, sql=(
            f"INSERT INTO users (id,email,name,provider) VALUES ('{user1}','{email1}','Legado Pres','email'), "
            f"('{user2}','membro.{suffix}@example.com','Legado Membro','email');"
            f"INSERT INTO teams (id,name,kind,weekday,start_time,venue_name,rent_amount_cents,welcome_text,invite_code,created_by,payment_frequency,payment_due_day) "
            f"VALUES ('{team_id}','Racha Pre 004','racha_ancora','quarta-feira','20:00','Arena Pre','60000','Bem-vindo','PRE004{suffix[:8]}','{user1}','mensal',15);"
            f"INSERT INTO memberships (team_id,user_id,role) VALUES ('{team_id}','{user1}','presidente'),('{team_id}','{user2}','membro');"
            f"INSERT INTO game_sessions (id,team_id,starts_at,closes_at,venue_name,rent_amount_cents,created_by) "
            f"VALUES ('{game_id}','{team_id}',now()+interval '5 days',now()+interval '3 days','Arena Pre',60000,'{user1}');"
            f"INSERT INTO game_rsvps (game_id,user_id,status,is_first_time) VALUES ('{game_id}','{user2}','confirmed',true);"
            f"INSERT INTO monthly_fees (team_id,reference_month,user_id,amount_cents,status,paid_at,paid_by) "
            f"VALUES ('{team_id}',date_trunc('month',now())::date,'{user2}',30000,'PAID',now(),'{user1}');"
        ))
        pre_counts = psql(args.pg_container, db_name, sql=(
            "SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM memberships),(SELECT count(*) FROM game_sessions),"
            "(SELECT count(*) FROM game_rsvps),(SELECT count(*) FROM monthly_fees WHERE status='PAID')"
        ))

        cmd = [
            "docker", "run", "-d", "--name", cid_name, "--network", network,
            "-p", "127.0.0.1::8080",
            "-e", f"DATABASE_URL=postgres://futebas:futebas@postgres:5432/{db_name}?sslmode=disable",
            "-e", f"JWT_SECRET={args.jwt_secret}", "-e", "CORS_ALLOWED_ORIGIN=http://localhost:4200", "-e", "PORT=8080",
            args.image,
        ]
        sh(cmd)
        container_started = True
        port_out = sh(["docker", "port", cid_name, "8080/tcp"]).stdout.strip().splitlines()[0]
        base_port = port_out.split(":")[-1].strip()
        base_url = f"http://127.0.0.1:{base_port}"

        ready = False
        code_last = 0
        for _ in range(45):
            code_last, _ = http_get(base_url + "/api/teams")
            if code_last == 401:
                ready = True
                break
            time.sleep(2)
        lp = sh(["docker", "logs", cid_name], check=False)
        logs_after_boot = (lp.stdout + lp.stderr)[-4000:]
        add("Gateway com migration 004 sobe sobre DB pré-004", ready, {"unauthHttp": 401, "bootOk": True},
            {"ready": ready, "httpCode": code_last}, {"containerLogs": logs_after_boot[-1800:]})

        st_team, raw_team = http_get(base_url + f"/api/teams/{team_id}", token)
        team_json = json.loads(raw_team) if st_team == 200 else {}
        st_mf, raw_mf = http_get(base_url + f"/api/teams/{team_id}/monthly-fees?month={datetime.now(timezone.utc).strftime('%Y-%m')}", token)
        mf_json = json.loads(raw_mf) if st_mf == 200 else {}
        post_schema = psql(args.pg_container, db_name, sql=(
            "SELECT to_regclass('public.team_externals'),to_regclass('public.game_avulsos'),to_regclass('public.payment_task_settlements'),"
            "(SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='teams' AND column_name='valor_avulso_cents')"
        ))
        post_counts = psql(args.pg_container, db_name, sql=(
            "SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM memberships),(SELECT count(*) FROM game_sessions),"
            "(SELECT count(*) FROM game_rsvps),(SELECT count(*) FROM monthly_fees WHERE status='PAID' AND amount_cents=30000)"
        ))
        rsvp_row = psql(args.pg_container, db_name, sql=f"SELECT status,is_first_time FROM game_rsvps WHERE game_id='{game_id}' AND user_id='{user2}'")
        vals = post_schema.split("|")
        preserved = pre_counts == post_counts and rsvp_row == "confirmed|t"
        api_preserved = (st_team == 200 and team_json.get("name") == "Racha Pre 004" and team_json.get("paymentDueDay") == 15
                         and team_json.get("valorAvulsoCents") == 0 and st_mf == 200 and mf_json.get("paidCents") == 30000)
        add("Migration 004 preserva usuários, time, memberships, RSVP e mensalidade PAID pré-existentes",
            preserved and api_preserved and all(v and v != "None" for v in vals[:3]) and vals[3] == "1",
            {"preCounts": pre_counts, "postCounts": pre_counts, "rsvp": "confirmed|t", "apiTeamName": "Racha Pre 004", "paidCents": 30000},
            {"preCounts": pre_counts, "postCounts": post_counts, "rsvp": rsvp_row, "teamHttp": st_team, "teamName": team_json.get("name"),
             "dueDay": team_json.get("paymentDueDay"), "valorAvulsoCentsDefault": team_json.get("valorAvulsoCents"),
             "mfHttp": st_mf, "paidCents": mf_json.get("paidCents")},
            {"postSchemaRegclasses": post_schema, "apiRawTeam": raw_team[:700]})

        sh(["docker", "restart", cid_name], timeout=60)
        restart_port_out = sh(["docker", "port", cid_name, "8080/tcp"]).stdout.strip()
        restart_port = restart_port_out.splitlines()[0].split(":")[-1].strip() if restart_port_out else base_port
        restart_base_url = f"http://127.0.0.1:{restart_port}"
        restart_ready = False
        last_restart_code = 0
        for _ in range(45):
            last_restart_code, _ = http_get(restart_base_url + "/api/teams")
            if last_restart_code == 401:
                restart_ready = True
                break
            time.sleep(1)
        count_after_restart = psql(args.pg_container, db_name, sql=(
            f"SELECT (SELECT count(*) FROM monthly_fees WHERE team_id='{team_id}' AND status='PAID'),"
            f"(SELECT count(*) FROM game_sessions WHERE team_id='{team_id}'),"
            f"(SELECT count(*) FROM users WHERE id IN ('{user1}','{user2}'))"
        )).replace("\n", "|")
        add("Segunda inicialização reaplica 004 idempotentemente sem duplicar registros",
            restart_ready and count_after_restart == "1|1|2", {"restartHttp": 401, "paidFeeGameUserCounts": "1|1|2"},
            {"restartReady": restart_ready, "lastRestartCode": last_restart_code, "counts": count_after_restart},
            {"restartPortOut": restart_port_out, "restartUrl": restart_base_url})

        logs_final = sh(["docker", "logs", "--tail", "120", cid_name], check=False).stdout + sh(["docker", "logs", "--tail", "120", cid_name], check=False).stderr
        status = "passed" if all(c["status"] == "passed" for c in checks) else "failed"
        result = {"suite": "migration_upgrade", "status": status, "startedAt": started, "finishedAt": datetime.now(timezone.utc).isoformat(),
                  "database": db_name, "appliedPre004": [str(p.relative_to(root)) for p in migrations], "network": network,
                  "checks": checks, "summary": {"total": len(checks), "passed": sum(c["status"] == "passed" for c in checks), "failed": sum(c["status"] != "passed" for c in checks)},
                  "containerLogsTail": logs_final[-6000:]}
        out_path.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        print(json.dumps(result["summary"]))
        return 0
    except Exception as e:
        logs = sh(["docker", "logs", "--tail", "120", cid_name], check=False).stdout if container_started else ""
        result = {"suite": "migration_upgrade", "status": "failed_infra", "fatalError": str(e), "containerLogsTail": logs[-5000:],
                  "checks": checks + [{"id": "UPGRADE_FATAL", "story": "Migration-004-Upgrade", "title": "Falha infraestrutural no teste de upgrade",
                                       "category": "regressao", "status": "failed_infra", "expected": "Concluir upgrade sem exceção",
                                       "actual": str(e), "evidence": {"logs": logs[-3000:]}, "notes": ""}],
                  "summary": {"total": len(checks) + 1, "passed": sum(c["status"] == "passed" for c in checks), "failed": 0, "failed_infra": 1}}
        out_path.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        return 2
    finally:
        if container_started or cid_name.startswith("futebas-qa-"):
            sh(["docker", "rm", "-f", cid_name], check=False)
        sh(["docker", "exec", "-i", args.pg_container, "psql", "-U", "futebas", "-d", "postgres", "-v", "ON_ERROR_STOP=1", "-c", f'DROP DATABASE IF EXISTS "{db_name}" WITH (FORCE)'], check=False)


if __name__ == "__main__":
    raise SystemExit(main())
