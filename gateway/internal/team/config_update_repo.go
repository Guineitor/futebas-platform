package team

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type configFieldChange struct {
	field        string
	column       string
	columnVal    any
	oldValue     *string
	newValue     string
	refMonth     *string
	applyCurrent bool
	weekdaySync  string
	noLog        bool
}

func strPtr(s string) *string { return &s }

func formatInt64Ptr(v *int64) *string {
	if v == nil {
		return nil
	}
	return strPtr(strconv.FormatInt(*v, 10))
}

func formatIntPtr(v *int) *string {
	if v == nil {
		return nil
	}
	return strPtr(strconv.Itoa(*v))
}

func diffTeamConfig(cur *Team, in UpdateTeamConfigInput, now time.Time) []configFieldChange {
	mensal := cur.PaymentFrequency == PaymentFrequencyMensal
	monthStr := now.Format("2006-01")
	out := []configFieldChange{}

	if in.MemberMonthlyFeeCents != nil && (cur.MemberMonthlyFeeCents == nil || *cur.MemberMonthlyFeeCents != *in.MemberMonthlyFeeCents) {
		out = append(out, configFieldChange{
			field: "memberMonthlyFeeCents", column: "member_monthly_fee_cents", columnVal: *in.MemberMonthlyFeeCents,
			oldValue: formatInt64Ptr(cur.MemberMonthlyFeeCents), newValue: strconv.FormatInt(*in.MemberMonthlyFeeCents, 10),
			refMonth: strPtr(monthStr), applyCurrent: in.applyCurrent(),
		})
	}
	if in.RentAmountCents != nil && *in.RentAmountCents != cur.RentAmountCents {
		c := configFieldChange{
			field: "rentAmountCents", column: "rent_amount_cents", columnVal: *in.RentAmountCents,
			oldValue: strPtr(strconv.FormatInt(cur.RentAmountCents, 10)), newValue: strconv.FormatInt(*in.RentAmountCents, 10),
		}
		if mensal {
			c.refMonth = strPtr(monthStr)
			c.applyCurrent = in.applyCurrent()
		}
		out = append(out, c)
	}
	if in.ValorAvulsoCents != nil && *in.ValorAvulsoCents != cur.ValorAvulsoCents {
		out = append(out, configFieldChange{
			field: "valorAvulsoCents", column: "valor_avulso_cents", columnVal: *in.ValorAvulsoCents,
			oldValue: strPtr(strconv.FormatInt(cur.ValorAvulsoCents, 10)), newValue: strconv.FormatInt(*in.ValorAvulsoCents, 10),
		})
	}
	if in.ExpectedMembers != nil && (cur.ExpectedMembers == nil || *cur.ExpectedMembers != *in.ExpectedMembers) {
		out = append(out, configFieldChange{
			field: "expectedMembers", column: "expected_members", columnVal: *in.ExpectedMembers,
			oldValue: formatIntPtr(cur.ExpectedMembers), newValue: strconv.Itoa(*in.ExpectedMembers),
		})
	}
	if in.PaymentDueDay != nil && (cur.PaymentDueDay == nil || *cur.PaymentDueDay != *in.PaymentDueDay) {
		out = append(out, configFieldChange{
			field: "paymentDueDay", column: "payment_due_day", columnVal: *in.PaymentDueDay,
			oldValue: formatIntPtr(cur.PaymentDueDay), newValue: strconv.Itoa(*in.PaymentDueDay),
		})
	}
	if in.ScheduleSlots != nil {
		slots := *in.ScheduleSlots
		weekdaysOut := make([]string, len(slots))
		for i, s := range slots {
			weekdaysOut[i] = s.Weekday
		}
		if !slices.Equal(cur.Weekdays, weekdaysOut) {
			out = append(out, configFieldChange{column: "weekdays", columnVal: weekdaysOut, weekdaySync: slots[0].Weekday, noLog: true})
		}
		if !slices.Equal(cur.ScheduleSlots, slots) || cur.Weekday != slots[0].Weekday || cur.StartTime != slots[0].StartTime {
			out = append(out, configFieldChange{
				field: "scheduleSlots", column: "schedule_slots", columnVal: string(encodeScheduleSlots(slots)),
				oldValue: strPtr(string(encodeScheduleSlots(cur.ScheduleSlots))), newValue: string(encodeScheduleSlots(slots)),
				refMonth: strPtr(monthStr),
			})
		}
		if cur.Weekday != slots[0].Weekday {
			out = append(out, configFieldChange{column: "weekday", columnVal: slots[0].Weekday, noLog: true})
		}
		if cur.StartTime != slots[0].StartTime {
			out = append(out, configFieldChange{column: "start_time", columnVal: slots[0].StartTime, noLog: true})
		}
	} else if in.Weekdays != nil && !slices.Equal(cur.Weekdays, *in.Weekdays) {
		out = append(out, configFieldChange{
			field: "weekdays", column: "weekdays", columnVal: *in.Weekdays,
			oldValue: strPtr(strings.Join(cur.Weekdays, ", ")), newValue: strings.Join(*in.Weekdays, ", "),
			weekdaySync: (*in.Weekdays)[0],
		})
		if mensal {
			slots := mergeWeekdaysSlots(cur, *in.Weekdays)
			out = append(out, configFieldChange{column: "schedule_slots", columnVal: string(encodeScheduleSlots(slots)), noLog: true})
			if cur.StartTime != slots[0].StartTime {
				out = append(out, configFieldChange{column: "start_time", columnVal: slots[0].StartTime, noLog: true})
			}
		}
	}
	if in.Modality != nil && *in.Modality != cur.Modality {
		out = append(out, configFieldChange{
			field: "modality", column: "modality", columnVal: *in.Modality,
			oldValue: strPtr(cur.Modality), newValue: *in.Modality,
		})
	}
	return out
}

