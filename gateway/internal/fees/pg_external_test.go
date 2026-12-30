package fees

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func (e *pgFeeEnv) newExternal(t *testing.T, teamID, nickname string, active bool) string {
	t.Helper()
	var id string
	err := e.pool.QueryRow(context.Background(), `INSERT INTO team_externals (team_id, nickname, active, created_by)
VALUES ($1, $2, $3, $4) RETURNING id`, teamID, nickname, active, e.users["treas"]).Scan(&id)
	if err != nil {
		t.Fatalf("inserir externo %s: %v", nickname, err)
	}
	return id
}

func TestPgUnicidadeParcialExternalENullUserNaoColide(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	teamID := e.newTeam(t, "mensal", "sábado", 80000, &day, map[string]string{"treas": "tesoureira"})
	ext1 := e.newExternal(t, teamID, "Ext 1", true)
	ext2 := e.newExternal(t, teamID, "Ext 2", true)
	ctx := context.Background()

	for _, extID := range []string{ext1, ext2} {
		if _, err := e.pool.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, external_id, amount_cents)
VALUES ($1, '2027-02-01', NULL, $2, 1000)`, teamID, extID); err != nil {
			t.Fatalf("externos distintos com user_id NULL colidiram: %v", err)
		}
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, external_id, amount_cents)
VALUES ($1, '2027-02-01', NULL, $2, 2000)`, teamID, ext1); err == nil {
		t.Fatal("segundo insert com mesmo external_id deveria falhar no índice único parcial")
	}
}

func TestPgRateioExternosMesCincoSemanasESettleConcorrente(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	teamID := e.newTeam(t, "mensal", "sábado", 80002, &day, map[string]string{"treas": "tesoureira"})
	ext1 := e.newExternal(t, teamID, "Ext A", true)
	ext2 := e.newExternal(t, teamID, "Ext B", true)
	e.newExternal(t, teamID, "Ext Off", false)
	ctx := context.Background()

	// jan/2027 tem 5 sábados; U = 1 membro + 2 externos ativos (externo inativo excluído).
	// Ordem fixa: membro -> 26668, depois ext1/ext2 em ordem de UUID -> 26667 cada.
	ts, _ := time.Parse(time.RFC3339, "2027-01-15T12:00:00Z")
	h := e.handlerAt(ts)
	url := "/api/teams/" + teamID + "/monthly-fees?month=2027-01"
	st, body := e.do(t, h, http.MethodGet, url, "treas", "")
	if st != 200 {
		t.Fatalf("GET status %d: %s", st, body)
	}
	var res MonthlyFeesResponse
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatal(err)
	}
	if res.MonthlyTargetCents != 80002 || res.BaseAmountCents != 26667 || len(res.Fees) != 3 {
		t.Fatalf("resumo com externos inesperado: %+v", res)
	}
	gotAmount := map[string]int64{}
	for _, f := range res.Fees {
		if f.IsExternal {
			if f.UserID != nil || f.ExternalID == nil || f.Role != nil {
				t.Fatalf("campos de externo inválidos: %+v", f)
			}
			gotAmount[*f.ExternalID] = f.AmountCents
		} else if f.ExternalID != nil || f.UserID == nil || f.Role == nil {
			t.Fatalf("campos de membro inválidos: %+v", f)
		} else {
			gotAmount[*f.UserID] = f.AmountCents
		}
	}
	var memberAmount int64
	_ = e.pool.QueryRow(ctx, `SELECT amount_cents FROM monthly_fees WHERE team_id=$1 AND reference_month='2027-01-01' AND user_id IS NOT NULL`, teamID).Scan(&memberAmount)
	if memberAmount != 26668 || gotAmount[ext1]+gotAmount[ext2] != 53334 || gotAmount[ext1] != 26667 || gotAmount[ext2] != 26667 {
		t.Fatalf("rateio/resto incorreto: member=%d amounts=%v", memberAmount, gotAmount)
	}

	// Settle externo concorrente preserva paidAt original.
	settleURL := "/api/teams/" + teamID + "/monthly-fees/externals/" + ext1 + "/settle"
	results := make(chan time.Time, 6)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			hi := e.handlerAt(time.Date(2027, 1, 10+i, 9, 0, 0, 0, time.UTC))
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, settleURL, bytes.NewBufferString(`{"month":"2027-01"}`))
			pair, _ := e.tokens.IssuePair(e.users["treas"], "t@fees.test", "treas")
			req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
			hi.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("settle externo concorrente status %d: %s", rec.Code, rec.Body.String())
				return
			}
			var out ExternalSettleResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Errorf("decode: %v", err)
				return
			}
			results <- out.PaidAt.UTC()
		}(i)
	}
	wg.Wait()
	close(results)
	seen := map[int64]bool{}
	for tm := range results {
		seen[tm.UnixNano()] = true
	}
	if len(seen) != 1 {
		t.Fatalf("settle externo concorrente devolveu paidAt distintos: %v", seen)
	}
	var ledgerCount, chargeCount int
	var ledgerSum int64
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(signed_amount_cents), 0) FROM ledger_entries WHERE team_id = $1 AND kind = 'monthly_fee_payment'`, teamID).Scan(&ledgerCount, &ledgerSum)
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM charges WHERE team_id = $1`, teamID).Scan(&chargeCount)
	if ledgerCount != 1 || ledgerSum != 26667 || chargeCount != 0 {
		t.Fatalf("ledger/charges após settle externo inesperado: count=%d sum=%d charges=%d", ledgerCount, ledgerSum, chargeCount)
	}
}

