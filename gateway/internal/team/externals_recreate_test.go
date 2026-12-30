package team

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestExternalDeletePreservesPastPendingFeesSQL(t *testing.T) {
	f := setupExternalSQLFixture(t)
	// 2027-05-01 02:30 UTC corresponde a 2027-04-30 23:30 em America/Bahia:
	// o mês corrente local ainda é abril/2027.
	now := time.Date(2027, 5, 1, 2, 30, 0, 0, time.UTC)
	ext, err := NewPgRepository(f.pool).CreateExternal(f.ctx, f.teamA, "Zé", f.presidentA, now)
	if err != nil {
		t.Fatalf("CreateExternal: %v", err)
	}
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, external_id, amount_cents, status, paid_at) VALUES
		($1, DATE '2027-03-01', NULL, $2, 8000, 'PENDING', NULL),
		($1, DATE '2027-04-01', NULL, $2, 8000, 'PENDING', NULL),
		($1, DATE '2027-05-01', NULL, $2, 8000, 'PENDING', NULL),
		($1, DATE '2027-02-01', NULL, $2, 8000, 'PAID', $3)`, f.teamA, ext.ID, now); err != nil {
		t.Fatal(err)
	}

	repo := NewPgRepository(f.pool)
	deleted, err := repo.DeleteExternal(f.ctx, f.teamA, ext.ID, now)
	if err != nil || !deleted {
		t.Fatalf("DeleteExternal = (%v, %v), esperado (true, nil)", deleted, err)
	}

	rows, err := f.pool.Query(f.ctx, `SELECT reference_month::text, status FROM monthly_fees WHERE external_id = $1 ORDER BY reference_month`, ext.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := make([]string, 0)
	for rows.Next() {
		var ref, status string
		if err := rows.Scan(&ref, &status); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s:%s", ref[:7], status))
	}
	if len(got) != 2 || got[0] != "2027-02:PAID" || got[1] != "2027-03:PENDING" {
		t.Fatalf("mensalidades após delete = %v, esperado [2027-02:PAID 2027-03:PENDING]", got)
	}
	var active bool
	if err := f.pool.QueryRow(f.ctx, `SELECT active FROM team_externals WHERE id = $1`, ext.ID).Scan(&active); err != nil || active {
		t.Fatalf("externo deveria estar inativo: active=%v err=%v", active, err)
	}
}

func TestExternalRecreateRelinksFutureRSVPSQL(t *testing.T) {
	f := setupExternalSQLFixture(t)
	now := f.clock()
	gameFuture1 := f.insertGame(f.teamA, now.Add(24*time.Hour))
	gameFuture2 := f.insertGame(f.teamA, now.Add(48*time.Hour))
	gamePast := f.insertGame(f.teamA, now.Add(-24*time.Hour))
	base := "/api/teams/" + f.teamA + "/externals"

	rec := f.req(http.MethodPost, base, f.tokenA, `{"nickname":"Zé"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar Zé: %d %s", rec.Code, rec.Body.String())
	}
	oldExt := decodeExternal(t, rec.Body.String())
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, external_participant_id, status) VALUES ($1, NULL, 'Zé', $2, 'confirmed')`, gamePast, oldExt.ID); err != nil {
		t.Fatal(err)
	}

	if rec := f.req(http.MethodDelete, base+"/"+oldExt.ID, f.tokenA, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete Zé: %d %s", rec.Code, rec.Body.String())
	}
	for _, gameID := range []string{gameFuture1, gameFuture2} {
		rsvps := f.readRSVP(gameID)
		if len(rsvps) != 1 || rsvps[0].status != "declined" || rsvps[0].extID == nil || *rsvps[0].extID != oldExt.ID {
			t.Fatalf("após delete esperava RSVP declined com ID antigo em %s: %+v", gameID, rsvps)
		}
	}

	rec = f.req(http.MethodPost, base, f.tokenA, `{"nickname":"zé"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("recriar zé: %d %s", rec.Code, rec.Body.String())
	}
	newExt := decodeExternal(t, rec.Body.String())
	if newExt.ID == oldExt.ID {
		t.Fatalf("recriação deveria gerar novo ID, veio igual: %s", newExt.ID)
	}
	for _, gameID := range []string{gameFuture1, gameFuture2} {
		rsvps := f.readRSVP(gameID)
		if len(rsvps) != 1 || rsvps[0].userID != nil || rsvps[0].status != "confirmed" || rsvps[0].extID == nil || *rsvps[0].extID != newExt.ID {
			t.Fatalf("RSVP futuro não re-vinculado ao novo externo em %s: %+v", gameID, rsvps)
		}
	}
	if rsvps := f.readRSVP(gamePast); len(rsvps) != 1 || rsvps[0].status != "confirmed" || *rsvps[0].extID != oldExt.ID {
		t.Fatalf("RSVP de jogo passado foi alterado na recriação: %+v", rsvps)
	}

	// Jogo criado depois (time diário / ensure-next via SQL) usando EnsureExternalRSVP direto.
	gameDirect := f.insertGame(f.teamA, now.Add(72*time.Hour))
	if err := EnsureExternalRSVP(f.ctx, f.pool, gameDirect, newExt.ID, "Zé"); err != nil {
		t.Fatalf("EnsureExternalRSVP em jogo direto: %v", err)
	}
	// Reexecução idempotente após delete+recreate repetido não gera 23505 nem duplicatas.
	if err := EnsureExternalRSVP(f.ctx, f.pool, gameDirect, newExt.ID, "zé"); err != nil {
		t.Fatalf("EnsureExternalRSVP idempotente: %v", err)
	}
	if rsvps := f.readRSVP(gameDirect); len(rsvps) != 1 || rsvps[0].status != "confirmed" || rsvps[0].extID == nil || *rsvps[0].extID != newExt.ID {
		t.Fatalf("EnsureExternalRSVP direto incorreto: %+v", rsvps)
	}

	// Segundo ciclo delete + recreate.
	if rec := f.req(http.MethodDelete, base+"/"+newExt.ID, f.tokenA, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("segundo delete: %d", rec.Code)
	}
	thirdExt := decodeExternal(t, f.req(http.MethodPost, base, f.tokenA, `{"nickname":"ZÉ"}`).Body.String())
	for _, gameID := range []string{gameFuture1, gameFuture2, gameDirect} {
		rsvps := f.readRSVP(gameID)
		if len(rsvps) != 1 || rsvps[0].status != "confirmed" || rsvps[0].extID == nil || *rsvps[0].extID != thirdExt.ID {
			t.Fatalf("segundo recreate não re-vinculou em %s: %+v", gameID, rsvps)
		}
	}
}

