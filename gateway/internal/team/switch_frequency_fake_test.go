package team

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

func (r *fakeRepo) SwitchFrequency(_ context.Context, teamID, actorUserID string, b *Team, newNameA string, now time.Time) (*Team, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.teams[teamID]
	if !ok {
		return nil, &Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Racha não encontrado."}
	}
	mem, isMember := r.memberships[teamID][actorUserID]
	if !isMember {
		return nil, &Error{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Você não é membro deste racha."}
	}
	if mem.role != RolePresidente {
		return nil, forbiddenRoleError("Somente a presidente pode mudar a periodicidade do racha.")
	}
	if a.OriginTeamID != nil {
		return nil, conflictError("TEAM_IS_DERIVED", "Este racha já é derivado de outro racha.")
	}
	if a.LockedAt != nil {
		return nil, teamLockedError()
	}
	for _, other := range r.teams {
		if other.OriginTeamID != nil && *other.OriginTeamID == teamID {
			return nil, conflictError("TEAM_ALREADY_DERIVED", "Este racha já possui um racha derivado.")
		}
	}
	for _, other := range r.teams {
		if other.InviteCode == b.InviteCode {
			return nil, ErrInviteCodeTaken
		}
	}

	r.seq++
	created := *b
	created.ID = fmt.Sprintf("team-%d", r.seq)
	created.CreatedAt = now.UTC()
	created.LockedAt = nil
	created.Role = RolePresidente
	created.Weekdays = append([]string(nil), b.Weekdays...)
	r.teams[created.ID] = &created

	r.memberships[created.ID] = make(map[string]fakeMembership, len(r.memberships[teamID]))
	for uid, m := range r.memberships[teamID] {
		r.memberships[created.ID][uid] = m
	}
	locked := now.UTC()
	a.Name = newNameA
	a.LockedAt = &locked

	out := created
	return &out, nil
}
