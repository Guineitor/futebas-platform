package team

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"
)

// SwitchFrequencyInput representa o corpo JSON de POST /api/teams/{teamId}/switch-frequency.
type SwitchFrequencyInput struct {
	PaymentFrequency      string    `json:"paymentFrequency"`
	RentAmountCents       *int64    `json:"rentAmountCents"`
	MemberMonthlyFeeCents *int64    `json:"memberMonthlyFeeCents"`
	ExpectedMembers       *int      `json:"expectedMembers"`
	PaymentDueDay         *int      `json:"paymentDueDay"`
	Weekdays              *[]string `json:"weekdays"`
	Weekday               *string   `json:"weekday"`
	StartTime             *string   `json:"startTime"`
	ValorAvulsoCents      *int64    `json:"valorAvulsoCents"`
	Modality              *string   `json:"modality"`
}

func baseTeamName(name string) string {
	base := strings.TrimSpace(name)
	prefixes := []string{"Antigo - ", "Mensal - ", "Diária - "}
	for {
		removed := false
		for _, p := range prefixes {
			if strings.HasPrefix(base, p) {
				base = strings.TrimSpace(strings.TrimPrefix(base, p))
				removed = true
			}
		}
		if !removed {
			break
		}
	}
	for _, p := range prefixes {
		if base == strings.TrimSuffix(p, " ") {
			return "Racha"
		}
	}
	if base == "" {
		return "Racha"
	}
	return base
}

func derivedWeekdayWeekdays(a *Team, in SwitchFrequencyInput, targetFreq string) (string, []string, error) {
	if targetFreq == PaymentFrequencyMensal {
		if in.Weekdays != nil && len(*in.Weekdays) > 0 {
			return normalizeWeekdays(*in.Weekdays, "")
		}
		if in.Weekday != nil && strings.TrimSpace(*in.Weekday) != "" {
			return normalizeWeekdays(nil, *in.Weekday)
		}
		return normalizeWeekdays(a.Weekdays, a.Weekday)
	}
	// Diária usa um único dia coerente em weekday e weekdays.
	rawDay := ""
	switch {
	case in.Weekday != nil && strings.TrimSpace(*in.Weekday) != "":
		rawDay = *in.Weekday
	case in.Weekdays != nil && len(*in.Weekdays) > 0:
		rawDay = (*in.Weekdays)[0]
	case a.Weekday != "":
		rawDay = a.Weekday
	case len(a.Weekdays) > 0:
		rawDay = a.Weekdays[0]
	}
	if rawDay == "" {
		return "", []string{}, nil
	}
	_, canonical, ok := canonicalWeekday(rawDay)
	if !ok {
		return "", nil, validationError("weekday inválido: " + strings.TrimSpace(rawDay))
	}
	return canonical, []string{canonical}, nil
}

