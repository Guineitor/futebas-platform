package ledger

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGetLedgerPaginationFake(t *testing.T) {
	e := newTestEnv(t)
	base := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	for i := 1; i <= 25; i++ {
		e.repo.entries = append(e.repo.entries, LedgerEntry{
			ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", i), TeamID: teamA,
			Kind: KindChargePayment, SignedAmountCents: 100, CreatedBy: uTreasA, CreatedAt: base,
		})
	}
	e.repo.entries = append(e.repo.entries, LedgerEntry{
		ID: "00000000-0000-0000-0000-999999999999", TeamID: teamB,
		Kind: KindChargePayment, SignedAmountCents: 99999, CreatedBy: uTreasB, CreatedAt: base,
	})

	fetch := func(query string) (LedgerResponse, []byte) {
		code, raw := e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger"+query, uMemA, nil)
		e.mustCode(t, code, http.StatusOK, raw)
		var res LedgerResponse
		decodeInto(t, raw, &res)
		if res.Entries == nil {
			t.Fatalf("entries nunca pode ser nil/null: %s", string(raw))
		}
		return res, raw
	}

	p1, _ := fetch("?limit=10&offset=0")
	if len(p1.Entries) != 10 || !p1.HasMore || p1.BalanceCents != 2500 {
		t.Fatalf("página 1 incorreta: len=%d hasMore=%v balance=%d", len(p1.Entries), p1.HasMore, p1.BalanceCents)
	}
	if !strings.HasSuffix(p1.Entries[0].ID, "000000000025") || !strings.HasSuffix(p1.Entries[9].ID, "000000000016") {
		t.Fatalf("desempate por id DESC incorreto na página 1: %s..%s", p1.Entries[0].ID, p1.Entries[9].ID)
	}

	p2, _ := fetch("?limit=10&offset=10")
	if len(p2.Entries) != 10 || !p2.HasMore {
		t.Fatalf("página 2 incorreta: len=%d hasMore=%v", len(p2.Entries), p2.HasMore)
	}
	if !strings.HasSuffix(p2.Entries[0].ID, "000000000015") || !strings.HasSuffix(p2.Entries[9].ID, "000000000006") {
		t.Fatalf("página 2 fora de ordem: %s..%s", p2.Entries[0].ID, p2.Entries[9].ID)
	}
	seen := map[string]bool{}
	for _, en := range p1.Entries {
		seen[en.ID] = true
	}
	for _, en := range p2.Entries {
		if seen[en.ID] {
			t.Fatalf("entrada repetida entre páginas: %s", en.ID)
		}
		seen[en.ID] = true
	}

	p3, _ := fetch("?limit=10&offset=20")
	if len(p3.Entries) != 5 || p3.HasMore || p3.BalanceCents != 2500 {
		t.Fatalf("página 3 (última) incorreta: len=%d hasMore=%v", len(p3.Entries), p3.HasMore)
	}
	for _, en := range p3.Entries {
		seen[en.ID] = true
	}
	if len(seen) != 25 {
		t.Fatalf("união das páginas deveria ter 25 itens únicos, tem %d", len(seen))
	}

	empty, raw := fetch("?limit=10&offset=999")
	if len(empty.Entries) != 0 || empty.HasMore || empty.BalanceCents != 2500 || !strings.Contains(string(raw), `"entries":[]`) {
		t.Fatalf("offset além do total deveria retornar entries [] e hasMore=false: %s", string(raw))
	}
}

func TestGetLedgerDefaultRetrocompatibleFake(t *testing.T) {
	e := newTestEnv(t)
	base := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	var total int64
	for i := 1; i <= 55; i++ {
		amt := int64(i * 100)
		total += amt
		e.repo.entries = append(e.repo.entries, LedgerEntry{
			ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", i), TeamID: teamA,
			Kind: KindChargePayment, SignedAmountCents: amt, CreatedBy: uTreasA, CreatedAt: base.Add(time.Duration(i) * time.Second),
		})
	}
	code, raw := e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger", uMemA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	var keys map[string]json.RawMessage
	decodeInto(t, raw, &keys)
	for _, k := range []string{"balanceCents", "entries", "hasMore"} {
		if _, ok := keys[k]; !ok {
			t.Fatalf("chave %q ausente no JSON: %s", k, string(raw))
		}
	}
	var res LedgerResponse
	decodeInto(t, raw, &res)
	if len(res.Entries) != 50 || !res.HasMore || res.BalanceCents != total {
		t.Fatalf("GET /ledger sem params: len=%d (esperado 50), hasMore=%v, balance=%d (esperado %d)", len(res.Entries), res.HasMore, res.BalanceCents, total)
	}
	if !strings.HasSuffix(res.Entries[0].ID, "000000000055") {
		t.Fatalf("primeiro item deveria ser o mais recente: %s", res.Entries[0].ID)
	}

	code, raw = e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger?limit=100&offset=0", uMemA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	decodeInto(t, raw, &res)
	if len(res.Entries) != 55 || res.HasMore {
		t.Fatalf("limit=100 deveria aceitar e devolver os 55 sem hasMore: len=%d hasMore=%v", len(res.Entries), res.HasMore)
	}
}

