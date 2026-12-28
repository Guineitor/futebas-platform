package tasks

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func decodeTasksResponse(t *testing.T, body string) TasksResponse {
	t.Helper()
	var out TasksResponse
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("TasksResponse inválido (%s): %v", body, err)
	}
	return out
}

func decodeTaskResponse(t *testing.T, body string) Task {
	t.Helper()
	var out Task
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("Task inválido (%s): %v", body, err)
	}
	return out
}

func errorCodeOf(t *testing.T, body string) string {
	t.Helper()
	var out struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || out.Error.Code == "" || out.Error.Message == "" {
		t.Fatalf("envelope de erro inválido: %s", body)
	}
	return out.Error.Code
}

func generateFor(t *testing.T, env *testEnv, user string) TasksResponse {
	t.Helper()
	rec := env.do(user, http.MethodPost, "/api/teams/"+teamA+"/games/"+gameA+"/tasks", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("POST tasks status=%d body=%s", rec.Code, rec.Body.String())
	}
	return decodeTasksResponse(t, rec.Body.String())
}

func taskIDForKind(tasks []Task, kind string) string {
	for _, task := range tasks {
		if task.Kind == kind {
			return task.ID
		}
	}
	return ""
}

func TestRoutesRequireBearerWithRealMiddleware(t *testing.T) {
	env := newTestEnv(t)
	paths := []struct{ method, path string }{
		{http.MethodPost, "/api/teams/" + teamA + "/games/" + gameA + "/tasks"},
		{http.MethodGet, "/api/teams/" + teamA + "/games/" + gameA + "/tasks"},
		{http.MethodPatch, "/api/teams/" + teamA + "/tasks/00000000-0000-4000-8000-000000009999"},
	}
	for _, p := range paths {
		rec := env.do("", p.method, p.path, `{"status":"open"}`)
		if rec.Code != http.StatusUnauthorized || errorCodeOf(t, rec.Body.String()) != "UNAUTHORIZED" {
			t.Errorf("%s %s sem Bearer: %d %s", p.method, p.path, rec.Code, rec.Body.String())
		}
		req := httptest.NewRequest(p.method, p.path, strings.NewReader(`{"status":"open"}`))
		req.Header.Set("Authorization", "Bearer token-invalido")
		recBad := httptest.NewRecorder()
		env.handler.ServeHTTP(recBad, req)
		if recBad.Code != http.StatusUnauthorized {
			t.Errorf("%s %s com token inválido: %d", p.method, p.path, recBad.Code)
		}
	}
}

func TestGetEmptyIsPureAndPostIsIdempotent(t *testing.T) {
	env := newTestEnv(t)
	url := "/api/teams/" + teamA + "/games/" + gameA + "/tasks"

	before := env.do("member", http.MethodGet, url, "")
	if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), `"tasks":[]`) {
		t.Fatalf("GET vazio deveria ser [] sem null: %d %s", before.Code, before.Body.String())
	}
	env.repo.mu.Lock()
	countAfterGet := len(env.repo.tasks)
	env.repo.mu.Unlock()
	if countAfterGet != 0 {
		t.Fatalf("GET puro criou %d tarefas", countAfterGet)
	}

	first := generateFor(t, env, "member")
	second := generateFor(t, env, "member")
	if first.GameID != gameA || len(first.Tasks) != 5 || len(second.Tasks) != 5 {
		t.Fatalf("esperado 5 tarefas: %+v", first)
	}
	wantOrder := []string{"bola", "coletes", "levar_caixa", "pagar_aluguel", "sumula"}
	for i, kind := range wantOrder {
		got := first.Tasks[i]
		if got.Kind != kind || got.Status != StatusOpen || got.AssigneeID != nil || got.AssigneeName != nil {
			t.Fatalf("tarefa[%d] incorreta: %+v", i, got)
		}
		if got.DueDate != "2027-01-01" {
			t.Fatalf("dueDate deveria ser data UTC 2027-01-01, veio %s", got.DueDate)
		}
		if got.ID != second.Tasks[i].ID {
			t.Fatalf("segundo POST mudou ID da tarefa %s", kind)
		}
	}
	env.repo.mu.Lock()
	defer env.repo.mu.Unlock()
	if len(env.repo.tasks) != 5 {
		t.Fatalf("banco fake deveria ter 5 linhas, tem %d", len(env.repo.tasks))
	}
}

func TestMemberLifecycleKeepsRoleAndName(t *testing.T) {
	env := newTestEnv(t)
	tasks := generateFor(t, env, "member").Tasks
	id := taskIDForKind(tasks, KindBola)
	base := "/api/teams/" + teamA + "/tasks/" + id

	assign := env.do("member", http.MethodPatch, base, `{"assigneeId":"`+memberA+`"}`)
	if assign.Code != http.StatusOK {
		t.Fatalf("assumir status=%d body=%s", assign.Code, assign.Body.String())
	}
	got := decodeTaskResponse(t, assign.Body.String())
	if got.Status != StatusOpen || got.AssigneeID == nil || *got.AssigneeID != memberA || got.AssigneeName == nil || *got.AssigneeName != "Bia Membra" {
		t.Fatalf("assumir incorreto: %+v", got)
	}

	for _, want := range []string{StatusDone, StatusConfirmed} {
		rec := env.do("member", http.MethodPatch, base, `{"status":"`+want+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("avançar para %s: status=%d body=%s", want, rec.Code, rec.Body.String())
		}
		got = decodeTaskResponse(t, rec.Body.String())
		if got.Status != want || got.AssigneeName == nil || *got.AssigneeName != "Bia Membra" {
			t.Fatalf("estado %s incorreto: %+v", want, got)
		}
	}

	reopen := env.do("treas", http.MethodPatch, base, `{"status":"open"}`)
	reopened := decodeTaskResponse(t, reopen.Body.String())
	if reopen.Code != http.StatusOK || reopened.AssigneeID == nil || *reopened.AssigneeID != memberA {
		t.Fatalf("reabertura deveria manter assignee: %d %+v", reopen.Code, reopened)
	}
	role := env.repo.memberships[teamA][memberA]
	if role != "membro" {
		t.Fatalf("memberships.role mudou para %q", role)
	}
}