func buildDerivedTeam(a *Team, actorID string, in SwitchFrequencyInput) (*Team, string, error) {
	freq := strings.TrimSpace(in.PaymentFrequency)
	if freq != PaymentFrequencyDiaria && freq != PaymentFrequencyMensal {
		return nil, "", validationError("paymentFrequency deve ser diaria ou mensal.")
	}
	if freq == a.PaymentFrequency {
		return nil, "", validationError("Escolha uma periodicidade diferente da atual para mudar o tipo do racha.")
	}
	if in.ValorAvulsoCents != nil && *in.ValorAvulsoCents < 0 {
		return nil, "", validationError("valorAvulsoCents deve ser maior ou igual a zero.")
	}
	modality := a.Modality
	if in.Modality != nil {
		m, err := normalizeModality(*in.Modality)
		if err != nil {
			return nil, "", err
		}
		modality = m
	}
	if modality == "" {
		modality = ModalitySociety
	}
	startTime := a.StartTime
	if in.StartTime != nil {
		startTime = strings.TrimSpace(*in.StartTime)
	}
	if utf8.RuneCountInString(startTime) > 10 {
		return nil, "", validationError("startTime deve ter no máximo 10 caracteres.")
	}
	weekday, weekdays, err := derivedWeekdayWeekdays(a, in, freq)
	if err != nil {
		return nil, "", err
	}

	valorAvulso := a.ValorAvulsoCents
	if in.ValorAvulsoCents != nil {
		valorAvulso = *in.ValorAvulsoCents
	}
	base := baseTeamName(a.Name)
	prefix := "Diária - "
	b := &Team{
		Name: prefix + base, Kind: a.Kind, Weekday: weekday, Weekdays: weekdays,
		StartTime: startTime, VenueName: a.VenueName, WelcomeText: a.WelcomeText,
		PaymentFrequency: freq, Modality: modality, ValorAvulsoCents: valorAvulso,
		OriginTeamID: strPtr(a.ID), CreatedBy: actorID,
	}
	if freq == PaymentFrequencyMensal {
		if in.RentAmountCents == nil || *in.RentAmountCents <= 0 {
			return nil, "", validationError("rentAmountCents é obrigatório e deve ser maior que zero para racha mensal.")
		}
		if in.MemberMonthlyFeeCents == nil || *in.MemberMonthlyFeeCents <= 0 {
			return nil, "", validationError("memberMonthlyFeeCents é obrigatório e deve ser maior que zero para racha mensal.")
		}
		if in.ExpectedMembers == nil || *in.ExpectedMembers < 1 {
			return nil, "", validationError("expectedMembers é obrigatório e deve ser maior ou igual a 1 para racha mensal.")
		}
		if in.PaymentDueDay == nil || *in.PaymentDueDay < 1 || *in.PaymentDueDay > 31 {
			return nil, "", validationError("paymentDueDay é obrigatório e deve estar entre 1 e 31 para racha mensal.")
		}
		b.Name = "Mensal - " + base
		b.RentAmountCents = *in.RentAmountCents
		b.MemberMonthlyFeeCents = in.MemberMonthlyFeeCents
		b.ExpectedMembers = in.ExpectedMembers
		b.PaymentDueDay = in.PaymentDueDay
	} else if in.RentAmountCents != nil {
		if *in.RentAmountCents < 0 {
			return nil, "", validationError("rentAmountCents deve ser maior ou igual a zero.")
		}
		b.RentAmountCents = *in.RentAmountCents
	} else {
		b.RentAmountCents = a.RentAmountCents
	}
	return b, "Antigo - " + base, nil
}

// SwitchFrequency deriva um novo racha B trocando a periodicidade e trava o racha de origem A.
func (s *Service) SwitchFrequency(ctx context.Context, teamID, actorUserID string, in SwitchFrequencyInput) (*Team, error) {
	actorTeam, err := s.GetForMember(ctx, teamID, actorUserID)
	if err != nil {
		return nil, err
	}
	if actorTeam.Role != RolePresidente {
		return nil, forbiddenRoleError("Somente a presidente pode mudar a periodicidade do racha.")
	}
	b, newNameA, err := buildDerivedTeam(actorTeam, actorUserID, in)
	if err != nil {
		return nil, err
	}
	for range 3 {
		code, err := newInviteCode()
		if err != nil {
			return nil, err
		}
		b.InviteCode = code
		created, err := s.repo.SwitchFrequency(ctx, teamID, actorUserID, b, newNameA, s.now())
		if errors.Is(err, ErrInviteCodeTaken) {
			continue
		}
		if err != nil {
			return nil, err
		}
		ensureTeamDefaults(created)
		return created, nil
	}
	return nil, errors.New("não foi possível gerar invite_code único")
}

func (h *Handler) switchFrequency(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	var body SwitchFrequencyInput
	if !decodeBody(w, r, &body) {
		return
	}
	t, err := h.svc.SwitchFrequency(r.Context(), r.PathValue("teamId"), userID, body)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}
