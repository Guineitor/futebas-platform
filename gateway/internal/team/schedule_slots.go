package team

import (
	"encoding/json"
	"strings"
	"time"
)

// ScheduleSlot representa um par dia da semana + horário próprio de um racha mensal.
type ScheduleSlot struct {
	Weekday   string `json:"weekday"`
	StartTime string `json:"startTime"`
}

// normalizeScheduleSlots valida e normaliza pares dia+horário no mensal e mantém diária intacta.
func normalizeScheduleSlots(input []ScheduleSlot, weekdays []string, legacyWeekday, startTime string, isMonthly bool) (slots []ScheduleSlot, weekdaysOut []string, weekdayOut, startTimeOut string, err error) {
	if !isMonthly {
		return []ScheduleSlot{}, weekdays, legacyWeekday, startTime, nil
	}
	if len(input) > 0 {
		if len(input) > 7 {
			return nil, nil, "", "", validationError("scheduleSlots deve ter entre 1 e 7 dias.")
		}
		seen := make(map[time.Weekday]bool, len(input))
		slots = make([]ScheduleSlot, 0, len(input))
		weekdaysOut = make([]string, 0, len(input))
		for _, s := range input {
			idx, canonical, ok := canonicalWeekday(s.Weekday)
			if !ok {
				return nil, nil, "", "", validationError("scheduleSlots contém dia da semana inválido: " + strings.TrimSpace(s.Weekday))
			}
			wd := canonicalTimeWeekday(idx)
			if seen[wd] {
				return nil, nil, "", "", validationError("scheduleSlots não pode repetir o mesmo dia da semana.")
			}
			seen[wd] = true
			hm := s.StartTime
			if len(hm) != 5 {
				return nil, nil, "", "", validationError("startTime de scheduleSlots deve estar no formato HH:MM (24h).")
			}
			parsed, parseErr := time.Parse("15:04", hm)
			if parseErr != nil || parsed.Format("15:04") != hm {
				return nil, nil, "", "", validationError("startTime de scheduleSlots deve estar no formato HH:MM (24h).")
			}
			normTime := parsed.Format("15:04")
			slots = append(slots, ScheduleSlot{Weekday: canonical, StartTime: normTime})
			weekdaysOut = append(weekdaysOut, canonical)
		}
		return slots, weekdaysOut, slots[0].Weekday, slots[0].StartTime, nil
	}
	return fallbackScheduleSlots(weekdays, legacyWeekday, startTime)
}

// fallbackScheduleSlots deriva pares a partir de weekdays/legacyWeekday e startTime sem mutar legado.
func fallbackScheduleSlots(weekdays []string, legacyWeekday, startTime string) ([]ScheduleSlot, []string, string, string, error) {
	seen := make([]bool, len(canonicalWeekdays))
	for _, w := range weekdays {
		if idx, _, ok := canonicalWeekday(w); ok {
			seen[idx] = true
		}
	}
	weekdaysOut := make([]string, 0, len(weekdays))
	for i, ok := range seen {
		if ok {
			weekdaysOut = append(weekdaysOut, canonicalWeekdays[i])
		}
	}
	if len(weekdaysOut) == 0 {
		if _, canonical, ok := canonicalWeekday(legacyWeekday); ok {
			weekdaysOut = append(weekdaysOut, canonical)
		} else {
			return []ScheduleSlot{}, []string{}, legacyWeekday, startTime, nil
		}
	}
	slots := make([]ScheduleSlot, 0, len(weekdaysOut))
	for _, w := range weekdaysOut {
		slots = append(slots, ScheduleSlot{Weekday: w, StartTime: startTime})
	}
	return slots, weekdaysOut, weekdaysOut[0], startTime, nil
}

func canonicalTimeWeekday(idx int) time.Weekday {
	// canonicalWeekdays inicia em segunda-feira; time.Weekday tem domingo = 0.
	return time.Weekday((idx + 1) % 7)
}

func decodeScheduleSlots(raw []byte) []ScheduleSlot {
	if len(raw) == 0 {
		return []ScheduleSlot{}
	}
	var slots []ScheduleSlot
	if err := json.Unmarshal(raw, &slots); err != nil || slots == nil {
		return []ScheduleSlot{}
	}
	return slots
}

func encodeScheduleSlots(slots []ScheduleSlot) []byte {
	if len(slots) == 0 {
		return []byte("[]")
	}
	b, err := json.Marshal(slots)
	if err != nil {
		return []byte("[]")
	}
	return b
}
