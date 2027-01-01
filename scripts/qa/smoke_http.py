#!/usr/bin/env python3
import argparse
import base64
import json
import os
import re
import subprocess
import sys
import time
import traceback
import urllib.error
import urllib.request
import uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path
from zoneinfo import ZoneInfo

ORIGIN = "http://localhost:4200"
BAHIA = ZoneInfo("America/Bahia")


def parse_args():
    p = argparse.ArgumentParser()
    p.add_argument("--base-url", default="http://127.0.0.1:8080")
    p.add_argument("--label", default="gateway-direct")
    p.add_argument("--out", required=True)
    p.add_argument("--pg-container", required=True)
    p.add_argument("--pg-db", default="futebas")
    return p.parse_args()


class Suite:
    def __init__(self, args):
        self.base = args.base_url.rstrip("/")
        self.label = args.label
        self.out = Path(args.out)
        self.pg_container = args.pg_container
        self.pg_db = args.pg_db
        self.checks = []
        self.suffix = f"{int(time.time())}{uuid.uuid4().hex[:5]}"
        self.password = "SenhaForte!123"
        self.current_month = datetime.now(BAHIA).strftime("%Y-%m")
        now = datetime.now(BAHIA).replace(day=1) - timedelta(days=1)
        self.prev_month = now.strftime("%Y-%m")
        self.prev_month_date = now.strftime("%Y-%m-01")

    def req(self, method, path, body=None, token=None, extra=None):
        url = self.base + path if path.startswith("/") else path
        headers = {"Accept": "application/json"}
        data = None
        if body is not None:
            data = body if isinstance(body, bytes) else json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        if token:
            headers["Authorization"] = f"Bearer {token}"
        if extra:
            headers.update(extra)
        r = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(r, timeout=25) as resp:
                raw = resp.read().decode("utf-8", "replace")
                return resp.status, self._parse(raw), dict(resp.headers)
        except urllib.error.HTTPError as e:
            raw = e.read().decode("utf-8", "replace")
            return e.code, self._parse(raw), dict(e.headers)
        except Exception as e:
            return 0, {"transportError": f"{type(e).__name__}: {e}"}, {}

    @staticmethod
    def _parse(raw):
        if not raw:
            return None
        try:
            return json.loads(raw)
        except ValueError:
            return raw

    @staticmethod
    def code(body):
        if isinstance(body, dict):
            err = body.get("error")
            if isinstance(err, dict):
                return err.get("code")
        return None

    def sql(self, query):
        cmd = [
            "docker", "exec", "-i", self.pg_container,
            "psql", "-U", "futebas", "-d", self.pg_db,
            "-v", "ON_ERROR_STOP=1", "-At", "-F", "|", "-c", query,
        ]
        proc = subprocess.run(cmd, capture_output=True, text=True, timeout=30)
        if proc.returncode != 0:
            raise RuntimeError(f"psql rc={proc.returncode}: {proc.stderr.strip()}")
        return proc.stdout.strip()

    def register(self, local):
        email = f"{local}.{self.suffix}@example.com"
        st, body, _ = self.req("POST", "/auth/email/register", {
            "email": email, "password": self.password, "name": "Guilherme Teste"
        })
        if st != 200 or not isinstance(body, dict) or "accessToken" not in body:
            raise RuntimeError(f"registro falhou para {email}: HTTP {st} {body}")
        body["_email"] = email
        return body

    def add(self, cid, story, title, category, expected, actual, evidence, notes="", status=None):
        if status is None:
            status = "passed" if actual.get("_ok", False) else "bug_reproduced"
            actual = {k: v for k, v in actual.items() if k != "_ok"}
        item = {
            "id": cid,
            "story": story,
            "title": title,
            "category": category,
            "status": status,
            "expected": expected,
            "actual": actual,
            "evidence": evidence,
            "notes": notes,
        }
        self.checks.append(item)
        print(f"[{self.label}] {status:15s} {cid} {title}", flush=True)

    def check(self, cid, story, title, category, expected, fn, notes=""):
        try:
            ok, actual, evidence = fn()
            self.add(cid, story, title, category, expected, actual, evidence, notes,
                     status="passed" if ok else "bug_reproduced")
        except Exception as e:
            self.add(cid, story, title, category, expected,
                     {"error": f"{type(e).__name__}: {e}"},
                     {"traceback": traceback.format_exc(limit=5)}, notes, status="failed_infra")

    def future_iso(self, days=5, hour_utc=23):
        dt = datetime.now(timezone.utc).replace(hour=hour_utc, minute=0, second=0, microsecond=0) + timedelta(days=days)
        if dt <= datetime.now(timezone.utc) + timedelta(hours=50):
            dt += timedelta(days=2)
        return dt.isoformat().replace("+00:00", "Z")

    def ledger(self, team_id, token):
        st, body, _ = self.req("GET", f"/api/teams/{team_id}/ledger", token=token)
        return st, body if isinstance(body, dict) else {}

    def run(self):
        st0, b0, _ = self.req("GET", "/api/teams")
        if st0 != 401:
            raise SystemExit(f"Stack inacessivel ou sem auth middleware: HTTP {st0} {b0}")

        # --- AUTH (C2/FUT-22) ---
        reg_holder = {}
        st, rb, _ = self.req("POST", "/auth/email/register", {
            "email": f"qa.p.{self.suffix}@example.com", "password": self.password, "name": "Guilherme Teste"
        })
        if st != 200 or not isinstance(rb, dict) or "accessToken" not in rb:
            raise SystemExit(f"Register base falhou: {st} {rb}")
        rb["_email"] = f"qa.p.{self.suffix}@example.com"
        reg_holder["p"] = rb
        expected_name = "Guilherme Teste"
        actual_name = rb.get("user", {}).get("name")
        self.add("AUTH_REGISTER_NAME", "C2", "Registro deve preservar o nome enviado (bug backend usa prefixo do email)",
                 "regressao", {"name": expected_name}, {"name": actual_name, "email": rb["_email"], "http": st},
                 {"user": rb.get("user"), "requestName": expected_name},
                 notes="gateway/internal/auth/service.go:217 define name = strings.Split(email, '@')[0], ignorando o campo name.",
                 status="passed" if actual_name == expected_name else "bug_reproduced")

        def decode_jwt(tok):
            part = tok.split(".")[1]
            part += "=" * (-len(part) % 4)
            return json.loads(base64.urlsafe_b64decode(part))

        claims = decode_jwt(rb["accessToken"])
        ttl = claims.get("exp", 0) - claims.get("iat", 0)
        self.add("FUT22_TOKEN_1H", "FUT-22", "Access token JWT expira em 1h (3600s)",
                 "regressao", {"expMinusIat": 3600, "expiresIn": 3600},
                 {"expMinusIat": ttl, "expiresIn": rb.get("expiresIn")},
                 {"claims": {k: claims.get(k) for k in ("exp", "iat", "type", "iss", "aud")}},
                 status="passed" if ttl == 3600 and rb.get("expiresIn") == 3600 else "bug_reproduced")

        p = rb
        P = p["accessToken"]
        st_l, lb, _ = self.req("POST", "/auth/email/login", {"email": p["_email"], "password": self.password})
        old_refresh = p["refreshToken"]
        st_r, nb, _ = self.req("POST", "/auth/refresh", {"refreshToken": old_refresh})
        new_access = nb.get("accessToken") if isinstance(nb, dict) else None
        st_reuse, reuse_body, _ = self.req("POST", "/auth/refresh", {"refreshToken": old_refresh})
        st_use_new, _, _ = self.req("GET", "/api/teams", token=new_access)
        ok_auth_flow = (st_l == 200 and st_r == 200 and nb.get("expiresIn") == 3600
                        and new_access != p["accessToken"] and st_reuse == 401 and st_use_new == 200)
        self.add("AUTH_LOGIN_REFRESH_ROTATION", "C2", "Login, refresh 1h com rotação e refresh antigo reutilizado -> 401",
                 "regressao", {"login": 200, "refresh": 200, "expiresIn": 3600, "oldRefreshReuse": 401, "newAccessTeams": 200},
                 {"login": st_l, "refresh": st_r, "expiresIn": nb.get("expiresIn"), "oldRefreshReuse": st_reuse,
                  "reuseCode": self.code(reuse_body), "newAccessTeams": st_use_new},
                 {"newRefreshDiffers": nb.get("refreshToken") != old_refresh},
                 status="passed" if ok_auth_flow else "bug_reproduced")
        P = new_access
        p["accessToken"] = P
        st_unauth, b_unauth, _ = self.req("GET", "/api/teams")
        self.add("AUTH_API_401_NO_BEARER", "FUT-22", "Toda rota /api exige Bearer",
                 "regressao", 401, {"http": st_unauth, "code": self.code(b_unauth)},
                 {"body": b_unauth}, status="passed" if st_unauth == 401 else "bug_reproduced")

        # --- CORS preflight ---
        def cors_checks():
            routes = [
                ("PATCH", "/api/teams/00000000-0000-0000-0000-000000000001/ball-holder"),
                ("POST", "/api/teams/00000000-0000-0000-0000-000000000001/payment-tasks"),
                ("DELETE", "/api/teams/00000000-0000-0000-0000-000000000001/externals/00000000-0000-0000-0000-000000000002"),
                ("DELETE", "/api/teams/00000000-0000-0000-0000-000000000001/payment-tasks/00000000-0000-0000-0000-000000000003"),
                ("PATCH", "/api/teams/00000000-0000-0000-0000-000000000001/members/00000000-0000-0000-0000-000000000004/role"),
                ("POST", "/auth/email/login"),
            ]
            results = []
            ok_all = True
            for method, path in routes:
                st_c, _, h = self.req("OPTIONS", path, extra={
                    "Origin": ORIGIN, "Access-Control-Request-Method": method,
                    "Access-Control-Request-Headers": "Authorization, Content-Type",
                })
                allow_methods = h.get("Access-Control-Allow-Methods") or h.get("access-control-allow-methods") or ""
                allow_origin = h.get("Access-Control-Allow-Origin") or h.get("access-control-allow-origin") or ""
                ok = st_c == 204 and allow_origin == ORIGIN and method in allow_methods
                ok_all = ok_all and ok
                results.append({"method": method, "path": path, "status": st_c, "allowOrigin": allow_origin,
                                "allowMethods": allow_methods, "ok": ok})
            return ok_all, {"count": len(results), "allOk": ok_all}, {"preflights": results}
        self.check("CORS_PREFLIGHT_MATRIX", "C2", "Preflight OPTIONS com Origin 4200 em /api e /auth",
                   "regressao", {"status": 204, "allowOrigin": ORIGIN, "methodsAllowed": True}, cors_checks,
                   notes="withAPICORS cobre /api; /auth tem wrapper próprio em auth/handler.go:33-40.")

        # --- USERS & TEAMS ---
        m = self.register("qa.mem")
        m2 = self.register("qa.mem2")
        t = self.register("qa.treas")
        M, M2, T = m["accessToken"], m["accessToken"], t["accessToken"]
        M2T = m2["accessToken"]
        p_uid, m_uid, m2_uid, t_uid = (p["user"]["id"], m["user"]["id"], m2["user"]["id"], t["user"]["id"])

        st_m, tm, _ = self.req("POST", "/api/teams", {
            "name": "Racha Mensal QA", "kind": "racha_ancora", "rentAmountCents": 80000,
            "valorAvulsoCents": 2500, "weekday": "quarta-feira", "startTime": "20:00",
            "venueName": "Arena QA", "welcomeText": "Bem-vindos", "paymentFrequency": "mensal", "paymentDueDay": 10,
            "memberMonthlyFeeCents": 16000, "expectedMembers": 5
        }, token=P)
        T1 = tm["id"]
        inv = tm["inviteCode"]
        ok_create_m = (st_m == 201 and tm.get("role") == "presidente" and tm.get("valorAvulsoCents") == 2500
                       and tm.get("paymentFrequency") == "mensal" and tm.get("paymentDueDay") == 10
                       and tm.get("ballHolder") is None and bool(inv))
        self.add("TEAM_CREATE_MONTHLY_C1", "C1", "Criar racha mensal com valorAvulsoCents, dueDay 10 e presidente",
                 "regressao", {"http": 201, "role": "presidente", "valorAvulsoCents": 2500, "dueDay": 10},
                 {"http": st_m, "role": tm.get("role"), "valorAvulsoCents": tm.get("valorAvulsoCents"),
                  "frequency": tm.get("paymentFrequency"), "dueDay": tm.get("paymentDueDay"), "ballHolder": tm.get("ballHolder")},
                 {"teamId": T1, "inviteCode": inv}, status="passed" if ok_create_m else "bug_reproduced")

        join_results = []
        for tok in (M, M2T, T):
            sj, bj, _ = self.req("POST", "/api/teams/join", {"inviteCode": inv}, token=tok)
            join_results.append([sj, bj.get("role") if isinstance(bj, dict) else None])
        smem, mem_body, _ = self.req("GET", f"/api/teams/{T1}/members", token=P)
        members = mem_body.get("members", []) if isinstance(mem_body, dict) else []
        self.add("TEAM_JOIN_MEMBERS", "A2", "Join por inviteCode entra como membro e GET members lista papéis",
                 "regressao", {"joins": [[200, "membro"]] * 3, "membersCount": 4},
                 {"joins": join_results, "membersCount": len(members)},
                 {"members": [{k: x.get(k) for k in ("userId", "name", "role")} for x in members]},
                 status="passed" if join_results == [[200, "membro"]] * 3 and len(members) == 4 else "bug_reproduced")

        # UI gap: TeamApiService.updateMemberRole existe, mas nenhum componente chama
        root = Path(__file__).resolve().parents[2]
        callers = []
        for f in (root / "app" / "src" / "app").rglob("*.ts"):
            if f.name.endswith(".spec.ts") or f.name == "team-api.service.ts":
                continue
            txt = f.read_text(encoding="utf-8", errors="ignore")
            if "updateMemberRole(" in txt or re.search(r"members/\$\{[^}]+\}/role", txt):
                callers.append(str(f.relative_to(root)))
        self.add("UI_ROLE_MANAGEMENT_GAP", "A2", "UI para presidente promover tesoureira (método HTTP existe sem chamador em componente)",
                 "scope_question", "Algum componente Angular invocar updateMemberRole/endpoint PATCH de role para permitir promover tesoureira pela UI",
                 {"componentCallers": callers, "teamApiServiceDefinition": "app/src/app/core/team/team-api.service.ts:52"},
                 {"grepScope": "app/src/app/**/*.ts (exceto *.spec.ts e team-api.service.ts)", "callers": callers},
                 notes="Sem tela de gestão de papéis, banco limpo não consegue tesoureira pela UI; testes de tesoureira usam PATCH via API (e E2E explicita o contorno).",
                 status="passed" if callers else "bug_reproduced")

        st_rb_m, _, _ = self.req("PATCH", f"/api/teams/{T1}/members/{m2_uid}/role", {"role": "tesoureira"}, token=M)
        st_role, b_role, _ = self.req("PATCH", f"/api/teams/{T1}/members/{t_uid}/role", {"role": "tesoureira"}, token=P)
        self.add("TEAM_ROLE_RBAC_PATCH", "A2", "PATCH role restrito a presidente (membro 403, presidente promove tesoureira 200)",
                 "regressao", {"memberPromote": 403, "presidentPromote": 200, "role": "tesoureira"},
                 {"memberPromote": st_rb_m, "presidentPromote": st_role, "role": b_role.get("role") if isinstance(b_role, dict) else None},
                 {"body": b_role}, status="passed" if st_rb_m == 403 and st_role == 200 and b_role.get("role") == "tesoureira" else "bug_reproduced")
        # Garante T como tesoureira mesmo se passo anterior mudou
        self.req("PATCH", f"/api/teams/{T1}/members/{t_uid}/role", {"role": "tesoureira"}, token=P)

        st_d, td, _ = self.req("POST", "/api/teams", {
            "name": "Racha Diaria QA", "kind": "racha_ancora", "rentAmountCents": 20000,
            "valorAvulsoCents": 1800, "weekday": "sábado", "startTime": "18:00",
            "venueName": "Quadra Diaria", "welcomeText": "", "paymentFrequency": "diaria", "paymentDueDay": None
        }, token=P)
        TD = td["id"]
        sdi, bdi, _ = self.req("POST", "/api/teams/join", {"inviteCode": td["inviteCode"]}, token=M)
        self.req("POST", "/api/teams/join", {"inviteCode": td["inviteCode"]}, token=T)
        self.req("PATCH", f"/api/teams/{TD}/members/{t_uid}/role", {"role": "tesoureira"}, token=P)
        self.add("TEAM_CREATE_DAILY", "C1", "Criar racha diário preserva valorAvulsoCents e paymentDueDay null",
                 "regressao", {"http": 201, "frequency": "diaria", "dueDay": None, "valorAvulsoCents": 1800},
                 {"http": st_d, "frequency": td.get("paymentFrequency"), "dueDay": td.get("paymentDueDay"),
                  "valorAvulsoCents": td.get("valorAvulsoCents")},
                 {"teamId": TD}, status="passed" if st_d == 201 and td.get("paymentFrequency") == "diaria" and td.get("valorAvulsoCents") == 1800 and td.get("paymentDueDay") is None else "bug_reproduced")

        st_get_t, get_t, _ = self.req("GET", f"/api/teams/{T1}", token=M)
        st_list_t, list_t, _ = self.req("GET", "/api/teams", token=M)
        self.add("TEAM_GET_LIST_CONTRACT", "A2", "GET /teams e /teams/{id} com envelope e role do membro",
                 "regressao", {"listHttp": 200, "teamsArray": True, "getHttp": 200, "role": "membro"},
                 {"listHttp": st_list_t, "teamsArray": isinstance(list_t.get("teams"), list), "getHttp": st_get_t,
                  "role": get_t.get("role")},
                 {"memberCountListed": len(list_t.get("teams", []))},
                 status="passed" if st_list_t == 200 and st_get_t == 200 and get_t.get("role") == "membro" and isinstance(list_t.get("teams"), list) else "bug_reproduced")

        # --- Ball holder ---
        st_e1, ext1, _ = self.req("POST", f"/api/teams/{T1}/externals", {"nickname": "Zé Fixo QA"}, token=P)
        EXT1 = ext1["id"]
        bh1, bhb1, _ = self.req("PATCH", f"/api/teams/{T1}/ball-holder", {"userId": m_uid, "externalId": None}, token=P)
        ok_bh_m = bh1 == 200 and (bhb1.get("ballHolder") or {}).get("kind") == "member" and bhb1["ballHolder"]["id"] == m_uid
        self.add("BALL_HOLDER_MEMBER", "A2/FUT-28", "Presidente define ball-holder membro",
                 "regressao", {"http": 200, "kind": "member", "id": m_uid},
                 {"http": bh1, "ballHolder": bhb1.get("ballHolder")}, {"body": bhb1},
                 status="passed" if ok_bh_m else "bug_reproduced")

        bh_both_st, bh_both, _ = self.req("PATCH", f"/api/teams/{T1}/ball-holder", {"userId": m_uid, "externalId": EXT1}, token=P)
        bh_mem_st, bh_mem, _ = self.req("PATCH", f"/api/teams/{T1}/ball-holder", {"userId": p_uid, "externalId": None}, token=M)
        bh_t_st, bh_t, _ = self.req("PATCH", f"/api/teams/{T1}/ball-holder", {"userId": None, "externalId": EXT1}, token=T)
        bh_clear_st, bh_clear, _ = self.req("PATCH", f"/api/teams/{T1}/ball-holder", {"userId": None, "externalId": None}, token=P)
        ok_bh_rbac = (bh_both_st == 400 and bh_mem_st == 403 and self.code(bh_mem) == "FORBIDDEN_ROLE"
                      and bh_t_st == 200 and (bh_t.get("ballHolder") or {}).get("kind") == "external"
                      and bh_clear_st == 200 and bh_clear.get("ballHolder") is None)
        self.add("BALL_HOLDER_EXTERNAL_RBAC_XOR_CLEAR", "A2/FUT-28", "Ball-holder externo, XOR 400, membro 403 e limpar",
                 "regressao", {"both": 400, "memberRole": 403, "treasurerExternal": 200, "clear": 200},
                 {"both": bh_both_st, "memberRole": bh_mem_st, "memberCode": self.code(bh_mem),
                  "treasurerExternal": bh_t_st, "externalHolder": bh_t.get("ballHolder") if isinstance(bh_t, dict) else None,
                  "clear": bh_clear_st, "afterClear": bh_clear.get("ballHolder") if isinstance(bh_clear, dict) else None},
                 {"bothBody": bh_both}, status="passed" if ok_bh_rbac else "bug_reproduced")

        # --- Externals CRUD e RBAC ---
        st_dup, b_dup, _ = self.req("POST", f"/api/teams/{T1}/externals", {"nickname": "zé fixo qa"}, token=P)
        st_short, _, _ = self.req("POST", f"/api/teams/{T1}/externals", {"nickname": "X"}, token=P)
        st_long, _, _ = self.req("POST", f"/api/teams/{T1}/externals", {"nickname": "X" * 81}, token=P)
        st_m_ext, ext_m, _ = self.req("POST", f"/api/teams/{T1}/externals", {"nickname": "Membro Pode Criar"}, token=M)
        st_m_del, _, _ = self.req("DELETE", f"/api/teams/{T1}/externals/{ext_m['id']}", token=M)
        st_get_ext, ext_list, _ = self.req("GET", f"/api/teams/{T1}/externals", token=M)
        names = [x["nickname"] for x in ext_list.get("externals", [])]
        self.add("EXTERNALS_CRUD_RBAC_VALIDATION", "A3/FUT-25", "CRUD de externos: duplicado 409 EXTERNAL_EXISTS, trim 2..80 e RBAC de qualquer membro",
                 "regressao", {"duplicate": 409, "dupCode": "EXTERNAL_EXISTS", "short": 400, "long": 400,
                               "memberCreate": 201, "memberDelete": 204, "removedHiddenInList": True},
                 {"duplicate": st_dup, "dupCode": self.code(b_dup), "short": st_short, "long": st_long,
                  "memberCreate": st_m_ext, "memberDelete": st_m_del, "removedHiddenInList": "Membro Pode Criar" not in names,
                  "listContainsExt1": "Zé Fixo QA" in names},
                 {"externalId": EXT1, "listCount": len(names)},
                 notes="FUT-25 especifica GET/POST/DELETE para qualquer papel com membership (membro pode criar/remover).",
                 status="passed" if (st_dup == 409 and self.code(b_dup) == "EXTERNAL_EXISTS" and st_short == 400 and st_long == 400 and st_m_ext == 201 and st_m_del == 204 and "Membro Pode Criar" not in names and "Zé Fixo QA" in names) else "bug_reproduced")

        # --- A1 mensalidades ---
        mpath = f"/api/teams/{T1}/monthly-fees?month={self.current_month}"
        smf0, mf0, _ = self.req("GET", mpath, token=P)
        fees0 = mf0.get("fees", []) if isinstance(mf0, dict) else []
        n0 = len(fees0)
        expected_base = 16000
        initial_ok = (smf0 == 200 and mf0.get("monthlyTargetCents") == n0 * expected_base
                      and mf0.get("paymentFrequency") == "mensal" and n0 == 5
                      and sum(x["amountCents"] for x in fees0) == 80000
                      and all(x["amountCents"] == expected_base for x in fees0)
                      and mf0.get("baseAmountCents") == expected_base)
        self.add("A1_TARGET_FULL_AND_DIVISOR", "A1/FUT-40", "Meta mensal = N × mensalidade individual fixa e cota idêntica para todos",
                 "regressao", {"target": 80000, "participants": 5, "base": expected_base, "sumFees": 80000},
                 {"http": smf0, "target": mf0.get("monthlyTargetCents"), "participants": n0,
                  "base": mf0.get("baseAmountCents"), "sumFees": sum(x["amountCents"] for x in fees0)},
                 {"fees": [{k: f.get(k) for k in ("name", "isExternal", "amountCents", "status", "role")} for f in fees0],
                  "month": self.current_month}, status="passed" if initial_ok else "bug_reproduced")

        led_before_a1 = self.ledger(T1, T)[1]
        pres_settle, bps, _ = self.req("POST", f"/api/teams/{T1}/monthly-fees/{m_uid}/settle", {"month": self.current_month}, token=P)
        mem_settle, bms, _ = self.req("POST", f"/api/teams/{T1}/monthly-fees/{m_uid}/settle", {"month": self.current_month}, token=M)
        t_settle, bt, _ = self.req("POST", f"/api/teams/{T1}/monthly-fees/{m_uid}/settle", {"month": self.current_month}, token=T)
        t_settle_again, bta, _ = self.req("POST", f"/api/teams/{T1}/monthly-fees/{m_uid}/settle", {"month": self.current_month}, token=T)
        paid_idem = pres_settle == 200 and bt.get("paidAt") == bta.get("paidAt") and t_settle == 200 and t_settle_again == 200
        self.add("A1_SETTLE_MEMBER_RBAC_IDEMPOTENT", "A1", "Baixa de mensalidade por presidente ou tesoureira (membro 403), idempotente",
                 "regressao", {"president": 200, "member": 403, "treasurer": 200, "status": "PAID", "paidAtPreserved": True},
                 {"president": pres_settle, "member": mem_settle, "memberCode": self.code(bms), "treasurer": t_settle,
                  "status": bt.get("status"), "paidAtPreserved": paid_idem},
                 {"paidAt": bt.get("paidAt")}, status="passed" if (pres_settle == 200 and mem_settle == 403 and self.code(bms) == "FORBIDDEN_ROLE" and t_settle == 200 and bt.get("status") == "PAID" and paid_idem) else "bug_reproduced")

        pres_ext_settle, _bpse, _ = self.req("POST", f"/api/teams/{T1}/monthly-fees/externals/{EXT1}/settle", {"month": self.current_month}, token=P)
        t_ext_settle, bt_ext, _ = self.req("POST", f"/api/teams/{T1}/monthly-fees/externals/{EXT1}/settle", {"month": self.current_month}, token=T)
        _, mf_paid, _ = self.req("GET", mpath, token=T)
        paid_expected = (bt.get("amountCents") or 0) + (bt_ext.get("amountCents") or 0)
        target_after_ps = mf_paid.get("monthlyTargetCents") or 0
        ok_ps = (pres_ext_settle == 200 and t_ext_settle == 200 and bt_ext.get("externalId") == EXT1
                 and bt_ext.get("status") == "PAID" and mf_paid.get("paidCents") == paid_expected
                 and target_after_ps == 80000 and mf_paid.get("remainingCents") == max(0, target_after_ps - paid_expected))
        self.add("A1_SETTLE_EXTERNAL_AND_PAID_REMAINING", "A1", "Baixa de externo por pres/tes e paidCents/remainingCents recalculados",
                 "regressao", {"presExternalSettle": 200, "treasurerExternalSettle": 200, "paidCents": paid_expected, "remainingCents": max(0, target_after_ps - paid_expected)},
                 {"presExternalSettle": pres_ext_settle, "treasurerExternalSettle": t_ext_settle,
                  "responseExternalId": bt_ext.get("externalId"), "paidCents": mf_paid.get("paidCents"),
                  "remainingCents": mf_paid.get("remainingCents")},
                 {"feesPaidCount": sum(1 for f in mf_paid.get("fees", []) if f["status"] == "PAID")},
                 status="passed" if ok_ps else "bug_reproduced")

        led_mid_before_extra = self.ledger(T1, T)[1]
        pending_target = next((f for f in mf_paid.get("fees", []) if f.get("status") == "PENDING" and f.get("userId")), None)
        mf_extra_amt = (pending_target or {}).get("amountCents") or 0
        st_mfee_extra = 0
        if pending_target:
            st_mfee_extra, _, _ = self.req("POST", f"/api/teams/{T1}/monthly-fees/{pending_target['userId']}/settle", {"month": self.current_month}, token=P)
        led_mid_fee = self.ledger(T1, T)[1]
        if pending_target:
            self.req("POST", f"/api/teams/{T1}/monthly-fees/{pending_target['userId']}/settle", {"month": self.current_month}, token=T)
        led_after_fee = self.ledger(T1, T)[1]
        delta_first_two = led_mid_before_extra.get("balanceCents", 0) - led_before_a1.get("balanceCents", 0)
        delta_fee = led_mid_fee.get("balanceCents", 0) - led_mid_before_extra.get("balanceCents", 0)
        ok_fee_ledger = (pending_target is not None and st_mfee_extra == 200 and mf_extra_amt > 0
                         and delta_first_two == (bt.get("amountCents") or 0) + (bt_ext.get("amountCents") or 0)
                         and delta_fee == mf_extra_amt
                         and led_after_fee.get("balanceCents") == led_mid_fee.get("balanceCents"))
        self.add("A1_SETTLE_NO_LEDGER_ENTRY", "A1", "Baixa de mensalidade (membro/externo) credita balanceCents do Caixa 1x (idempotente)",
                 "regressao", {"creditsLedgerOnce": True},
                 {"firstTwoDelta": delta_first_two, "extraDelta": delta_fee, "repeatDeltaZero": led_after_fee.get("balanceCents") == led_mid_fee.get("balanceCents")},
                 {"expectedFirstTwo": (bt.get("amountCents") or 0) + (bt_ext.get("amountCents") or 0), "expectedExtra": mf_extra_amt,
                  "entriesAfter": len(led_after_fee.get("entries", []))},
                 notes="Decisão PO 2026-12-30: mensalidade credita ledger_entries. ID histórico mantido para compatibilidade do relatório.",
                 status="passed" if ok_fee_ledger else "bug_reproduced")

        def a1_divergence():
            _, before, _ = self.req("GET", mpath, token=P)
            old_amounts = {(f.get("userId") or f.get("externalId")): f["amountCents"] for f in before["fees"]}
            target_before = before["monthlyTargetCents"]
            _, ext_new, _ = self.req("POST", f"/api/teams/{T1}/externals", {"nickname": "Externo MeioMes QA"}, token=P)
            ext_new_id = ext_new["id"]
            _, after_add, _ = self.req("GET", mpath, token=P)
            new_fee = next((f for f in after_add["fees"] if f.get("externalId") == ext_new_id), None)
            old_preserved = all(next((x["amountCents"] for x in after_add["fees"] if (x.get("userId") or x.get("externalId")) == k), None) == v for k, v in old_amounts.items())
            expected_new_amt = 16000
            sum_after = sum(f["amountCents"] for f in after_add["fees"])
            self.req("DELETE", f"/api/teams/{T1}/externals/{ext_new_id}", token=P)
            _, after_del, _ = self.req("GET", mpath, token=P)
            fixed_rule_ok = (new_fee is not None and new_fee["amountCents"] == expected_new_amt and old_preserved
                             and after_add["baseAmountCents"] == 16000
                             and after_add["monthlyTargetCents"] == target_before + 16000
                             and after_add["remainingCents"] == max(0, after_add["monthlyTargetCents"] - after_add["paidCents"])
                             and after_del["baseAmountCents"] == 16000
                             and after_del["monthlyTargetCents"] == target_before)
            return bool(fixed_rule_ok), {
                "baseAfterAdd": after_add["baseAmountCents"], "newExternalAmount": new_fee["amountCents"] if new_fee else None,
                "oldRowsPreserved": old_preserved, "sumAfterAdd": sum_after, "targetAfterAdd": after_add["monthlyTargetCents"],
                "targetBefore": target_before, "targetAfterRemove": after_del["monthlyTargetCents"],
                "remainingCentsAfterAdd": after_add["remainingCents"], "fixedFeeRuleOk": fixed_rule_ok,
            }, {"feesAfterAddCount": len(after_add["fees"]), "feesAfterRemoveCount": len(after_del["fees"]),
                "specRef": "FUT-40: mensalidade fixa memberMonthlyFeeCents; target = nUniversoAtual * memberMonthlyFeeCents; remaining = max(0, target - paidCents)"}
        self.check("A1_MID_MONTH_SUM_DIVERGENCE_DOCUMENTED", "A1/FUT-40", "Externo entrando/saindo recebe cota fixa, preserva antigas e recalcula meta por N",
                   "regressao", "Novo externo com 16000, linhas antigas preservadas, target acompanha nUniverso*16000 e remaining=max(0,target-paid)",
                   a1_divergence,
                   notes="ID mantido para compatibilidade histórica do relatório; no mundo FUT-40 a meta acompanha o universo ativo com valor individual fixo.")

        # Delete PENDING mês passado
        _, ext_past, _ = self.req("POST", f"/api/teams/{T1}/externals", {"nickname": "Externo Passado QA"}, token=P)
        ext_past_id = ext_past["id"]
        self.sql(f"INSERT INTO monthly_fees (team_id, reference_month, external_id, amount_cents, status) VALUES ('{T1}', '{self.prev_month_date}', '{ext_past_id}', 12345, 'PENDING')")
        sql_before = self.sql(f"SELECT count(*), COALESCE(sum(amount_cents),0) FROM monthly_fees WHERE team_id='{T1}' AND external_id='{ext_past_id}' AND reference_month='{self.prev_month_date}' AND status='PENDING'")
        _, past_get_before, _ = self.req("GET", f"/api/teams/{T1}/monthly-fees?month={self.prev_month}", token=P)
        past_in_get_before = any(f.get("externalId") == ext_past_id for f in past_get_before.get("fees", []))
        st_del_past, _, _ = self.req("DELETE", f"/api/teams/{T1}/externals/{ext_past_id}", token=P)
        sql_after = self.sql(f"SELECT count(*), COALESCE(sum(amount_cents),0) FROM monthly_fees WHERE team_id='{T1}' AND external_id='{ext_past_id}' AND reference_month='{self.prev_month_date}'")
        _, past_get_after, _ = self.req("GET", f"/api/teams/{T1}/monthly-fees?month={self.prev_month}", token=P)
        past_in_get_after = any(f.get("externalId") == ext_past_id for f in past_get_after.get("fees", []))
        past_deleted = sql_after.split("|")[0] == "0" and sql_before.startswith("1|")
        self.add("EXTERNAL_DELETE_ERASES_PAST_PENDING_FEE", "A3/A1", "Remover externo preserva mensalidade PENDING de mês passado (histórico) e remove só atual/futuras",
                 "regressao", "Soft-delete remove PENDING futuro/atual mas preserva PENDING de meses passados",
                 {"httpDelete": st_del_past, "sqlPendingPastBefore": sql_before, "sqlRowsPastAfter": sql_after,
                  "inGetPastBefore": past_in_get_before, "inGetPastAfter": past_in_get_after},
                 {"sqlBefore": sql_before, "sqlAfter": sql_after, "month": self.prev_month_date,
                  "repoCode": "externals_repo.go:152 DELETE ... WHERE team_id=$1 AND external_id=$2 AND status='PENDING' (sem filtro de reference_month); GET mês passado chama ensureMonthFees mas externo inativo não é recriado"},
                 notes="Correção P2-02: filtro reference_month >= mês corrente (America/Bahia).",
                 status="passed" if (st_del_past == 204 and not past_deleted and past_in_get_after) else "bug_reproduced")

        # Deletar e recriar mesmo nickname -> RSVP declined
        _, games_en1, _ = self.req("POST", f"/api/teams/{T1}/games/ensure-next", {}, token=P)
        en_games = games_en1.get("games", [])
        G_EN0 = en_games[0]["id"]
        nick = "Recriada RSVP QA"
        _, ext_r1, _ = self.req("POST", f"/api/teams/{T1}/externals", {"nickname": nick}, token=P)
        ext_r1_id = ext_r1["id"]
        _, game_before_del, _ = self.req("GET", f"/api/teams/{T1}/games/{G_EN0}", token=P)
        in_conf_before = any(x["name"].lower() == nick.lower() for x in game_before_del.get("confirmed", []))
        st_del_r, _b, _ = self.req("DELETE", f"/api/teams/{T1}/externals/{ext_r1_id}", token=P)
        rsvp_after_del_sql = self.sql(f"SELECT status, COALESCE(external_participant_id::text,'NULL') FROM game_rsvps WHERE game_id='{G_EN0}' AND lower(guest_name)=lower('{nick}')")
        st_rec, ext_r2, _ = self.req("POST", f"/api/teams/{T1}/externals", {"nickname": nick}, token=P)
        ext_r2_id = ext_r2.get("id") if isinstance(ext_r2, dict) else None
        rsvp_after_rec_sql = self.sql(f"SELECT status, COALESCE(external_participant_id::text,'NULL') FROM game_rsvps WHERE game_id='{G_EN0}' AND lower(guest_name)=lower('{nick}')")
        _, game_after_rec, _ = self.req("GET", f"/api/teams/{T1}/games/{G_EN0}", token=P)
        in_conf_after = any(x["name"].lower() == nick.lower() for x in game_after_rec.get("confirmed", []))
        new_ext_has_conf_rsvp = bool(rsvp_after_rec_sql) and ext_r2_id in rsvp_after_rec_sql and rsvp_after_rec_sql.startswith("confirmed|")
        self.add("EXTERNAL_RECREATE_RSVP_STAYS_DECLINED", "A3", "Recriar externo com mesmo nickname deve confirmar presença futura (fica declined/vinculado ao antigo)",
                 "bug_candidato", {"httpRecreate": 201, "activeExternalConfirmedInGame": True, "newExtHasConfirmedRsvp": True},
                 {"httpRecreate": st_rec, "httpDeleteOld": st_del_r, "wasConfirmedBefore": in_conf_before,
                  "rsvpSqlAfterDelete": rsvp_after_del_sql, "rsvpSqlAfterRecreate": rsvp_after_rec_sql,
                  "inConfirmedAfterRecreate": in_conf_after, "newExtHasConfirmedRsvp": new_ext_has_conf_rsvp},
                 {"gameId": G_EN0, "oldExternalId": ext_r1_id, "newExternalId": ext_r2_id,
                  "sqlAllRows": self.sql(f"SELECT id, status, external_participant_id FROM game_rsvps WHERE game_id='{G_EN0}' AND lower(guest_name)=lower('{nick}')")},
                 notes="Correção P2-03: EnsureExternalRSVP re-vincula RSVP de externo inativo para o novo ID ativo.",
                 status="passed" if (st_del_r == 204 and st_rec == 201 and new_ext_has_conf_rsvp and in_conf_after) else "bug_reproduced")

        # --- A4 payment tasks ---
        mt_before = self.req("GET", mpath, token=P)[1]
        bal_before_pt = self.ledger(T1, T)[1].get("balanceCents")
        pt_base = f"/api/teams/{T1}/payment-tasks"
        st_pt1, pt1, _ = self.req("POST", pt_base, {"targetType": "member", "targetId": m2_uid, "taskKey": "lavar_coletes", "note": "", "month": self.current_month}, token=T)
        st_pt_list_m, pt_list_m, _ = self.req("GET", f"{pt_base}?month={self.current_month}", token=M)
        st_xor_get_both = self.req("GET", f"{pt_base}?month={self.current_month}&gameId={G_EN0}", token=T)[0]
        st_xor_get_none = self.req("GET", pt_base, token=T)[0]
        st_xor_post_both = self.req("POST", pt_base, {"targetType": "member", "targetId": m2_uid, "taskKey": "levar_bola", "month": self.current_month, "gameId": G_EN0}, token=T)[0]
        st_xor_post_none = self.req("POST", pt_base, {"targetType": "member", "targetId": m2_uid, "taskKey": "levar_bola"}, token=T)[0]
        ok_pt_basic = (st_pt1 == 200 and pt1.get("taskLabel") == "Lavar coletes" and st_pt_list_m == 200
                       and isinstance(pt_list_m.get("items"), list) and len(pt_list_m["items"]) >= 1
                       and st_xor_get_both == 400 and st_xor_get_none == 400 and st_xor_post_both == 400 and st_xor_post_none == 400)
        self.add("A4_PAYMENT_TASK_CREATE_LIST_XOR", "A4", "Payment-tasks: criar/listar (membro lê) e período month XOR gameId",
                 "regressao", {"create": 200, "canonicalLabel": "Lavar coletes", "memberList": 200, "xorViolations": 400},
                 {"create": st_pt1, "canonicalLabel": pt1.get("taskLabel"), "memberList": st_pt_list_m,
                  "getBoth": st_xor_get_both, "getNone": st_xor_get_none, "postBoth": st_xor_post_both, "postNone": st_xor_post_none},
                 {"item": pt1}, status="passed" if ok_pt_basic else "bug_reproduced")

        st_up2, pt2, _ = self.req("POST", pt_base, {"targetType": "member", "targetId": m2_uid, "taskKey": "outros", "note": "Comprar água", "month": self.current_month}, token=T)
        _, list_after_up, _ = self.req("GET", f"{pt_base}?month={self.current_month}", token=P)
        rows_target = [x for x in list_after_up.get("items", []) if x.get("targetId") == m2_uid]
        self.add("A4_PAYMENT_TASK_UPSERT_OVERWRITES", "A4", "Segunda tarefa para mesmo alvo+período sobrescreve a anterior (upsert)",
                 "scope_question", "Apenas 1 tarefa por alvo+período, com taskKey/note da 2ª (upsert documentado)",
                 {"secondHttp": st_up2, "rowsForTargetAfterSecond": len(rows_target), "taskKeyNow": rows_target[0].get("taskKey") if rows_target else None,
                  "noteNow": rows_target[0].get("note") if rows_target else None, "firstId": pt1.get("id"), "secondId": pt2.get("id")},
                 {"itemsForTarget": rows_target},
                 notes="Confirma comportamento de upsert: sobrescreve histórico anterior sem estorno/alvo financeiro.",
                 status="passed" if (st_up2 == 200 and len(rows_target) == 1 and rows_target[0]["taskKey"] == "outros" and rows_target[0]["note"] == "Comprar água") else "bug_reproduced")

        st_note2, b_note2, _ = self.req("POST", pt_base, {"targetType": "member", "targetId": m2_uid, "taskKey": "outros", "note": "ab", "month": self.current_month}, token=T)
        st_note_trim, _, _ = self.req("POST", pt_base, {"targetType": "member", "targetId": m2_uid, "taskKey": "outros", "note": " a ", "month": self.current_month}, token=T)
        st_note201, _, _ = self.req("POST", pt_base, {"targetType": "member", "targetId": m2_uid, "taskKey": "lavar_coletes", "note": "a" * 201, "month": self.current_month}, token=T)
        st_bad_key, _, _ = self.req("POST", pt_base, {"targetType": "member", "targetId": m2_uid, "taskKey": "voar", "month": self.current_month}, token=T)
        st_valid3, _, _ = self.req("POST", pt_base, {"targetType": "member", "targetId": m2_uid, "taskKey": "outros", "note": "123", "month": self.current_month}, token=T)
        self.add("A4_PAYMENT_TASK_NOTE_AND_KEY_VALIDATION", "A4", "Validação de 'outros' (nota 3..200 trimada) e taskKey fixo",
                 "regressao", {"note2": 400, "trimNote1": 400, "note201": 400, "badKey": 400, "note3": 200},
                 {"note2": st_note2, "note2Code": self.code(b_note2), "trimNote1": st_note_trim, "note201": st_note201, "badKey": st_bad_key, "note3": st_valid3},
                 {}, status="passed" if (st_note2 == 400 and st_note_trim == 400 and st_note201 == 400 and st_bad_key == 400 and st_valid3 == 200) else "bug_reproduced")

        st_mem_pt_create, bmpc, _ = self.req("POST", pt_base, {"targetType": "member", "targetId": p_uid, "taskKey": "levar_bola", "month": self.current_month}, token=M)
        st_mem_pt_del, _, _ = self.req("DELETE", f"{pt_base}/{pt2['id']}", token=M)
        st_pt_game, ptg, _ = self.req("POST", pt_base, {"targetType": "member", "targetId": p_uid, "taskKey": "levar_bola", "gameId": G_EN0}, token=P)
        st_pt_game_list, ptgl, _ = self.req("GET", f"{pt_base}?gameId={G_EN0}", token=M)
        ok_pt_rbac = st_mem_pt_create == 403 and self.code(bmpc) == "FORBIDDEN_ROLE" and st_mem_pt_del == 403 and st_pt_game == 200 and st_pt_game_list == 200
        self.add("A4_PAYMENT_TASK_RBAC_AND_GAME_PERIOD", "A4", "POST/DELETE só presidente/tesoureira (membro 403); período por gameId funciona",
                 "regressao", {"memberCreate": 403, "memberDelete": 403, "presCreateGamePeriod": 200, "listGamePeriod": 200},
                 {"memberCreate": st_mem_pt_create, "memberCreateCode": self.code(bmpc), "memberDelete": st_mem_pt_del,
                  "presCreateGamePeriod": st_pt_game, "listGamePeriod": st_pt_game_list, "itemsInGamePeriod": len(ptgl.get("items", []))},
                 {}, status="passed" if ok_pt_rbac else "bug_reproduced")

        mt_after = self.req("GET", mpath, token=P)[1]
        bal_after_pt = self.ledger(T1, T)[1].get("balanceCents")
        amounts_unchanged = ({f["name"]: f["amountCents"] for f in mt_before["fees"]} == {f["name"]: f["amountCents"] for f in mt_after["fees"]})
        self.add("A4_PAYMENT_TASKS_BALANCE_ISOLATION", "A4", "Payment-tasks não mudam monthlyTargetCents, remainingCents, cotas nem ledger",
                 "regressao", {"targetUnchanged": True, "remainingUnchanged": True, "feeAmountsUnchanged": True, "ledgerBalanceUnchanged": True},
                 {"targetUnchanged": mt_before["monthlyTargetCents"] == mt_after["monthlyTargetCents"],
                  "remainingUnchanged": mt_before["remainingCents"] == mt_after["remainingCents"],
                  "feeAmountsUnchanged": amounts_unchanged, "ledgerBefore": bal_before_pt, "ledgerAfter": bal_after_pt},
                 {"statusOverlayKeepsMonthlyStatus": True},
                 status="passed" if (mt_before["monthlyTargetCents"] == mt_after["monthlyTargetCents"] and mt_before["remainingCents"] == mt_after["remainingCents"] and amounts_unchanged and bal_before_pt == bal_after_pt) else "bug_reproduced")
        st_del_t1, _, _ = self.req("DELETE", f"{pt_base}/{ptg['id']}", token=T)
        st_del_t2, _, _ = self.req("DELETE", f"{pt_base}/{ptg['id']}", token=T)
        self.add("A4_PAYMENT_TASK_DELETE_IDEMPOTENT", "A4", "DELETE payment-task retorna 204 idempotente para presidente/tesoureira",
                 "regressao", [204, 204], [st_del_t1, st_del_t2], {}, status="passed" if st_del_t1 == 204 and st_del_t2 == 204 else "bug_reproduced")

        # --- B2/B3 Booking ---
        _, en_a, _ = self.req("POST", f"/api/teams/{T1}/games/ensure-next", {}, token=P)
        _, en_b, _ = self.req("POST", f"/api/teams/{T1}/games/ensure-next", {}, token=P)
        ga, gb = en_a.get("games", []), en_b.get("games", [])
        ids_a, ids_b = [g["id"] for g in ga], [g["id"] for g in gb]
        starts = [datetime.fromisoformat(g["startsAt"].replace("Z", "+00:00")) for g in ga]
        asc = starts == sorted(starts)
        bahia_wd = all(d.astimezone(BAHIA).strftime("%A") == "Wednesday" and d.astimezone(BAHIA).strftime("%H:%M") == "20:00" for d in starts)
        future = all(d > datetime.now(timezone.utc) for d in starts)
        closes_at_start = all(abs((datetime.fromisoformat(g["closesAt"].replace("Z", "+00:00")) - datetime.fromisoformat(g["startsAt"].replace("Z", "+00:00"))).total_seconds()) < 2 for g in ga)
        list_open_all = all(g.get("listClosed") is False for g in ga)
        now_bahia = datetime.now(timezone.utc).astimezone(BAHIA)
        cur_due = now_bahia.replace(day=10, hour=0, minute=0, second=0, microsecond=0)
        next_due = cur_due if now_bahia < cur_due else (cur_due.replace(day=1) + timedelta(days=32)).replace(day=10)
        first_wed = now_bahia.replace(hour=20, minute=0, second=0, microsecond=0)
        first_wed = first_wed + timedelta(days=(2 - first_wed.weekday()) % 7)
        if first_wed <= now_bahia:
            first_wed = first_wed + timedelta(days=7)
        exp_window = []
        cur_it = first_wed
        while cur_it < next_due and len(exp_window) < 20:
            exp_window.append(cur_it)
            cur_it = cur_it + timedelta(days=7)
        exp_dates = exp_window if exp_window else [first_wed]
        actual_dates = [datetime.fromisoformat(g["startsAt"].replace("Z", "+00:00")).astimezone(BAHIA) for g in ga]
        window_match = len(actual_dates) == len(exp_dates) and all(abs((a - e).total_seconds()) < 2 for a, e in zip(actual_dates, exp_dates))
        ok_en = len(ga) >= 1 and ids_a == ids_b and asc and bahia_wd and future and closes_at_start and list_open_all and window_match
        self.add("B2_B3_ENSURE_NEXT_IDEMPOTENT_3", "B2/B3", "ensure-next mensal garante quartas 20:00 do ciclo de vencimento (variável, mínimo 1) idempotentes e lista aberta",
                 "regressao", {"windowMatch": True, "minCount": 1, "idempotentIds": True, "asc": True, "bahiaWeekdayTime": "quarta 20:00", "closesAtStartsAt": True, "listClosed": False},
                 {"count": len(ga), "expectedWindowCount": len(exp_dates), "windowMatch": window_match, "idempotentIds": ids_a == ids_b, "asc": asc,
                  "bahiaWeekdayTimeOk": bahia_wd, "future": future, "closesAtStartsAt": closes_at_start, "listOpenAll": list_open_all},
                 {"ids": ids_a, "startsAt": [g["startsAt"] for g in ga], "expectedStartsAtBahia": [d.isoformat() for d in exp_dates]},
                 status="passed" if ok_en else "bug_reproduced")

        # RSVP 200 no 1º card mensal mesmo quando cai a menos de 48h (P2-04)
        st_rsvp_en, g_rsvp_en, _ = self.req("POST", f"/api/teams/{T1}/games/{ga[0]['id']}/rsvp", {"status": "confirmed"}, token=P) if ga else (0, {}, {})
        self.add("P2_04_MONTHLY_ENSURE_NEXT_FIRST_RSVP_OPEN", "B2/B3", "RSVP confirm no 1º jogo de ensure-next mensal não toma 409 LIST_CLOSED",
                 "regressao", {"rsvpHttp": 200, "listClosed": False},
                 {"rsvpHttp": st_rsvp_en, "listClosed": g_rsvp_en.get("listClosed") if isinstance(g_rsvp_en, dict) else None, "code": self.code(g_rsvp_en) if st_rsvp_en != 200 else None},
                 {"gameId": ga[0]["id"] if ga else None}, status="passed" if (st_rsvp_en == 200 and g_rsvp_en.get("listClosed") is False) else "bug_reproduced")

        rents = [g["rentAmountCents"] for g in ga]
        self.add("B2_ENSURE_NEXT_RENT_IS_MONTHLY_AMOUNT", "B2/B3", "ensure-next mensal preserva snapshot do campo rentAmountCents (não usado em GenerateCharges)",
                 "regressao", {"gameRentAmountsAll80000": True, "countMatchesGames": True},
                 {"gameRentAmounts": rents, "teamMonthlyRentCents": 80000},
                 {"note": "Campo rentAmountCents do jogo não gera cobrança no mensal pois GenerateCharges é bloqueado (P1-02)."},
                 status="passed" if (len(rents) == len(ga) and len(rents) >= 1 and all(r == 80000 for r in rents)) else "bug_reproduced")

        st_ed, b_ed, _ = self.req("POST", f"/api/teams/{TD}/games/ensure-next", {}, token=P)
        s_all_td, all_td, _ = self.req("GET", f"/api/teams/{TD}/games", token=P)
        self.add("B2_ENSURE_NEXT_DAILY_EMPTY", "B2/B3", "ensure-next em racha diário retorna 200 {games:[]} e não persiste jogos",
                 "regressao", {"http": 200, "games": [], "persistedCount": 0},
                 {"http": st_ed, "games": b_ed.get("games"), "persistedCount": len(all_td.get("games", []))},
                 {}, status="passed" if st_ed == 200 and b_ed.get("games") == [] and len(all_td.get("games", [])) == 0 else "bug_reproduced")

        st_cd_p, bcdp, _ = self.req("POST", f"/api/teams/{T1}/games/confirm-date", {"startsAt": self.future_iso(days=20)}, token=P)
        st_cd_m, bcdm, _ = self.req("POST", f"/api/teams/{T1}/games/confirm-date", {"startsAt": self.future_iso(days=21)}, token=M)
        st_cd_past, _, _ = self.req("POST", f"/api/teams/{T1}/games/confirm-date", {"startsAt": "2020-01-01T20:00:00Z"}, token=P)
        self.add("B2_B3_CONFIRM_DATE_RBAC_AND_MONTHLY_ALLOWED", "B2/B3", "confirm-date: pres/tes 200 (inclusive mensal), membro 403, passado 400",
                 "scope_question", {"presMonthly": 200, "member": 403, "past": 400},
                 {"presMonthly": st_cd_p, "member": st_cd_m, "memberCode": self.code(bcdm), "past": st_cd_past},
                 {"noteFromSpec": "FUT-26 linha 34: rota genérica, não precisa proibir mensal"},
                 status="passed" if st_cd_p == 200 and st_cd_m == 403 and st_cd_past == 400 else "bug_reproduced")

        manual_starts = self.future_iso(days=6, hour_utc=22)
        st_cg_m, cg_m, _ = self.req("POST", f"/api/teams/{T1}/games", {"startsAt": manual_starts, "rentAmountCents": 12345}, token=M)
        self.add("BOOKING_CREATE_GAME_ANY_MEMBER_CUSTOM_RENT", "B2/B3", "POST /games aceita membro comum e grava rentAmountCents enviado",
                 "regressao", {"http": 201, "rentAmountCents": 12345},
                 {"http": st_cg_m, "rentAmountCents": cg_m.get("rentAmountCents")},
                 {"gameId": cg_m.get("id")}, status="passed" if st_cg_m == 201 and cg_m.get("rentAmountCents") == 12345 else "bug_reproduced")

        G_OPEN_RSVP = cg_m["id"]
        _, before_rsvp, _ = self.req("GET", f"/api/teams/{T1}/games/{G_OPEN_RSVP}", token=M)
        had = any(x.get("userId") == m_uid for x in before_rsvp.get("confirmed", []))
        st_rsvp, g_rsvp, _ = self.req("POST", f"/api/teams/{T1}/games/{G_OPEN_RSVP}/rsvp", {"status": "confirmed", "isFirstTime": True}, token=M)
        is_in = any(x.get("userId") == m_uid for x in g_rsvp.get("confirmed", []))
        expected_count = before_rsvp.get("confirmedCount", 0) + (0 if had else 1)
        st_dec, g_dec, _ = self.req("POST", f"/api/teams/{T1}/games/{G_OPEN_RSVP}/rsvp", {"status": "declined"}, token=M)
        still_in = any(x.get("userId") == m_uid for x in g_dec.get("confirmed", []))
        self.add("B2_B3_RSVP_CONFIRM_DECLINE_GET_GAME", "B2/B3", "RSVP confirm/declined atualiza confirmedCount/confirmed e GET Game expõe closesAt/listClosed",
                 "regressao", {"rsvpHttp": 200, "confirmedAfterYes": True, "confirmedCountAfterYes": expected_count, "inConfirmedAfterDecline": False},
                 {"rsvpHttp": st_rsvp, "confirmedAfterYes": is_in, "confirmedCountAfterYes": g_rsvp.get("confirmedCount"),
                  "inConfirmedAfterDecline": still_in, "hasClosesAt": bool(g_rsvp.get("closesAt")), "listClosed": g_rsvp.get("listClosed")},
                 {"declineHttp": st_dec}, status="passed" if (st_rsvp == 200 and is_in and g_rsvp.get("confirmedCount") == expected_count and not still_in and "closesAt" in g_rsvp and "listClosed" in g_rsvp) else "bug_reproduced")

        # Jogo passado SQL -> GET sem upcoming traz em games[0]
        past_game_id = str(uuid.uuid4())
        self.sql(f"INSERT INTO game_sessions (id, team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by) VALUES ('{past_game_id}', '{TD}', now() - interval '10 days', now() - interval '12 days', 'Quadra Antiga', 20000, '{p_uid}')")
        fut_td_st, fut_td, _ = self.req("POST", f"/api/teams/{TD}/games", {"startsAt": self.future_iso(days=9), "rentAmountCents": 22000}, token=P)
        _, games_all_td, _ = self.req("GET", f"/api/teams/{TD}/games", token=P)
        _, games_up_td, _ = self.req("GET", f"/api/teams/{TD}/games?upcoming=true", token=P)
        all_ids = [g["id"] for g in games_all_td.get("games", [])]
        up_ids = [g["id"] for g in games_up_td.get("games", [])]
        self.add("BOOKING_LIST_ALL_INCLUDES_PAST_OLDEST_FIRST", "B2/B3/Caixa", "GET /games sem upcoming traz todos (passado em games[0]); upcoming=true filtra",
                 "regressao", {"firstIsPastGame": True, "pastNotInUpcoming": True},
                 {"firstIsPastGame": bool(all_ids) and all_ids[0] == past_game_id, "pastNotInUpcoming": past_game_id not in up_ids,
                  "allIdsOrder": all_ids, "upcomingCount": len(up_ids)},
                 {"pastGameId": past_game_id, "allStartsAt": [g["startsAt"] for g in games_all_td.get("games", [])]},
                 status="passed" if (all_ids and all_ids[0] == past_game_id and past_game_id not in up_ids) else "bug_reproduced")

        # --- B5 Avulsos ---
        av_starts = self.future_iso(days=12, hour_utc=23)
        _, g_av, _ = self.req("POST", f"/api/teams/{T1}/games", {"startsAt": av_starts, "rentAmountCents": 80000}, token=P)
        G_AV = g_av["id"]
        st_av1, av1, _ = self.req("POST", f"/api/teams/{T1}/games/{G_AV}/avulsos", {"name": "Carla Avulsa QA", "isFirstTime": True}, token=M)
        st_av_dup, b_av_dup, _ = self.req("POST", f"/api/teams/{T1}/games/{G_AV}/avulsos", {"name": "carla avulsa qa", "isFirstTime": False}, token=P)
        st_av_badname, _, _ = self.req("POST", f"/api/teams/{T1}/games/{G_AV}/avulsos", {"name": "A", "isFirstTime": False}, token=P)
        st_av_list_m, av_list_m, _ = self.req("GET", f"/api/teams/{T1}/games/{G_AV}/avulsos", token=M)
        ok_av_create = (st_av1 == 201 and av1.get("amountCents") == 2500 and av1.get("status") == "PENDING"
                        and av1.get("isFirstTime") is True and st_av_dup == 409 and self.code(b_av_dup) == "AVULSO_EXISTS"
                        and st_av_badname == 400 and st_av_list_m == 200 and len(av_list_m.get("avulsos", [])) == 1)
        self.add("B5_AVULSO_SNAPSHOT_AND_RBAC_CREATE", "B5", "Avulso herda valorAvulsoCents (snapshot), qualquer membro cria/lê, dup 409, nome curto 400",
                 "regressao", {"memberCreateHttp": 201, "amountCents": 2500, "duplicate": 409, "dupCode": "AVULSO_EXISTS", "badName": 400},
                 {"memberCreateHttp": st_av1, "amountCents": av1.get("amountCents"), "isFirstTime": av1.get("isFirstTime"),
                  "duplicate": st_av_dup, "dupCode": self.code(b_av_dup), "badName": st_av_badname, "listByMember": st_av_list_m},
                 {"avulso": av1}, status="passed" if ok_av_create else "bug_reproduced")

        bal_l0, led_l0 = self.ledger(T1, P)[0], self.ledger(T1, P)[1]
        st_av_mem_settle, bams, _ = self.req("POST", f"/api/teams/{T1}/avulsos/{av1['id']}/settle", {}, token=M)
        st_av_pres_settle, baps, _ = self.req("POST", f"/api/teams/{T1}/avulsos/{av1['id']}/settle", {}, token=P)
        st_av_settle_repeat, bapr, _ = self.req("POST", f"/api/teams/{T1}/avulsos/{av1['id']}/settle", {}, token=P)
        _, av2, _ = self.req("POST", f"/api/teams/{T1}/games/{G_AV}/avulsos", {"name": "Beto Avulso QA", "isFirstTime": False}, token=P)
        st_av_treas_settle, bats, _ = self.req("POST", f"/api/teams/{T1}/avulsos/{av2['id']}/settle", {}, token=T)
        led_l1 = self.ledger(T1, P)[1]
        expected_av_credit = (av1.get("amountCents") or 0) + (av2.get("amountCents") or 0)
        ok_av_settle = (st_av_mem_settle == 403 and self.code(bams) == "FORBIDDEN_ROLE" and st_av_pres_settle == 200 and baps.get("status") == "PAID"
                        and bapr.get("paidAt") == baps.get("paidAt") and st_av_treas_settle == 200
                        and led_l1.get("balanceCents") - led_l0.get("balanceCents") == expected_av_credit
                        and len(led_l1.get("entries", [])) == len(led_l0.get("entries", [])) + 2)
        self.add("B5_AVULSO_SETTLE_RBAC_AND_LEDGER_ISOLATED", "B5", "Baixa de avulso por pres/tes (membro 403), idempotente e creditando balanceCents do Caixa 1x",
                 "regressao", {"memberSettle": 403, "presidentSettle": 200, "treasurerSettle": 200, "status": "PAID", "ledgerBalanceDelta": expected_av_credit},
                 {"memberSettle": st_av_mem_settle, "memberCode": self.code(bams), "presidentSettle": st_av_pres_settle,
                  "treasurerSettle": st_av_treas_settle, "status": baps.get("status"),
                  "ledgerBalanceBefore": led_l0.get("balanceCents"), "ledgerBalanceAfter": led_l1.get("balanceCents"),
                  "ledgerBalanceDelta": led_l1.get("balanceCents") - led_l0.get("balanceCents")},
                 {"ledgerEntriesBefore": len(led_l0.get("entries", [])), "ledgerEntriesAfter": len(led_l1.get("entries", []))},
                 notes="Decisão PO 2026-12-30: avulso credita ledger_entries 1x. ID histórico mantido. A4 payment-tasks segue isolado (verificado em A4_PAYMENT_TASKS_BALANCE_ISOLATION).",
                 status="passed" if ok_av_settle else "bug_reproduced")

        _, g_d_av, _ = self.req("POST", f"/api/teams/{TD}/games", {"startsAt": self.future_iso(days=8), "rentAmountCents": 20000}, token=P)
        st_daily_av, b_daily_av, _ = self.req("POST", f"/api/teams/{TD}/games/{g_d_av['id']}/avulsos", {"name": "Avulso Diario", "isFirstTime": False}, token=P)
        st_daily_av_list, b_daily_list, _ = self.req("GET", f"/api/teams/{TD}/games/{g_d_av['id']}/avulsos", token=P)
        self.add("B5_AVULSO_DAILY_REJECTED_422", "B5", "POST avulso em time diário retorna 422 AVULSO_ONLY_MONTHLY (escopo mensal FUT-27)",
                 "scope_question", {"createHttp": 422, "code": "AVULSO_ONLY_MONTHLY", "getListHttp": 200},
                 {"createHttp": st_daily_av, "code": self.code(b_daily_av), "getListHttp": st_daily_av_list},
                 {"specRef": "FUT-27 linha 24 exige SOMENTE em racha mensal e GET funciona inclusive em diário"},
                 status="passed" if st_daily_av == 422 and self.code(b_daily_av) == "AVULSO_ONLY_MONTHLY" and st_daily_av_list == 200 else "bug_reproduced")

        # --- Caixa / Ledger / Tasks ---
        # P1-02: no mensal, GenerateCharges é bloqueado com 422 MONTHLY_USE_MONTHLY_FEES (pres/tes), GET legível
        G_M = ga[0]["id"] if ga else None
        st_mch_p, bmch_p, _ = self.req("POST", f"/api/teams/{T1}/games/{G_M}/charges", {}, token=P)
        st_mch_t, bmch_t, _ = self.req("POST", f"/api/teams/{T1}/games/{G_M}/charges", {}, token=T)
        st_mch_get, bmch_get, _ = self.req("GET", f"/api/teams/{T1}/games/{G_M}/charges", token=T)
        mch_rows = bmch_get.get("charges", []) if isinstance(bmch_get, dict) else None
        self.add("P1_02_MONTHLY_GENERATE_CHARGES_BLOCKED", "Caixa/P1-02", "GenerateCharges em racha mensal retorna 422 MONTHLY_USE_MONTHLY_FEES para pres/tes e não grava charges",
                 "regressao", {"presHttp": 422, "treasHttp": 422, "code": "MONTHLY_USE_MONTHLY_FEES", "listHttp": 200, "chargesCreated": 0},
                 {"presHttp": st_mch_p, "treasHttp": st_mch_t, "presCode": self.code(bmch_p), "treasCode": self.code(bmch_t),
                  "listHttp": st_mch_get, "chargesCountAfter": len(mch_rows) if mch_rows is not None else None},
                 {"gameId": G_M}, status="passed" if (st_mch_p == 422 and st_mch_t == 422 and self.code(bmch_t) == "MONTHLY_USE_MONTHLY_FEES" and st_mch_get == 200 and mch_rows == []) else "bug_reproduced")

        # Rateio legado por jogo continua no racha DIÁRIO (TD), com RBAC pres/tes
        g_ch_starts = self.future_iso(days=15, hour_utc=22)
        _, g_ch, _ = self.req("POST", f"/api/teams/{TD}/games", {"startsAt": g_ch_starts, "rentAmountCents": 10001}, token=P)
        G_CH = g_ch["id"]
        _, ext_ch, _ = self.req("POST", f"/api/teams/{TD}/externals", {"nickname": "Externo Cota Cx"}, token=P)
        EXT_CH = ext_ch["id"]
        self.req("POST", f"/api/teams/{TD}/games/{G_CH}/rsvp", {"status": "confirmed"}, token=P)
        self.req("POST", f"/api/teams/{TD}/games/{G_CH}/rsvp", {"status": "confirmed"}, token=M)
        self.req("POST", f"/api/teams/{TD}/games/{G_CH}/rsvp", {"status": "confirmed", "guestName": "Convidada Cx"}, token=P)
        _, g_ch_detail, _ = self.req("GET", f"/api/teams/{TD}/games/{G_CH}", token=T)
        st_ch_p, bch_p, _ = self.req("POST", f"/api/teams/{TD}/games/{G_CH}/charges", {}, token=P)
        st_ch_t, bch_t, _ = self.req("POST", f"/api/teams/{TD}/games/{G_CH}/charges", {}, token=T)
        charges = bch_t.get("charges", []) if isinstance(bch_t, dict) else []
        sum_ch = sum(c["amountCents"] for c in charges)
        has_null_uid = any(c.get("userId") is None for c in charges)
        self.add("LEGACY_CHARGES_RBAC_AND_SPLIT_WITH_EXTERNALS", "Caixa/FUT-05", "Charges no diário: pres ou tes geram (200 idempotente, membro 403), divide por RSVP confirmado incluindo userId null",
                 "regressao", {"presGenerate": 200, "treasurerGenerate": 200, "chargeCount": g_ch_detail.get("confirmedCount"), "sumAmount": 10001, "hasNullUserId": True},
                 {"presGenerate": st_ch_p, "treasurerGenerate": st_ch_t, "chargeCount": len(charges),
                  "expectedConfirmedCount": g_ch_detail.get("confirmedCount"), "sumAmount": sum_ch, "hasNullUserId": has_null_uid},
                 {"charges": [{k: c.get(k) for k in ("id", "userId", "displayName", "amountCents", "status")} for c in charges]},
                 notes=f"Externo {EXT_CH} no racha diário recebeu RSVP confirmado automático; divisão inclui convidada e externo.",
                 status="passed" if (st_ch_p == 200 and st_ch_t == 200 and len(charges) == g_ch_detail.get("confirmedCount") and sum_ch == 10001 and has_null_uid) else "bug_reproduced")

        led_c0 = self.ledger(TD, T)[1]
        target_charge = next((c for c in charges if c["userId"] is not None), charges[0] if charges else None)
        if target_charge:
            st_cs_p, _bcs_p, _ = self.req("POST", f"/api/teams/{TD}/charges/{target_charge['id']}/settle", {}, token=P)
            st_cs_t, bcs_t, _ = self.req("POST", f"/api/teams/{TD}/charges/{target_charge['id']}/settle", {}, token=T)
            led_c1 = self.ledger(TD, T)[1]
            st_cr_t, bcr_t, _ = self.req("POST", f"/api/teams/{TD}/charges/{target_charge['id']}/reverse", {"note": "Estorno QA"}, token=T)
            led_c2 = self.ledger(TD, T)[1]
        else:
            st_cs_p = st_cs_t = st_cr_t = 0
            bcs_t = bcr_t = {}
            led_c1 = led_c2 = {}
        # também verifica que membro NÃO baixa nem gera charge no diário (403)
        st_ch_mem, _bcm, _ = self.req("POST", f"/api/teams/{TD}/games/{G_CH}/charges", {}, token=M)
        delta1 = led_c1.get("balanceCents", 0) - led_c0.get("balanceCents", 0)
        ok_cr = (st_cs_p == 200 and st_cs_t == 200 and bcs_t.get("status") == "PAID" and delta1 == (target_charge or {}).get("amountCents")
                 and st_cr_t == 200 and led_c2.get("balanceCents") == led_c0.get("balanceCents") and st_ch_mem == 403)
        self.add("LEGACY_CHARGE_SETTLE_REVERSE_LEDGER", "Caixa/FUT-06", "Settle/reverse por pres/tes alteram e restauram balanceCents no ledger (membro 403)",
                 "regressao", {"presSettle": 200, "treasSettle": 200, "memberGenerate": 403, "balanceDeltaOnSettle": (target_charge or {}).get("amountCents"), "balanceRestoredOnReverse": True},
                 {"presSettle": st_cs_p, "treasSettle": st_cs_t, "memberGenerate": st_ch_mem, "balanceDeltaOnSettle": delta1,
                  "reverseHttp": st_cr_t, "reverseStatus": bcr_t.get("status") if isinstance(bcr_t, dict) else None,
                  "balanceRestoredOnReverse": led_c2.get("balanceCents") == led_c0.get("balanceCents")},
                 {"reverseBodyKeys": list(bcr_t.keys()) if isinstance(bcr_t, dict) else [], "entriesAfterReverse": len(led_c2.get("entries", []))},
                 status="passed" if ok_cr else "bug_reproduced")

        st_tasks_gen, btg, _ = self.req("POST", f"/api/teams/{TD}/games/{G_CH}/tasks", {}, token=M)
        tks = btg.get("tasks", []) if isinstance(btg, dict) else []
        kinds = {x.get("kind") for x in tks}
        t0 = tks[0] if tks else {}
        st_t_wo, bt_wo, _ = self.req("PATCH", f"/api/teams/{TD}/tasks/{t0.get('id')}", {"status": "done"}, token=M) if t0 else (0, {}, {})
        st_t_assign, bt_a, _ = self.req("PATCH", f"/api/teams/{TD}/tasks/{t0.get('id')}", {"assigneeId": m_uid}, token=M) if t0 else (0, {}, {})
        st_t_done, bt_d, _ = self.req("PATCH", f"/api/teams/{TD}/tasks/{t0.get('id')}", {"status": "done"}, token=M) if t0 else (0, {}, {})
        st_t_unassign, bt_u, _ = self.req("PATCH", f"/api/teams/{TD}/tasks/{t0.get('id')}", {"assigneeId": None}, token=M) if t0 else (0, {}, {})
        expected_kinds = {"bola", "coletes", "pagar_aluguel", "levar_caixa", "sumula"}
        ok_tasks = (st_tasks_gen == 200 and len(tks) == 5 and kinds == expected_kinds and st_t_wo == 422 and self.code(bt_wo) == "ASSIGNEE_REQUIRED"
                    and st_t_assign == 200 and st_t_done == 200 and bt_d.get("status") == "done" and st_t_unassign == 200 and bt_u.get("status") == "open" and bt_u.get("assigneeId") is None)
        self.add("TASKS_GENERATE_5_AND_ASSIGNEE_REQUIRED", "Tarefas/FUT-07/FUT-08", "Gera 5 tarefas; status done sem responsável -> 422 ASSIGNEE_REQUIRED",
                 "regressao", {"generate": 200, "count": 5, "doneWithoutAssignee": 422, "code": "ASSIGNEE_REQUIRED", "assignAndDone": 200},
                 {"generate": st_tasks_gen, "count": len(tks), "doneWithoutAssignee": st_t_wo, "code": self.code(bt_wo),
                  "assignHttp": st_t_assign, "doneHttp": st_t_done, "unassignHttp": st_t_unassign,
                  "afterUnassignStatus": bt_u.get("status"), "afterUnassignAssignee": bt_u.get("assigneeId")},
                 {"kinds": sorted(kinds)}, status="passed" if ok_tasks else "bug_reproduced")

        self.write_report()

    def write_report(self):
        order = {"passed": 0, "bug_reproduced": 0, "failed_infra": 0}
        for c in self.checks:
            order[c["status"]] = order.get(c["status"], 0) + 1
        payload = {
            "suite": "smoke_http",
            "status": "passed" if order["failed_infra"] == 0 else "failed_infra",
            "label": self.label,
            "baseUrl": self.base,
            "generatedAt": datetime.now(timezone.utc).isoformat(),
            "currentMonth": self.current_month,
            "summary": {"total": len(self.checks), **order},
            "checks": self.checks,
        }
        self.out.parent.mkdir(parents=True, exist_ok=True)
        self.out.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        print(f"[{self.label}] RESUMO {payload['summary']} -> {self.out}", flush=True)


def main():
    args = parse_args()
    s = Suite(args)
    try:
        s.run()
    except Exception as e:
        s.add("SMOKE_UNCAUGHT_SCRIPT_ERROR", "Harness", "Exceção não tratada no script smoke",
              "regressao", "Suite concluir sem exceção de código", {"error": f"{type(e).__name__}: {e}"},
              {"traceback": traceback.format_exc(limit=10)}, notes="Erro do próprio harness, não evidência de bug de produto.", status="failed_infra")
        s.write_report()
    has_infra_items = any(c["status"] == "failed_infra" for c in s.checks)
    return 2 if has_infra_items else 0


if __name__ == "__main__":
    sys.exit(main())
