package ledger

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type VenueMonthlyAccount struct {
	ID             string     `json:"id"`
	TeamID         string     `json:"teamId"`
	ReferenceMonth string     `json:"referenceMonth"`
	AmountCents    int64      `json:"amountCents"`
	DueDate        string     `json:"dueDate"`
	Status         string     `json:"status"`
	PaidAt         *time.Time `json:"paidAt"`
	IsOverdue      bool       `json:"isOverdue"`
}

type VenueAccountsResponse struct {
	Accounts     []VenueMonthlyAccount `json:"accounts"`
	Highlight    *VenueMonthlyAccount  `json:"highlight"`
	OverdueCount int                   `json:"overdueCount"`
}

type VenueAccountStateResponse struct {
	Account      VenueMonthlyAccount `json:"account"`
	OverdueCount int                 `json:"overdueCount"`
}

// VenueRepository concentra as operações SQL das contas mensais da quadra.
type VenueRepository interface {
	ListVenueAccounts(ctx context.Context, teamID string, now time.Time) (*VenueAccountsResponse, error)
	SettleVenueAccount(ctx context.Context, teamID, accountID, userID, reason string, now time.Time) (*VenueAccountStateResponse, error)
	ReverseVenueAccount(ctx context.Context, teamID, accountID, userID, reason string, now time.Time) (*VenueAccountStateResponse, error)
}

type rowQueryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func bahiaLocation() *time.Location {
	loc, err := time.LoadLocation("America/Bahia")
	if err != nil {
		return time.FixedZone("America/Bahia", -3*60*60)
	}
	return loc
}

func validateVenueReason(reason string) (string, error) {
	if utf8.RuneCountInString(reason) > 200 {
		return "", domainError(http.StatusBadRequest, "VALIDATION_ERROR", "reason deve ter no máximo 200 caracteres.")
	}
	return strings.TrimSpace(reason), nil
}

func (s *Service) GetVenueAccounts(ctx context.Context, teamID, userID string) (*VenueAccountsResponse, error) {
	if err := s.requireMember(ctx, teamID, userID); err != nil {
		return nil, err
	}
	repo, err := s.venueRepo()
	if err != nil {
		return nil, err
	}
	return repo.ListVenueAccounts(ctx, teamID, s.clock())
}

func (s *Service) SettleVenueAccount(ctx context.Context, teamID, accountID, userID, reason string) (*VenueAccountStateResponse, error) {
	if err := s.requireFinanceRole(ctx, teamID, userID); err != nil {
		return nil, err
	}
	reason, err := validateVenueReason(reason)
	if err != nil {
		return nil, err
	}
	repo, err := s.venueRepo()
	if err != nil {
		return nil, err
	}
	return repo.SettleVenueAccount(ctx, teamID, accountID, userID, reason, s.clock())
}

func (s *Service) ReverseVenueAccount(ctx context.Context, teamID, accountID, userID, reason string) (*VenueAccountStateResponse, error) {
	if err := s.requireFinanceRole(ctx, teamID, userID); err != nil {
		return nil, err
	}
	reason, err := validateVenueReason(reason)
	if err != nil {
		return nil, err
	}
	repo, err := s.venueRepo()
	if err != nil {
		return nil, err
	}
	return repo.ReverseVenueAccount(ctx, teamID, accountID, userID, reason, s.clock())
}

const venueAccountCols = `id, team_id, reference_month, amount_cents, due_date, status, paid_at`

func scanVenueAccount(row scanner, today string) (VenueMonthlyAccount, error) {
	var a VenueMonthlyAccount
	var refMonth, dueDate time.Time
	err := row.Scan(&a.ID, &a.TeamID, &refMonth, &a.AmountCents, &dueDate, &a.Status, &a.PaidAt)
	if err != nil {
		return a, err
	}
	a.ReferenceMonth = refMonth.Format("2006-01")
	a.DueDate = dueDate.Format("2006-01-02")
	a.IsOverdue = a.Status == StatusPending && a.DueDate < today
	return a, nil
}