func TestGetLedgerValidationFake(t *testing.T) {
	e := newTestEnv(t)
	for _, q := range []string{"limit=0", "limit=abc", "limit=101", "limit=-5", "offset=-1", "offset=xyz"} {
		code, raw := e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger?"+q, uMemA, nil)
		e.mustCode(t, code, http.StatusBadRequest, raw)
		if got := errorCode(t, raw); got != "VALIDATION_ERROR" {
			t.Fatalf("query %s: code=%q esperado VALIDATION_ERROR", q, got)
		}
		var body struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		decodeInto(t, raw, &body)
		if body.Error.Message == "" {
			t.Fatalf("query %s: message vazia", q)
		}
	}

	code, raw := e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger?limit=10&offset=0", uTreasB, nil)
	e.mustCode(t, code, http.StatusForbidden, raw)
}

func TestGetLedgerPaginationPG(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	for i := 1; i <= 25; i++ {
		_, err := e.pool.Exec(ctx, `INSERT INTO ledger_entries (id, team_id, kind, signed_amount_cents, note, created_by, created_at)
VALUES ($1, $2, 'charge_payment', 100, 'pg paginação', $3, '2026-12-28T12:00:00Z')`,
			fmt.Sprintf("00000000-0000-0000-0000-%012d", i), e.teamA, e.users["treasA"])
		if err != nil {
			t.Fatalf("inserir ledger_entry: %v", err)
		}
	}

	fetch := func(query string) LedgerResponse {
		code, raw := e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger"+query, nil)
		if code != http.StatusOK {
			t.Fatalf("status=%d body=%s", code, string(raw))
		}
		var res LedgerResponse
		decodeInto(t, raw, &res)
		if res.Entries == nil {
			t.Fatalf("entries null no PG: %s", string(raw))
		}
		return res
	}

	p1 := fetch("?limit=10&offset=0")
	if len(p1.Entries) != 10 || !p1.HasMore || p1.BalanceCents != 2500 {
		t.Fatalf("PG página 1: len=%d hasMore=%v balance=%d", len(p1.Entries), p1.HasMore, p1.BalanceCents)
	}
	if !strings.HasSuffix(p1.Entries[0].ID, "000000000025") || !strings.HasSuffix(p1.Entries[9].ID, "000000000016") {
		t.Fatalf("PG ordem página 1 incorreta: %s..%s", p1.Entries[0].ID, p1.Entries[9].ID)
	}
	p2 := fetch("?limit=10&offset=10")
	if len(p2.Entries) != 10 || !p2.HasMore || !strings.HasSuffix(p2.Entries[0].ID, "000000000015") || !strings.HasSuffix(p2.Entries[9].ID, "000000000006") {
		t.Fatalf("PG página 2 incorreta: %+v", p2)
	}
	p3 := fetch("?limit=10&offset=20")
	if len(p3.Entries) != 5 || p3.HasMore {
		t.Fatalf("PG página 3 incorreta: len=%d hasMore=%v", len(p3.Entries), p3.HasMore)
	}

	all := fetch("")
	if len(all.Entries) != 25 || all.HasMore || all.BalanceCents != 2500 {
		t.Fatalf("PG GET /ledger default incorreto: len=%d hasMore=%v balance=%d", len(all.Entries), all.HasMore, all.BalanceCents)
	}

	for _, q := range []string{"limit=101", "limit=0", "offset=-1", "offset=abc"} {
		code, raw := e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger?"+q, nil)
		if code != http.StatusBadRequest || errorCode(t, raw) != "VALIDATION_ERROR" {
			t.Fatalf("PG query %s: status=%d body=%s", q, code, string(raw))
		}
	}
}
