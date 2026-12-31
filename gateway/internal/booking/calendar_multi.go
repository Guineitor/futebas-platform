package booking

import (
	"sort"
	"time"
)

// monthlyWindowTargetsMulti calcula alvos para todos os dias selecionados em W
// (fallback para legacyWeekday quando weekdays está vazio). Com 1 dia preserva
// monthlyWindowTargets; com 2+ dias garante mínimo de 3 datas futuras intercaladas.
func monthlyWindowTargetsMulti(weekdays []string, legacyWeekday, startTime string, dueDay *int, now time.Time) []time.Time {
	w := effectiveWeekdays(weekdays, legacyWeekday)
	if len(w) == 0 {
		return []time.Time{}
	}
	if _, _, ok := ParseStartTimeHM(startTime); !ok {
		return []time.Time{}
	}
	if len(w) == 1 {
		return monthlyWindowTargets(w[0], startTime, dueDay, now)
	}

	windowEnd := nextDueDate(dueDay, now)
	targets := make([]time.Time, 0)
	for _, day := range w {
		targets = append(targets, WindowOccurrences(day, startTime, windowEnd, now)...)
	}
	targets = sortDedupTimes(targets)

	if len(targets) < 3 {
		pool := make([]time.Time, 0, len(w)*8)
		for _, day := range w {
			pool = append(pool, NextOccurrences(day, startTime, 8, now)...)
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

func effectiveWeekdays(weekdays []string, legacyWeekday string) []string {
	out := make([]string, 0, len(weekdays))
	seen := make(map[time.Weekday]bool, len(weekdays))
	for _, label := range weekdays {
		wd, ok := ParseRachaWeekday(label)
		if !ok || seen[wd] {
			continue
		}
		seen[wd] = true
		out = append(out, label)
	}
	if len(out) == 0 {
		if _, ok := ParseRachaWeekday(legacyWeekday); ok {
			return []string{legacyWeekday}
		}
		return nil
	}
	return out
}

func sortDedupTimes(in []time.Time) []time.Time {
	sort.Slice(in, func(i, j int) bool { return in[i].Before(in[j]) })
	out := make([]time.Time, 0, len(in))
	for _, t := range in {
		if !containsTime(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func containsTime(list []time.Time, t time.Time) bool {
	for _, item := range list {
		if item.Equal(t) {
			return true
		}
	}
	return false
}