func queryVenueAccounts(ctx context.Context, q rowQuerier, teamID, orderBy, today string) ([]VenueMonthlyAccount, error) {
	rows, err := q.Query(ctx, `SELECT `+venueAccountCols+` FROM venue_monthly_accounts WHERE team_id = $1 `+orderBy, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]VenueMonthlyAccount, 0)
	for rows.Next() {
		a, err := scanVenueAccount(rows, today)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func venueOverdueCount(ctx context.Context, q rowQueryer, teamID, today string) (int, error) {
	var count int
	err := q.QueryRow(ctx, `SELECT count(*) FROM venue_monthly_accounts WHERE team_id = $1 AND status = 'PENDING' AND due_date < $2`, teamID, today).Scan(&count)
	return count, err
}

func formatBRL(cents int64) string {
	if cents < 0 {
		cents = -cents
	}
	s := strconv.FormatInt(cents/100, 10)
	var groups []string
	for len(s) > 3 {
		groups = append([]string{s[len(s)-3:]}, groups...)
		s = s[:len(s)-3]
	}
	groups = append([]string{s}, groups...)
	return fmt.Sprintf("R$ %s,%02d", strings.Join(groups, "."), cents%100)
}

func (r *PgRepository) ListVenueAccounts(ctx context.Context, teamID string, now time.Time) (*VenueAccountsResponse, error) {
	loc := bahiaLocation()
	localNow := now.In(loc)
	today := localNow.Format("2006-01-02")
	year, month, _ := localNow.Date()

	var frequency string
	var rentCents int64
	var dueDayPtr *int
	var lockedAt *time.Time
	err := r.pool.QueryRow(ctx, `SELECT payment_frequency, rent_amount_cents, payment_due_day, locked_at FROM teams WHERE id = $1`, teamID).
		Scan(&frequency, &rentCents, &dueDayPtr, &lockedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domainError(http.StatusNotFound, "NOT_FOUND", "Racha não encontrado.")
	}
	if err != nil {
		return nil, err
	}
	if frequency != "mensal" {
		return &VenueAccountsResponse{Accounts: []VenueMonthlyAccount{}, Highlight: nil, OverdueCount: 0}, nil
	}

	if lockedAt == nil && rentCents > 0 {
		dueDay := 1
		if dueDayPtr != nil && *dueDayPtr >= 1 {
			dueDay = *dueDayPtr
		}
		if lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day(); dueDay > lastDay {
			dueDay = lastDay
		}
		refDate := fmt.Sprintf("%04d-%02d-01", year, int(month))
		dueDate := fmt.Sprintf("%04d-%02d-%02d", year, int(month), dueDay)
		if _, err := r.pool.Exec(ctx, `INSERT INTO venue_monthly_accounts (team_id, reference_month, amount_cents, due_date)
VALUES ($1, $2, $3, $4) ON CONFLICT (team_id, reference_month) DO NOTHING`, teamID, refDate, rentCents, dueDate); err != nil {
			return nil, err
		}
	}

	accounts, err := queryVenueAccounts(ctx, r.pool, teamID, `ORDER BY reference_month DESC, due_date DESC LIMIT 12`, today)
	if err != nil {
		return nil, err
	}
	res := &VenueAccountsResponse{Accounts: accounts}
	res.OverdueCount, err = venueOverdueCount(ctx, r.pool, teamID, today)
	if err != nil {
		return nil, err
	}
	highlight, err := findVenueHighlight(ctx, r.pool, teamID, today)
	if err != nil {
		return nil, err
	}
	res.Highlight = highlight
	return res, nil
}

func findVenueHighlight(ctx context.Context, q rowQueryer, teamID, today string) (*VenueMonthlyAccount, error) {
	for _, cond := range []string{
		` AND status = 'PENDING' ORDER BY due_date ASC, reference_month ASC LIMIT 1`,
		` AND status = 'PAID' ORDER BY due_date DESC, reference_month DESC LIMIT 1`,
	} {
		a, err := scanVenueAccount(q.QueryRow(ctx, `SELECT `+venueAccountCols+` FROM venue_monthly_accounts WHERE team_id = $1`+cond, teamID), today)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return &a, nil
	}
	return nil, nil
}
