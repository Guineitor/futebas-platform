package booking

import (
	"sort"
	"time"
)

// monthlyWindowTargetsSlots calcula alvos mensais respeitando o horário de cada slot.
// Sem slots válidos cai para weekdays/legacyWeekday com startTime único. Com 1 único
// slot preserva monthlyWindowTargets; com 2+ garante mínimo de 3 datas futuras.
func monthlyWindowTargetsSlots(slots []ScheduleSlot, legacyWeekdays []string, legacyWeekday, startTime string, dueDay *int, now time.Time) []time.Time {
	eff := effectiveSlots(slots, legacyWeekdays, legacyWeekday, startTime)
	if len(eff) == 0 {
		return []time.Time{}
	}
	if len(eff) == 1 {
		return monthlyWindowTargets(eff[0].Weekday, eff[0].StartTime, dueDay, now)
	}

	windowEnd := nextDueDate(dueDay, now)
	targets := make([]time.Time, 0)
	for _, s := range eff {
		targets = append(targets, WindowOccurrences(s.Weekday, s.StartTime, windowEnd, now)...)
	}
	targets = sortDedupTimes(targets)

	if len(targets) < 3 {
		pool := make([]time.Time, 0, len(eff)*8)
		for _, s := range eff {
			pool = append(pool, NextOccurrences(s.Weekday, s.StartTime, 8, now)...)
		}
		pool = sortDedupTimes(pool)
		for _, t := range pool {
			if len(targets) >= 3 {
				break
			}
			if !containsTime(targets, t) {
				targets = append(targets, t)
			}
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Before(targets[j]) })
	return targets
}

func effectiveSlots(slots []ScheduleSlot, legacyWeekdays []string, legacyWeekday, startTime string) []ScheduleSlot {
	if len(slots) > 0 {
		out := make([]ScheduleSlot, 0, len(slots))
		seen := make(map[time.Weekday]bool, len(slots))
		for _, s := range slots {
			wd, okWD := ParseRachaWeekday(s.Weekday)
			_, _, okHM := ParseStartTimeHM(s.StartTime)
			if !okWD || !okHM || seen[wd] {
				continue
			}
			seen[wd] = true
			out = append(out, s)
		}
		return out
	}
	if _, _, ok := ParseStartTimeHM(startTime); !ok {
		return nil
	}
	w := effectiveWeekdays(legacyWeekdays, legacyWeekday)
	out := make([]ScheduleSlot, 0, len(w))
	for _, day := range w {
		out = append(out, ScheduleSlot{Weekday: day, StartTime: startTime})
	}
	return out
}
