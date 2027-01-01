package team

import "strings"

var canonicalWeekdays = []string{
	"segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado", "domingo",
}

var weekdayAliases = map[string]int{
	"seg": 0, "segunda": 0, "segunda-feira": 0, "segunda feira": 0,
	"ter": 1, "terça": 1, "terca": 1, "terça-feira": 1, "terca-feira": 1, "terça feira": 1, "terca feira": 1,
	"qua": 2, "quarta": 2, "quarta-feira": 2, "quarta feira": 2,
	"qui": 3, "quinta": 3, "quinta-feira": 3, "quinta feira": 3,
	"sex": 4, "sexta": 4, "sexta-feira": 4, "sexta feira": 4,
	"sab": 5, "sáb": 5, "sábado": 5, "sabado": 5,
	"dom": 6, "domingo": 6,
}

func canonicalWeekday(raw string) (int, string, bool) {
	idx, ok := weekdayAliases[strings.ToLower(strings.TrimSpace(raw))]
	if !ok {
		return 0, "", false
	}
	return idx, canonicalWeekdays[idx], true
}

// normalizeWeekdays deduplica e ordena seg→dom, sincronizando weekday = weekdays[0].
func normalizeWeekdays(weekdays []string, weekday string) (string, []string, error) {
	if len(weekdays) > 0 {
		seen := make([]bool, len(canonicalWeekdays))
		for _, w := range weekdays {
			idx, _, ok := canonicalWeekday(w)
			if !ok {
				return "", nil, validationError("weekdays contém dia da semana inválido: " + strings.TrimSpace(w))
			}
			seen[idx] = true
		}
		out := make([]string, 0, len(weekdays))
		for i, ok := range seen {
			if ok {
				out = append(out, canonicalWeekdays[i])
			}
		}
		return out[0], out, nil
	}
	if strings.TrimSpace(weekday) == "" {
		return "", []string{}, nil
	}
	_, canonical, ok := canonicalWeekday(weekday)
	if !ok {
		return "", nil, validationError("weekday inválido: " + strings.TrimSpace(weekday))
	}
	return canonical, []string{canonical}, nil
}

func normalizeModality(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return ModalitySociety, nil
	}
	switch m {
	case ModalitySociety, ModalityFutsal, ModalityVarzea, ModalityOutros:
		return m, nil
	default:
		return "", validationError("modality deve ser society, futsal, varzea ou outros.")
	}
}

func normalizeCreateConfig(in *CreateTeamInput) error {
	freq, dueDay, err := normalizePaymentPeriodicity(in.PaymentFrequency, in.PaymentDueDay)
	if err != nil {
		return err
	}
	in.PaymentFrequency, in.PaymentDueDay = freq, dueDay

	modality, err := normalizeModality(in.Modality)
	if err != nil {
		return err
	}
	in.Modality = modality

	weekday, weekdays, err := normalizeWeekdays(in.Weekdays, in.Weekday)
	if err != nil {
		return err
	}
	in.Weekday, in.Weekdays = weekday, weekdays

	if freq == PaymentFrequencyDiaria {
		in.MemberMonthlyFeeCents, in.ExpectedMembers = nil, nil
		return nil
	}
	if in.RentAmountCents <= 0 {
		return validationError("rentAmountCents deve ser maior que zero quando paymentFrequency é mensal.")
	}
	if in.MemberMonthlyFeeCents == nil || *in.MemberMonthlyFeeCents <= 0 {
		return validationError("memberMonthlyFeeCents é obrigatório e deve ser maior que zero quando paymentFrequency é mensal.")
	}
	if in.ExpectedMembers == nil || *in.ExpectedMembers < 1 {
		return validationError("expectedMembers é obrigatório e deve ser maior ou igual a 1 quando paymentFrequency é mensal.")
	}
	return nil
}

func ensureTeamDefaults(t *Team) {
	if t.Modality == "" {
		t.Modality = ModalitySociety
	}
	if t.Weekdays == nil {
		t.Weekdays = []string{}
	}
	if t.ScheduleSlots == nil {
		t.ScheduleSlots = []ScheduleSlot{}
	}
	if t.PaymentFrequency == PaymentFrequencyMensal && len(t.ScheduleSlots) == 0 {
		if slots, _, _, _, err := fallbackScheduleSlots(t.Weekdays, t.Weekday, t.StartTime); err == nil {
			t.ScheduleSlots = slots
		}
	}
}
