package team

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

func (r *fakeRepo) ListExternals(_ context.Context, teamID string) ([]ExternalParticipant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]ExternalParticipant, 0)
	for id, ext := range r.externals {
		if ext.teamID == teamID && ext.active {
			out = append(out, ExternalParticipant{ID: id, TeamID: ext.teamID, Nickname: ext.nickname, Active: ext.active, CreatedAt: ext.createdAt, HasBall: ext.hasBall})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if c := strings.Compare(out[i].Nickname, out[j].Nickname); c != 0 {
			return c < 0
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (r *fakeRepo) CreateExternal(_ context.Context, teamID, nickname, _ string, now time.Time) (*ExternalParticipant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ext := range r.externals {
		if ext.teamID == teamID && ext.active && strings.EqualFold(ext.nickname, nickname) {
			return nil, ErrExternalExists
		}
	}
	r.extSeq++
	if now.IsZero() {
		now = time.Now()
	}
	id := fmt.Sprintf("ext-%d", r.extSeq)
	created := ExternalParticipant{ID: id, TeamID: teamID, Nickname: nickname, Active: true, CreatedAt: now.UTC()}
	r.externals[id] = fakeExternal{teamID: teamID, nickname: nickname, active: true, createdAt: created.CreatedAt}
	out := created
	return &out, nil
}

func (r *fakeRepo) DeleteExternal(_ context.Context, teamID, externalID string, _ time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ext, ok := r.externals[externalID]
	if !ok || ext.teamID != teamID || !ext.active {
		return false, nil
	}
	ext.active = false
	r.externals[externalID] = ext
	return true, nil
}
