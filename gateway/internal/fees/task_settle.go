package fees

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
)

var taskLabels = map[string]string{
	"lavar_coletes":    "Lavar coletes",
	"costurar_coletes": "Costurar / remendar coletes",
	"levar_bola":       "Levar a bola",
	"sumula_caixa":     "Fazer a lista / súmula ou levar o caixa",
	"outros":           "Outros",
}

type TaskSettleInput struct {
	Month      string
	TargetType string
	TargetID   string
	TaskKey    string
	Note       string
}

type TaskSettleItem struct {
	ID          string    `json:"id"`
	TargetType  string    `json:"targetType"`
	TargetID    string    `json:"targetId"`
	TargetName  string    `json:"targetName"`
	TaskKey     string    `json:"taskKey"`
	TaskLabel   string    `json:"taskLabel"`
	Note        string    `json:"note"`
	ConfirmedBy string    `json:"confirmedBy"`
	CreatedAt   time.Time `json:"createdAt"`
}

func (s *Service) SettleTask(ctx context.Context, teamID, userID string, in TaskSettleInput) (*TaskSettleItem, error) {
	role, err := s.memberRole(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	if role != RolePresidente && role != RoleTesoureira {
		return nil, domainError(403, "FORBIDDEN_ROLE", "Somente o presidente ou a tesoureira podem executar esta ação.")
	}
	if !monthPattern.MatchString(in.Month) {
		return nil, domainError(400, "VALIDATION_ERROR", "month deve estar no formato YYYY-MM.")
	}
	ref, err := time.Parse("2006-01", in.Month)
	if err != nil || ref.Year() < 1 || ref.Format("2006-01") != in.Month {
		return nil, domainError(400, "VALIDATION_ERROR", "month deve estar no formato YYYY-MM.")
	}
	_, ok := taskLabels[in.TaskKey]
	if !ok {
		return nil, domainError(400, "VALIDATION_ERROR", "Tarefa inválida.")
	}
	in.Note = strings.TrimSpace(in.Note)
	noteLen := utf8.RuneCountInString(in.Note)
	if noteLen > 200 || (in.TaskKey == "outros" && noteLen < 3) {
		return nil, domainError(400, "VALIDATION_ERROR", "A nota deve ter de 3 a 200 caracteres para 'outros' e até 200 nas demais.")
	}
	if in.TargetType != "member" && in.TargetType != "external" {
		return nil, domainError(400, "VALIDATION_ERROR", "Tipo de alvo inválido.")
	}
	if len(in.TargetID) != 36 {
		return nil, domainError(422, "TARGET_NOT_IN_TEAM", "O alvo não pertence a este time.")
	}
	if _, err := uuid.Parse(in.TargetID); err != nil {
		return nil, domainError(422, "TARGET_NOT_IN_TEAM", "O alvo não pertence a este time.")
	}
	ref = time.Date(ref.Year(), ref.Month(), 1, 0, 0, 0, 0, time.UTC)
	return s.repo.SettleTask(ctx, teamID, userID, in, ref, s.now().UTC())
}

func (r *PgRepository) SettleTask(ctx context.Context, teamID, actorUserID string, in TaskSettleInput, refMonth time.Time, paidAt time.Time) (*TaskSettleItem, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var cfg teamConfig
	err = tx.QueryRow(ctx, `SELECT payment_frequency, rent_amount_cents, member_monthly_fee_cents, locked_at
FROM teams WHERE id = $1 FOR UPDATE`, teamID).Scan(&cfg.frequency, &cfg.rentCents, &cfg.memberFee, &cfg.lockedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domainError(404, "NOT_FOUND", "Racha não encontrado.")
	}
	if err != nil {
		return nil, err
	}
	if cfg.lockedAt != nil {
		return nil, domainError(409, "TEAM_LOCKED", "Racha encerrado não permite alterações.")
	}
	if cfg.frequency != "mensal" {
		return nil, domainError(400, "VALIDATION_ERROR", "Baixa por tarefa mensal exige racha com frequência mensal.")
	}

	isExternal := in.TargetType == "external"
	targetName, err := taskTargetInTeam(ctx, tx, teamID, in.TargetID, isExternal)
	if err != nil {
		return nil, err
	}
	if err := ensureMonthFees(ctx, tx, teamID, refMonth, cfg.rentCents, cfg.memberFee); err != nil {
		return nil, err
	}

	col, taskUserID, taskExtID := "user_id", &in.TargetID, (*string)(nil)
	if isExternal {
		col, taskUserID, taskExtID = "external_id", nil, &in.TargetID
	}
	var feeID, status string
	var paymentEntryID *string
	err = tx.QueryRow(ctx, `SELECT id, status, payment_entry_id FROM monthly_fees
WHERE team_id = $1 AND reference_month = $2 AND `+col+` = $3 FOR UPDATE`,
		teamID, refMonth, in.TargetID).Scan(&feeID, &status, &paymentEntryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, feeNotFoundError()
	}
	if err != nil {
		return nil, err
	}
	if status == StatusPaid && paymentEntryID != nil {
		return nil, domainError(409, "MONTHLY_FEE_ALREADY_PAID", "Mensalidade já foi paga em dinheiro e não pode ser convertida em tarefa.")
	}
	if _, err := tx.Exec(ctx, `UPDATE monthly_fees SET status = 'PAID', paid_at = COALESCE(paid_at, $2), paid_by = $3, payment_entry_id = NULL WHERE id = $1`,
		feeID, paidAt, actorUserID); err != nil {
		return nil, err
	}

	taskID, createdAt, err := upsertMonthTaskTx(ctx, tx, teamID, refMonth, taskUserID, taskExtID, in, actorUserID)
	if err != nil {
		return nil, err
	}
	label := taskLabels[in.TaskKey]
	logNote := label
	if in.Note != "" {
		logNote = label + ": " + in.Note
	}
	if err := insertFinanceLog(ctx, tx, financeLogEntry{
		teamID: teamID, actorID: actorUserID, action: "fee.settle_task", field: "monthlyFee",
		oldValue: status, newValue: StatusPaid, month: refMonth.Format("2006-01"), note: logNote,
	}); err != nil {
		return nil, err
	}
	out := &TaskSettleItem{
		ID: taskID, TargetType: in.TargetType, TargetID: in.TargetID, TargetName: targetName,
		TaskKey: in.TaskKey, TaskLabel: label, Note: in.Note, ConfirmedBy: actorUserID, CreatedAt: createdAt.UTC(),
	}
	return out, tx.Commit(ctx)
}

func taskTargetInTeam(ctx context.Context, tx pgx.Tx, teamID, targetID string, isExternal bool) (string, error) {
	query := `SELECT COALESCE(NULLIF(u.name, ''), u.email) FROM memberships m
JOIN users u ON u.id = m.user_id WHERE m.team_id = $1 AND m.user_id = $2`
	if isExternal {
		query = `SELECT COALESCE(nickname, '') FROM team_externals WHERE team_id = $1 AND id = $2 AND active = true`
	}
	var name string
	err := tx.QueryRow(ctx, query, teamID, targetID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domainError(422, "TARGET_NOT_IN_TEAM", "O alvo não pertence a este time.")
	}
	return name, err
}

func upsertMonthTaskTx(ctx context.Context, tx pgx.Tx, teamID string, refMonth time.Time, userID, extID *string, in TaskSettleInput, actorUserID string) (string, time.Time, error) {
	var id string
	var createdAt time.Time
	err := tx.QueryRow(ctx, `SELECT id FROM payment_task_settlements
WHERE team_id = $1 AND reference_month = $2 AND game_id IS NULL
  AND target_user_id IS NOT DISTINCT FROM $3 AND target_external_id IS NOT DISTINCT FROM $4
FOR UPDATE`, teamID, refMonth, userID, extID).Scan(&id)
	if err == nil {
		err = tx.QueryRow(ctx, `UPDATE payment_task_settlements SET task_key = $2, task_label = $3, note = $4, confirmed_by = $5
WHERE id = $1 RETURNING id, created_at`, id, in.TaskKey, taskLabels[in.TaskKey], in.Note, actorUserID).Scan(&id, &createdAt)
		return id, createdAt, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO payment_task_settlements
    (team_id, reference_month, game_id, target_user_id, target_external_id, task_key, task_label, note, confirmed_by)
VALUES ($1, $2, NULL, $3, $4, $5, $6, $7, $8) RETURNING id, created_at`,
		teamID, refMonth, userID, extID, in.TaskKey, taskLabels[in.TaskKey], in.Note, actorUserID).Scan(&id, &createdAt)
	return id, createdAt, err
}
