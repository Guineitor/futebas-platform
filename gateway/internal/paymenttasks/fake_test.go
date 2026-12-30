package paymenttasks

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

type fakeExternal struct {
	teamID, nickname string
	active           bool
}

type fakeRow struct {
	teamID, month, gameID string
	item                  PaymentTaskItem
}

type fakeRepo struct {
	mu        sync.Mutex
	roles     map[string]map[string]string
	names     map[string]string
	games     map[string]string
	externals map[string]fakeExternal
	rows      map[string]fakeRow
	nextID    int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		roles: map[string]map[string]string{
			teamA: {uPres: "presidente", uTreas: "tesoureira", uMem: "membro"},
			teamB: {uOther: "presidente"},
		},
		names: map[string]string{
			uPres: "Ana Pres", uTreas: "Bia Tes", uMem: "Caio Membro", uOther: "Duda Outra",
		},
		games: map[string]string{
			gameA1: teamA, gameB1: teamB,
		},
		externals: map[string]fakeExternal{
			extActive:   {teamID: teamA, nickname: "Zeca Externo", active: true},
			extInactive: {teamID: teamA, nickname: "Yuri Inativo", active: false},
			extOther:    {teamID: teamB, nickname: "Outro Time Ext", active: true},
		},
		rows: map[string]fakeRow{},
	}
}

func (r *fakeRepo) GetMembershipRole(_ context.Context, teamID, userID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.roles[teamID][userID], nil
}

func (r *fakeRepo) GameInTeam(_ context.Context, teamID, gameID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.games[gameID] == teamID && teamID != "", nil
}

func (r *fakeRepo) TargetInTeam(_ context.Context, teamID, targetType, targetID string) (string, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if targetType == TargetMember {
		_, ok := r.roles[teamID][targetID]
		return r.names[targetID], ok, nil
	}
	ext, ok := r.externals[targetID]
	if !ok || ext.teamID != teamID || !ext.active {
		return "", false, nil
	}
	return ext.nickname, true, nil
}

func rowKey(teamID, month, gameID, targetType, targetID string) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s", teamID, month, gameID, targetType, targetID)
}

func (r *fakeRepo) List(_ context.Context, teamID string, month *time.Time, gameID *string) ([]PaymentTaskItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, g := "", ""
	if month != nil {
		m = month.Format("2006-01-02")
	}
	if gameID != nil {
		g = *gameID
	}
	out := make([]PaymentTaskItem, 0)
	for _, row := range r.rows {
		if row.teamID == teamID && row.month == m && row.gameID == g {
			out = append(out, row.item)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TargetName != out[j].TargetName {
			return out[i].TargetName < out[j].TargetName
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (r *fakeRepo) Upsert(_ context.Context, in UpsertInput) (PaymentTaskItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	item := PaymentTaskItem{
		ID:          fmt.Sprintf("00000000-0000-0000-0000-%012d", r.nextID),
		TargetType:  in.TargetType,
		TargetID:    in.TargetID,
		TargetName:  in.TargetName,
		TaskKey:     in.TaskKey,
		TaskLabel:   in.TaskLabel,
		Note:        in.Note,
		ConfirmedBy: in.ConfirmedBy,
		CreatedAt:   time.Date(2027, 2, 10, 12, 0, r.nextID, 0, time.UTC),
	}
	m, g := "", ""
	if in.ReferenceMonth != nil {
		m = in.ReferenceMonth.Format("2006-01-02")
	}
	if in.GameID != nil {
		g = *in.GameID
	}
	r.rows[rowKey(in.TeamID, m, g, in.TargetType, in.TargetID)] = fakeRow{
		teamID: in.TeamID, month: m, gameID: g, item: item,
	}
	return item, nil
}

func (r *fakeRepo) Delete(_ context.Context, teamID, paymentTaskID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, row := range r.rows {
		if row.item.ID == paymentTaskID && row.teamID == teamID {
			delete(r.rows, k)
		}
	}
	return nil
}