// mergeWeekdaysSlots preserva horários próprios dos dias mantidos e usa start_time atual nos dias novos.
func mergeWeekdaysSlots(cur *Team, days []string) []ScheduleSlot {
	times := make(map[string]string, len(cur.ScheduleSlots))
	for _, s := range cur.ScheduleSlots {
		if _, canonical, ok := canonicalWeekday(s.Weekday); ok {
			times[canonical] = s.StartTime
		}
	}
	slots := make([]ScheduleSlot, 0, len(days))
	for _, d := range days {
		st, ok := times[d]
		if !ok {
			st = cur.StartTime
		}
		slots = append(slots, ScheduleSlot{Weekday: d, StartTime: st})
	}
	return slots
}

func (r *PgRepository) UpdateTeamConfig(ctx context.Context, teamID, userID string, in UpdateTeamConfigInput, now time.Time) (*Team, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cur, err := scanTeam(tx.QueryRow(ctx, `SELECT `+teamColumns+` FROM teams t WHERE t.id = $1 FOR UPDATE`, teamID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, &Error{Status: 403, Code: "FORBIDDEN", Message: "Racha não encontrado."}
	}
	if err != nil {
		return nil, err
	}
	if cur.LockedAt != nil {
		return nil, teamLockedError()
	}

	changes := diffTeamConfig(cur, in, now.UTC())
	if len(changes) > 0 {
		if err := applyTeamConfigChanges(ctx, tx, teamID, userID, changes, cur.PaymentFrequency, now.UTC()); err != nil {
			return nil, err
		}
	}

	role := ""
	query := `SELECT ` + teamColumns + `, (SELECT m.role FROM memberships m WHERE m.team_id = t.id AND m.user_id = $2)
		FROM teams t WHERE t.id = $1`
	updated, err := scanTeam(tx.QueryRow(ctx, query, teamID, userID), &role)
	if err != nil {
		return nil, err
	}
	updated.Role = role
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
}

func applyTeamConfigChanges(ctx context.Context, tx pgx.Tx, teamID, userID string, changes []configFieldChange, freq string, now time.Time) error {
	sets := make([]string, 0, len(changes)+1)
	args := []any{teamID}
	seenCols := make(map[string]bool, len(changes))
	for _, c := range changes {
		if seenCols[c.column] {
			continue
		}
		seenCols[c.column] = true
		args = append(args, c.columnVal)
		sets = append(sets, fmt.Sprintf("%s = $%d", c.column, len(args)))
		if c.column == "weekdays" && !seenCols["weekday"] {
			seenCols["weekday"] = true
			args = append(args, c.weekdaySync)
			sets = append(sets, fmt.Sprintf("weekday = $%d", len(args)))
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE teams SET `+strings.Join(sets, ", ")+` WHERE id = $1`, args...); err != nil {
		return err
	}

	refDate := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, c := range changes {
		if c.field == "memberMonthlyFeeCents" && c.applyCurrent {
			if _, err := tx.Exec(ctx, `UPDATE monthly_fees SET amount_cents = $1
				WHERE team_id = $2 AND status = 'PENDING' AND reference_month = $3`, c.columnVal, teamID, refDate); err != nil {
				return err
			}
		}
		if c.field == "rentAmountCents" && c.applyCurrent && freq == PaymentFrequencyMensal {
			if _, err := tx.Exec(ctx, `UPDATE venue_monthly_accounts SET amount_cents = $1
				WHERE team_id = $2 AND status = 'PENDING' AND reference_month = $3`, c.columnVal, teamID, refDate); err != nil {
				return err
			}
		}
	}

	for _, c := range changes {
		if c.noLog || c.field == "" {
			continue
		}
		const insertLog = `INSERT INTO team_finance_logs
			(team_id, actor_user_id, actor_username, action, field, old_value, new_value, reference_month, applied_current_competence, note)
			VALUES ($1, $2, (SELECT COALESCE(NULLIF(u.name, ''), u.email) FROM users u WHERE u.id = $2), 'team.update_config', $3, $4, $5, $6, $7, NULL)`
		if _, err := tx.Exec(ctx, insertLog, teamID, userID, c.field, c.oldValue, c.newValue, c.refMonth, c.applyCurrent); err != nil {
			return err
		}
	}
	return nil
}