func TestExternalEnsureRSVDoesNotStealOtherLinksSQL(t *testing.T) {
	f := setupExternalSQLFixture(t)
	ctx := f.ctx
	now := f.clock()
	repo := NewPgRepository(f.pool)

	activeOther, err := repo.CreateExternal(ctx, f.teamA, "Bia", f.presidentA, now)
	if err != nil {
		t.Fatal(err)
	}
	ze, err := repo.CreateExternal(ctx, f.teamA, "Zé", f.presidentA, now)
	if err != nil {
		t.Fatal(err)
	}
	gameActiveOther := f.insertGame(f.teamA, now.Add(24*time.Hour))
	if _, err := f.pool.Exec(ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, external_participant_id, status) VALUES ($1, NULL, 'Zé', $2, 'declined')`, gameActiveOther, activeOther.ID); err != nil {
		t.Fatal(err)
	}
	if err := EnsureExternalRSVP(ctx, f.pool, gameActiveOther, ze.ID, "Zé"); err != nil {
		t.Fatalf("EnsureExternalRSVP não deveria falhar em externo ativo diferente: %v", err)
	}
	if rsvps := f.readRSVP(gameActiveOther); len(rsvps) != 1 || *rsvps[0].extID != activeOther.ID {
		t.Fatalf("RSVP de externo ativo diferente foi alterado: %+v", rsvps)
	}

	// RSVP de membro (user_id NOT NULL) nunca é tocado.
	gameMember := f.insertGame(f.teamA, now.Add(30*time.Hour))
	if _, err := f.pool.Exec(ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, status) VALUES ($1, $2, NULL, 'confirmed')`, gameMember, f.memberA); err != nil {
		t.Fatal(err)
	}
	if err := EnsureExternalRSVP(ctx, f.pool, gameMember, ze.ID, "Zé"); err != nil {
		t.Fatal(err)
	}
	var memberStatus string
	var memberExtID *string
	if err := f.pool.QueryRow(ctx, `SELECT status, external_participant_id::text FROM game_rsvps WHERE game_id = $1 AND user_id = $2`, gameMember, f.memberA).Scan(&memberStatus, &memberExtID); err != nil || memberStatus != "confirmed" || memberExtID != nil {
		t.Fatalf("RSVP de membro alterado: status=%s extID=%v err=%v", memberStatus, memberExtID, err)
	}

	// Externo inativo de OUTRO time com mesmo nickname não é re-vinculado.
	otherTeamExt, err := repo.CreateExternal(ctx, f.teamB, "Zé", f.presidentB, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.DeleteExternal(ctx, f.teamB, otherTeamExt.ID, now); err != nil {
		t.Fatal(err)
	}
	gameCrossTeam := f.insertGame(f.teamA, now.Add(36*time.Hour))
	if _, err := f.pool.Exec(ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, external_participant_id, status) VALUES ($1, NULL, 'Zé', $2, 'declined')`, gameCrossTeam, otherTeamExt.ID); err != nil {
		t.Fatal(err)
	}
	if err := EnsureExternalRSVP(ctx, f.pool, gameCrossTeam, ze.ID, "Zé"); err != nil {
		t.Fatalf("EnsureExternalRSVP cross-team inativo: %v", err)
	}
	if rsvps := f.readRSVP(gameCrossTeam); len(rsvps) != 1 || rsvps[0].extID == nil || *rsvps[0].extID != otherTeamExt.ID {
		t.Fatalf("RSVP com externo inativo de outro time foi re-vinculado: %+v", rsvps)
	}

	// Se o novo externalID já possui outra linha no jogo, não estoura 23505 ao tentar atualizar.
	gameAlreadyLinked := f.insertGame(f.teamA, now.Add(40*time.Hour))
	if _, err := f.pool.Exec(ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, external_participant_id, status) VALUES
		($1, NULL, 'Outro nome', $2, 'confirmed'), ($1, NULL, 'Zé', NULL, 'declined')`, gameAlreadyLinked, ze.ID); err != nil {
		// 'Outro nome' com external_participant_id ze.ID e 'Zé' livre: índices distintos, deve inserir.
		t.Fatal(err)
	}
	// Aqui 'Outro nome' já usa ze.ID, então re-vincular 'Zé' para ze.ID colidiria em game_rsvps_game_external_idx.
	if err := EnsureExternalRSVP(ctx, f.pool, gameAlreadyLinked, ze.ID, "Zé"); err != nil {
		t.Fatalf("EnsureExternalRSVP com externalID já vinculado em outro nickname não deveria dar erro: %v", err)
	}
}
