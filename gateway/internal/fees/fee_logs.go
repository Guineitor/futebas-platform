package fees

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

type financeLogEntry struct {
	teamID   string
	actorID  string
	action   string
	field    string
	oldValue string
	newValue string
	month    string
	note     string
}

func insertFinanceLog(ctx context.Context, tx pgx.Tx, l financeLogEntry) error {
	_, err := tx.Exec(ctx, `INSERT INTO team_finance_logs
    (team_id, actor_user_id, actor_username, action, field, old_value, new_value, reference_month, applied_current_competence, note)
VALUES ($1, $2, COALESCE((SELECT COALESCE(NULLIF(u.name, ''), u.email) FROM users u WHERE u.id = $2), ''), $3, $4, $5, $6, $7, false, $8)`,
		l.teamID, l.actorID, l.action, l.field, l.oldValue, l.newValue, l.month, l.note)
	return err
}

func effectiveReverseReason(reason string) string {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return "Estorno de baixa equivocada"
	}
	return trimmed
}

func feeFieldAndActions(isExternal bool) (actionSettle, actionReverse, field string) {
	if isExternal {
		return "fee.settle_external", "fee.reverse_external", "externalMonthlyFeePayment"
	}
	return "fee.settle", "fee.reverse", "monthlyFeePayment"
}
