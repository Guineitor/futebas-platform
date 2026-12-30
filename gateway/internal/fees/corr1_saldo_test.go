package fees

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestPgPresidenteBaixaESaldoLedgerIdempotenteConcorrente(t *testing.T) {
	e := newPgFeeEnv(t)
	ctx := context.Background()
	day := 10
	teamID := e.newTeam(t, "mensal", "sábado", 120000, &day, map[string]string{
		"pres": "presidente", "treas": "tesoureira", "mem1": "membro", "mem2": "membro",
	})
	extID := e.newExternal(t, teamID, "Externo Caixa", true)
	ts := time.Date(2027, 5, 15, 12, 0, 0, 0, time.UTC)
	h := e.handlerAt(ts)

	// Gera as cotas do mês (4 participantes: 4 membros + 1 externo = 5 parcelas de 24000).
	st, body := e.do(t, h, http.MethodGet, "/api/teams/"+teamID+"/monthly-fees?month=2027-05", "mem2", "")
	if st != http.StatusOK {
		t.Fatalf("GET mensalidades: %d %s", st, body)
	}

	memberSettleURL := "/api/teams/" + teamID + "/monthly-fees/" + e.users["mem1"] + "/settle"
	st, body = e.do(t, h, http.MethodPost, memberSettleURL, "pres", `{"month":"2027-05"}`)
	if st != http.StatusOK {
		t.Fatalf("presidente settle membro: %d %s", st, body)
	}
	// membro comum continua 403.
	if st, body = e.do(t, h, http.MethodPost, memberSettleURL, "mem2", `{"month":"2027-05"}`); st != http.StatusForbidden || errorCodeFromBody(t, body) != "FORBIDDEN_ROLE" {
		t.Fatalf("membro settle esperado 403 FORBIDDEN_ROLE, veio %d %s", st, body)
	}

	balance := func() (int64, int) {
		t.Helper()
		var sum int64
		var n int
		if err := e.pool.QueryRow(ctx, `SELECT COALESCE(SUM(signed_amount_cents), 0), COUNT(*) FROM ledger_entries WHERE team_id = $1`, teamID).Scan(&sum, &n); err != nil {
			t.Fatal(err)
		}
		return sum, n
	}
	sum0, n0 := balance()
	if sum0 != 24000 || n0 != 1 {
		t.Fatalf("saldo após 1ª baixa de membro esperado 24000/1, veio %d/%d", sum0, n0)
	}

	// Concorrência repetida em membro (presidente e tesoureira misturados): saldo não duplica.
	runConcurrent := func(url string) {
		t.Helper()
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				actor := "pres"
				if i%2 == 1 {
					actor = "treas"
				}
				st, b := e.do(t, e.handlerAt(ts.Add(time.Duration(i)*time.Minute)), http.MethodPost, url, actor, `{"month":"2027-05"}`)
				if st != http.StatusOK {
					t.Errorf("baixa concorrente falhou: %d %s", st, b)
				}
			}(i)
		}
		wg.Wait()
	}
	runConcurrent(memberSettleURL)
	if sum, n := balance(); sum != sum0 || n != n0 {
		t.Fatalf("baixa concorrente/repetida duplicou crédito de membro: sum=%d n=%d", sum, n)
	}

	extSettleURL := "/api/teams/" + teamID + "/monthly-fees/externals/" + extID + "/settle"
	runConcurrent(extSettleURL)
	sumAfter, nAfter := balance()
	if sumAfter != 48000 || nAfter != 2 {
		t.Fatalf("saldo após baixas concorrentes de externo esperado 48000/2, veio %d/%d", sumAfter, nAfter)
	}
	var mfLinked int
	if err := e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM ledger_entries WHERE team_id = $1 AND kind = 'monthly_fee_payment' AND monthly_fee_id IS NOT NULL AND game_avulso_id IS NULL AND created_by IN ($2, $3)`, teamID, e.users["pres"], e.users["treas"]).Scan(&mfLinked); err != nil || mfLinked != 2 {
		t.Fatalf("vínculos monthly_fee_id/created_by inválidos: %d err=%v", mfLinked, err)
	}
}
