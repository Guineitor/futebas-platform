package team

import (
	"context"
	"net/http"
)

// UpdateTeamConfigInput representa o corpo JSON de PATCH /api/teams/{teamId}.
type UpdateTeamConfigInput struct {
	MemberMonthlyFeeCents *int64          `json:"memberMonthlyFeeCents"`
	RentAmountCents       *int64          `json:"rentAmountCents"`
	ValorAvulsoCents      *int64          `json:"valorAvulsoCents"`
	ExpectedMembers       *int            `json:"expectedMembers"`
	PaymentDueDay         *int            `json:"paymentDueDay"`
	Weekdays              *[]string       `json:"weekdays"`
	Modality              *string         `json:"modality"`
	ApplyToCurrentMonth   *bool           `json:"applyToCurrentMonth"`
	PaymentFrequency      *string         `json:"paymentFrequency"`
	ScheduleSlots         *[]ScheduleSlot `json:"scheduleSlots,omitempty"`
}

func (in UpdateTeamConfigInput) hasConfigField() bool {
	return in.MemberMonthlyFeeCents != nil || in.RentAmountCents != nil || in.ValorAvulsoCents != nil ||
		in.ExpectedMembers != nil || in.PaymentDueDay != nil || in.Weekdays != nil || in.Modality != nil ||
		in.ScheduleSlots != nil
}

func (in UpdateTeamConfigInput) hasTreasurerForbiddenField() bool {
	return in.RentAmountCents != nil || in.ValorAvulsoCents != nil || in.ExpectedMembers != nil ||
		in.PaymentDueDay != nil || in.Weekdays != nil || in.Modality != nil || in.ScheduleSlots != nil
}

func (in UpdateTeamConfigInput) applyCurrent() bool {
	return in.ApplyToCurrentMonth != nil && *in.ApplyToCurrentMonth
}

func teamLockedError() *Error {
	return &Error{Status: http.StatusConflict, Code: "TEAM_LOCKED", Message: "Este racha é histórico e está em somente leitura."}
}

func forbiddenRoleError(msg string) *Error {
	return &Error{Status: http.StatusForbidden, Code: "FORBIDDEN_ROLE", Message: msg}
}

// UpdateTeamConfig valida RBAC por campo e delega a atualização transacional ao repositório.
func (s *Service) UpdateTeamConfig(ctx context.Context, teamID, userID string, in UpdateTeamConfigInput) (*Team, error) {
	actorTeam, err := s.GetForMember(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	switch actorTeam.Role {
	case RoleMembro:
		return nil, forbiddenRoleError("Membros não podem alterar a configuração do racha.")
	case RoleTesoureira:
		if in.hasTreasurerForbiddenField() {
			return nil, forbiddenRoleError("Tesoureira só pode alterar memberMonthlyFeeCents.")
		}
	}
	if in.PaymentFrequency != nil {
		return nil, validationError("paymentFrequency não pode ser alterado aqui; use POST /api/teams/{teamId}/switch-frequency.")
	}
	if !in.hasConfigField() {
		return nil, validationError("Informe ao menos um campo de configuração para alterar.")
	}
	if actorTeam.LockedAt != nil {
		return nil, teamLockedError()
	}
	if err := normalizeUpdateConfigInput(&in, actorTeam.PaymentFrequency); err != nil {
		return nil, err
	}
	return s.repo.UpdateTeamConfig(ctx, teamID, userID, in, s.now())
}

func normalizeUpdateConfigInput(in *UpdateTeamConfigInput, freq string) error {
	mensal := freq == PaymentFrequencyMensal
	if in.MemberMonthlyFeeCents != nil {
		if *in.MemberMonthlyFeeCents <= 0 || !mensal {
			return validationError("memberMonthlyFeeCents deve ser maior que zero e só é permitido no racha mensal.")
		}
	}
	if in.RentAmountCents != nil && *in.RentAmountCents < 1 {
		return validationError("rentAmountCents deve ser maior ou igual a 1.")
	}
	if in.ValorAvulsoCents != nil && *in.ValorAvulsoCents < 0 {
		return validationError("valorAvulsoCents deve ser maior ou igual a 0.")
	}
	if in.ExpectedMembers != nil {
		if *in.ExpectedMembers < 1 || !mensal {
			return validationError("expectedMembers deve ser maior ou igual a 1 e só é permitido no racha mensal.")
		}
	}
	if in.PaymentDueDay != nil {
		if *in.PaymentDueDay < 1 || *in.PaymentDueDay > 31 || !mensal {
			return validationError("paymentDueDay deve estar entre 1 e 31 e só é permitido no racha mensal.")
		}
	}
	if in.Weekdays != nil {
		if len(*in.Weekdays) == 0 {
			return validationError("weekdays deve conter ao menos um dia (minItems: 1).")
		}
		_, days, err := normalizeWeekdays(*in.Weekdays, "")
		if err != nil {
			return err
		}
		in.Weekdays = &days
	}
	if in.ScheduleSlots != nil {
		if !mensal {
			if len(*in.ScheduleSlots) > 0 {
				return validationError("scheduleSlots só é permitido no racha mensal.")
			}
			in.ScheduleSlots = nil
		} else {
			if len(*in.ScheduleSlots) == 0 || len(*in.ScheduleSlots) > 7 {
				return validationError("scheduleSlots deve ter entre 1 e 7 dias.")
			}
			slots, _, _, _, err := normalizeScheduleSlots(*in.ScheduleSlots, nil, "", "", true)
			if err != nil {
				return err
			}
			in.ScheduleSlots = &slots
		}
	}
	if in.Modality != nil {
		m, err := normalizeModality(*in.Modality)
		if err != nil {
			return err
		}
		in.Modality = &m
	}
	return nil
}

func (h *Handler) updateTeamConfig(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	var body UpdateTeamConfigInput
	if !decodeBody(w, r, &body) {
		return
	}
	t, err := h.svc.UpdateTeamConfig(r.Context(), r.PathValue("teamId"), userID, body)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}