func TestPgPaidCentsExMembroEExternoInativoENaoAlteraLinhasAntigas(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	members := map[string]string{"treas": "tesoureira", "mem1": "membro", "mem2": "membro"}
	teamID := e.newTeam(t, "mensal", "sábado", 100000, &day, members)
	extID := e.newExternal(t, teamID, "Externo Pago", true)
	otherTeam := e.newTeam(t, "mensal", "sábado", 80000, &day, map[string]string{"out": "tesoureira"})
	otherExt := e.newExternal(t, otherTeam, "Externo Outro Time", true)
	ctx := context.Background()
	ts, _ := time.Parse(time.RFC3339, "2027-02-15T12:00:00Z")
	h := e.handlerAt(ts)
	base := "/api/teams/" + teamID + "/monthly-fees"

	st, body := e.do(t, h, http.MethodGet, base+"?month=2027-02", "mem2", "")
	if st != 200 {
		t.Fatalf("GET inicial %d: %s", st, body)
	}
	var before MonthlyFeesResponse
	_ = json.Unmarshal(body, &before)
	if before.MonthlyTargetCents != 100000 || len(before.Fees) != 4 {
		t.Fatalf("meta deve ser 100000 sem multiplicar (3 membros + 1 externo): %+v", before)
	}
	if st, body = e.do(t, h, http.MethodPost, base+"/"+e.users["mem1"]+"/settle", "treas", `{"month":"2027-02"}`); st != 200 {
		t.Fatalf("settle membro %d: %s", st, body)
	}
	if st, body = e.do(t, h, http.MethodPost, base+"/externals/"+extID+"/settle", "treas", `{"month":"2027-02"}`); st != 200 {
		t.Fatalf("settle externo %d: %s", st, body)
	}
	if _, err := e.pool.Exec(ctx, `DELETE FROM memberships WHERE team_id = $1 AND user_id = $2`, teamID, e.users["mem1"]); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE team_externals SET active = false, removed_at = now() WHERE id = $1`, extID); err != nil {
		t.Fatal(err)
	}

	st, body = e.do(t, h, http.MethodGet, base+"?month=2027-02", "mem2", "")
	if st != 200 {
		t.Fatalf("GET após saída %d: %s", st, body)
	}
	var after MonthlyFeesResponse
	_ = json.Unmarshal(body, &after)
	// 4 parcelas de 25000: 2 pagas = 50000; paidCents continua 50000.
	if after.PaidCents != 50000 || after.RemainingCents != 50000 || len(after.Fees) != 4 {
		t.Fatalf("P3-02 SQL falhou: %+v", after)
	}
	// Inativo não pode receber baixa nova.
	if st, _ = e.do(t, h, http.MethodPost, base+"/externals/"+extID+"/settle", "treas", `{"month":"2027-02"}`); st != 404 {
		t.Fatalf("externo inativo settle esperado 404, veio %d", st)
	}
	// Externo de outro time retorna 404; ator sem membership no time retorna 403.
	if st, _ = e.do(t, h, http.MethodPost, base+"/externals/"+otherExt+"/settle", "treas", `{}`); st != 404 {
		t.Fatalf("externo cross-team esperado 404, veio %d", st)
	}
	otherURL := "/api/teams/" + otherTeam + "/monthly-fees/externals/" + otherExt + "/settle"
	if st, _ = e.do(t, h, http.MethodPost, otherURL, "treas", `{}`); st != 403 {
		t.Fatalf("ator sem membership esperado 403, veio %d", st)
	}
	// Membro recebe FORBIDDEN_ROLE; presidente recebe 200.
	localExt := e.newExternal(t, teamID, "Externo Local", true)
	presLocalExt := e.newExternal(t, teamID, "Externo Pres", true)
	for _, tc := range []struct {
		role, extID string
		want        int
	}{
		{"presidente", presLocalExt, 200},
		{"membro", localExt, 403},
	} {
		uid := e.newUser(t, "role-"+tc.role)
		if _, err := e.pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`, teamID, uid, tc.role); err != nil {
			t.Fatal(err)
		}
		pair, _ := e.tokens.IssuePair(uid, "r@fees.test", "r")
		req := httptest.NewRequest(http.MethodPost, base+"/externals/"+tc.extID+"/settle", nil)
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want || (tc.want == 403 && errorCodeFromBody(t, rec.Body.Bytes()) != "FORBIDDEN_ROLE") {
			t.Fatalf("role %s esperado %d, veio %d %s", tc.role, tc.want, rec.Code, rec.Body.String())
		}
	}
}

func errorCodeFromBody(t *testing.T, body []byte) string {
	t.Helper()
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	return out.Error.Code
}
