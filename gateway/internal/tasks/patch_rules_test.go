package tasks

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPatchRejectsBadBodiesWith400(t *testing.T) {
	env := newTestEnv(t)
	tasks := generateFor(t, env, "pres").Tasks
	url := "/api/teams/" + teamA + "/tasks/" + tasks[0].ID

	cases := []string{
		``, `not-json`, `{}`, `null`, `[]`, `{"foo":1}`, `{"status":"weird"}`,
		`{"status":null}`, `{"assigneeId":"nao-uuid"}`, `{"assigneeId":123}`,
		`{"status":"open"}{"status":"open"}`,
	}
	for _, body := range cases {
		rec := env.do("member", http.MethodPatch, url, body)
		if rec.Code != http.StatusBadRequest || errorCodeOf(t, rec.Body.String()) != "VALIDATION_ERROR" {
			t.Errorf("body %q: status=%d body=%s", body, rec.Code, rec.Body.String())
		}
	}
}

func TestPatchDomainErrorsDoNotPersist(t *testing.T) {
	cases := []struct {
		name, kind, body, code string
		statusBefore           string
	}{
		{"open para confirmed", KindBola, `{"status":"confirmed"}`, "INVALID_TRANSITION", StatusOpen},
		{"concluir sem responsável", KindBola, `{"status":"done"}`, "ASSIGNEE_REQUIRED", StatusOpen},
		{"assignee de outro time", KindBola, `{"assigneeId":"` + userB + `"}`, "ASSIGNEE_NOT_MEMBER", StatusOpen},
		{"null com done", KindBola, `{"assigneeId":null,"status":"done"}`, "INVALID_TRANSITION", StatusOpen},
		{"confirmed para done", KindBola, `{"status":"done"}`, "INVALID_TRANSITION", StatusConfirmed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t)
			tasks := generateFor(t, env, "pres").Tasks
			id := taskIDForKind(tasks, tc.kind)
			url := "/api/teams/" + teamA + "/tasks/" + id
			if tc.statusBefore != StatusOpen {
				if rec := env.do("member", http.MethodPatch, url, `{"assigneeId":"`+memberA+`","status":"done"}`); rec.Code != http.StatusOK {
					t.Fatalf("setup done falhou: %s", rec.Body.String())
				}
			}
			if tc.statusBefore == StatusConfirmed {
				if rec := env.do("member", http.MethodPatch, url, `{"status":"confirmed"}`); rec.Code != http.StatusOK {
					t.Fatalf("setup confirmed falhou: %s", rec.Body.String())
				}
			}
			before := *env.repo.tasks[id]

			rec := env.do("member", http.MethodPatch, url, tc.body)
			if rec.Code != http.StatusUnprocessableEntity || errorCodeOf(t, rec.Body.String()) != tc.code {
				t.Fatalf("esperado 422 %s, veio %d %s", tc.code, rec.Code, rec.Body.String())
			}
			after := env.repo.tasks[id]
			if after.Status != before.Status || after.UpdatedAt != before.UpdatedAt || stringValue(after.AssigneeID) != stringValue(before.AssigneeID) {
				t.Fatalf("erro persistiu mudança: antes=%+v depois=%+v", before, after)
			}
		})
	}
}

func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestReleaseKeepsStatusRulesAndEmailFallback(t *testing.T) {
	env := newTestEnv(t)
	tasks := generateFor(t, env, "pres").Tasks
	id := taskIDForKind(tasks, KindColetes)
	url := "/api/teams/" + teamA + "/tasks/" + id

	mustStatus(t, env.do("member", http.MethodPatch, url, `{"assigneeId":"`+memberA+`","status":"done"}`), 200)
	mustStatus(t, env.do("member", http.MethodPatch, url, `{"status":"confirmed"}`), 200)
	reopen := env.do("member", http.MethodPatch, url, `{"status":"open"}`)
	got := decodeTaskResponse(t, reopen.Body.String())
	if reopen.Code != 200 || got.Status != StatusOpen || stringValue(got.AssigneeID) != memberA {
		t.Fatalf("confirmed->open deveria manter assignee: %+v", got)
	}

	release := env.do("member", http.MethodPatch, url, `{"assigneeId":null}`)
	got = decodeTaskResponse(t, release.Body.String())
	if release.Code != 200 || got.Status != StatusOpen || got.AssigneeID != nil || got.AssigneeName != nil {
		t.Fatalf("liberar deveria zerar assignee e status open: %+v", got)
	}

	emailFallback := env.do("noName", http.MethodPatch, url, `{"assigneeId":"`+noNameA+`","status":"open"}`)
	got = decodeTaskResponse(t, emailFallback.Body.String())
	if emailFallback.Code != 200 || got.AssigneeName == nil || *got.AssigneeName != "semnome@example.com" || got.Status != StatusOpen {
		t.Fatalf("fallback de e-mail falhou: %+v", got)
	}
	mustStatus(t, env.do("noName", http.MethodPatch, url, `{"status":"open"}`), 200)
	mustStatus(t, env.do("noName", http.MethodPatch, url, `{"assigneeId":"`+noNameA+`"}`), 200)
}

func mustStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status=%d (esperado %d), body=%s", rec.Code, want, rec.Body.String())
	}
}

func TestCrossTeamReturns403Or404WithoutLeaking(t *testing.T) {
	env := newTestEnv(t)
	taskA := generateFor(t, env, "member").Tasks[0].ID
	bTasks := env.do("userB", http.MethodPost, "/api/teams/"+teamB+"/games/"+gameB+"/tasks", "")
	if bTasks.Code != http.StatusOK {
		t.Fatalf("setup time B: %s", bTasks.Body.String())
	}
	taskB := decodeTasksResponse(t, bTasks.Body.String()).Tasks[0].ID

	cases := []struct {
		name, user, method, path, body string
		want                           int
	}{
		{"sem membership GET", "outside", http.MethodGet, "/api/teams/" + teamA + "/games/" + gameA + "/tasks", "", 403},
		{"sem membership POST", "outside", http.MethodPost, "/api/teams/" + teamA + "/games/" + gameA + "/tasks", "", 403},
		{"sem membership PATCH", "outside", http.MethodPatch, "/api/teams/" + teamA + "/tasks/" + taskA, `{"status":"open"}`, 403},
		{"game B sob time A GET", "member", http.MethodGet, "/api/teams/" + teamA + "/games/" + gameB + "/tasks", "", 404},
		{"game B sob time A POST", "member", http.MethodPost, "/api/teams/" + teamA + "/games/" + gameB + "/tasks", "", 404},
		{"task B sob time A", "member", http.MethodPatch, "/api/teams/" + teamA + "/tasks/" + taskB, `{"assigneeId":"` + memberA + `"}`, 404},
		{"task A sob time B por membra de B", "userB", http.MethodPatch, "/api/teams/" + teamB + "/tasks/" + taskA, `{"status":"done"}`, 404},
	}
	for _, tc := range cases {
		rec := env.do(tc.user, tc.method, tc.path, tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s: esperado %d, veio %d (%s)", tc.name, tc.want, rec.Code, rec.Body.String())
		}
	}
}
