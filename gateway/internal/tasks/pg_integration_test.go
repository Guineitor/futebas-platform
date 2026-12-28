package tasks

import (
	"context"
	"net/http"
	"testing"
)

func pgGenerate(t *testing.T, e *pgEnv, user, teamID, gameID string) TasksResponse {
	t.Helper()
	rec := e.do(user, http.MethodPost, "/api/teams/"+teamID+"/games/"+gameID+"/tasks", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST gerar tasks status=%d body=%s", rec.Code, rec.Body.String())
	}
	return decodeTasksResponse(t, rec.Body.String())
}

func TestPgGetPurePostIdempotentAndFullCycle(t *testing.T) {
	e := newPgEnv(t)
	url := "/api/teams/" + e.teamA + "/games/" + e.gameA + "/tasks"

	before := e.do("member", http.MethodGet, url, "")
	if before.Code != http.StatusOK || decodeTasksResponse(t, before.Body.String()).Tasks == nil {
		t.Fatalf("GET inicial deveria devolver array: %d %s", before.Code, before.Body.String())
	}
	if n := e.taskCount(t, e.gameA); n != 0 {
		t.Fatalf("GET inseriu %d linhas", n)
	}

	first := pgGenerate(t, e, "member", e.teamA, e.gameA)
	second := pgGenerate(t, e, "treas", e.teamA, e.gameA)
	if len(first.Tasks) != 5 || len(second.Tasks) != 5 || e.taskCount(t, e.gameA) != 5 {
		t.Fatalf("idempotência falhou: %d/%d linhas SQL=%d", len(first.Tasks), len(second.Tasks), e.taskCount(t, e.gameA))
	}
	for i := range first.Tasks {
		if first.Tasks[i].ID != second.Tasks[i].ID || first.Tasks[i].DueDate != "2027-02-03" {
			t.Fatalf("tarefa não idempotente/due_date errada: %+v vs %+v", first.Tasks[i], second.Tasks[i])
		}
	}

	id := taskIDForKind(first.Tasks, KindBola)
	patchURL := "/api/teams/" + e.teamA + "/tasks/" + id
	steps := []struct{ body, status string }{
		{`{"assigneeId":"` + e.users["member"] + `"}`, StatusOpen},
		{`{"status":"done"}`, StatusDone},
		{`{"status":"confirmed"}`, StatusConfirmed},
		{`{"status":"open"}`, StatusOpen},
	}
	for _, step := range steps {
		rec := e.do("member", http.MethodPatch, patchURL, step.body)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH %s: %d %s", step.body, rec.Code, rec.Body.String())
		}
		got := decodeTaskResponse(t, rec.Body.String())
		if got.Status != step.status || got.AssigneeName == nil || *got.AssigneeName != "Membra PG" {
			t.Fatalf("body %s retornou %+v, esperado status %s com Membra PG", step.body, got, step.status)
		}
	}

	release := e.do("pres", http.MethodPatch, patchURL, `{"assigneeId":null}`)
	released := decodeTaskResponse(t, release.Body.String())
	if release.Code != http.StatusOK || released.Status != StatusOpen || released.AssigneeID != nil {
		t.Fatalf("liberar falhou: %d %+v", release.Code, released)
	}

	coletesID := taskIDForKind(first.Tasks, KindColetes)
	fallback := e.do("noname", http.MethodPatch, "/api/teams/"+e.teamA+"/tasks/"+coletesID, `{"assigneeId":"`+e.users["noname"]+`"}`)
	fbTask := decodeTaskResponse(t, fallback.Body.String())
	if fallback.Code != http.StatusOK || fbTask.AssigneeName == nil || *fbTask.AssigneeName == "" {
		t.Fatalf("fallback email no Postgres falhou: %d %+v", fallback.Code, fbTask)
	}

	var role string
	if err := e.pool.QueryRow(context.Background(), `SELECT role FROM memberships WHERE team_id=$1 AND user_id=$2`, e.teamA, e.users["member"]).Scan(&role); err != nil || role != "membro" {
		t.Fatalf("memberships.role mudou: role=%q err=%v", role, err)
	}
}

func TestPgErrorsAndCrossTeamIsolation(t *testing.T) {
	e := newPgEnv(t)
	tasksA := pgGenerate(t, e, "pres", e.teamA, e.gameA).Tasks
	tasksB := pgGenerate(t, e, "userB", e.teamB, e.gameB).Tasks
	idOpen := tasksA[0].ID
	idB := tasksB[0].ID

	cross := []struct {
		user, method, path, body string
		want                     int
	}{
		{"outside", http.MethodGet, "/api/teams/" + e.teamA + "/games/" + e.gameA + "/tasks", "", 403},
		{"outside", http.MethodPost, "/api/teams/" + e.teamA + "/games/" + e.gameA + "/tasks", "", 403},
		{"outside", http.MethodPatch, "/api/teams/" + e.teamA + "/tasks/" + idOpen, `{"status":"open"}`, 403},
		{"member", http.MethodGet, "/api/teams/" + e.teamA + "/games/" + e.gameB + "/tasks", "", 404},
		{"member", http.MethodPost, "/api/teams/" + e.teamA + "/games/" + e.gameB + "/tasks", "", 404},
		{"member", http.MethodPatch, "/api/teams/" + e.teamA + "/tasks/" + idB, `{"assigneeId":"` + e.users["member"] + `"}`, 404},
		{"userB", http.MethodPatch, "/api/teams/" + e.teamB + "/tasks/" + idOpen, `{"status":"open"}`, 404},
	}
	for _, tc := range cross {
		rec := e.do(tc.user, tc.method, tc.path, tc.body)
		if rec.Code != tc.want {
			t.Errorf("cross %s %s: esperado %d veio %d (%s)", tc.method, tc.path, tc.want, rec.Code, rec.Body.String())
		}
	}

	patchURL := "/api/teams/" + e.teamA + "/tasks/" + idOpen
	errCases := []struct {
		body string
		want int
		code string
	}{
		{`{"assigneeId":"` + e.users["userB"] + `"}`, 422, "ASSIGNEE_NOT_MEMBER"},
		{`{"status":"done"}`, 422, "ASSIGNEE_REQUIRED"},
		{`{"status":"confirmed"}`, 422, "INVALID_TRANSITION"},
		{`{"assigneeId":null,"status":"done"}`, 422, "INVALID_TRANSITION"},
		{`{}`, 400, "VALIDATION_ERROR"},
		{`{"status":"bogus"}`, 400, "VALIDATION_ERROR"},
		{`{"assigneeId":"invalido"}`, 400, "VALIDATION_ERROR"},
	}
	for _, tc := range errCases {
		rec := e.do("member", http.MethodPatch, patchURL, tc.body)
		if rec.Code != tc.want || errorCodeOf(t, rec.Body.String()) != tc.code {
			t.Errorf("body %s: esperado %d/%s, veio %d/%s", tc.body, tc.want, tc.code, rec.Code, errorCodeOf(t, rec.Body.String()))
		}
	}
	var count int
	err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM task_occurrences WHERE id=$1 AND team_id=$2 AND status='open' AND assignee_id IS NULL`, idOpen, e.teamA).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("tarefa foi alterada por PATCH rejeitado: count=%d err=%v", count, err)
	}
}
