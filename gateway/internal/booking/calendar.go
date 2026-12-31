package booking

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	bahiaLoc      = loadBahiaLocation()
	startTimeRe   = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?::(\d{2}))?$`)
	weekdayLabels = map[string]time.Weekday{
		"domingo":       time.Sunday,
		"segunda":       time.Monday,
		"segunda-feira": time.Monday,
		"terça":         time.Tuesday,
		"terca":         time.Tuesday,
		"terça-feira":   time.Tuesday,
		"terca-feira":   time.Tuesday,
		"quarta":        time.Wednesday,
		"quarta-feira":  time.Wednesday,
		"quinta":        time.Thursday,
		"quinta-feira":  time.Thursday,
		"sexta":         time.Friday,
		"sexta-feira":   time.Friday,
		"sábado":        time.Saturday,
		"sabado":        time.Saturday,
	}
)

func loadBahiaLocation() *time.Location {
	loc, err := time.LoadLocation("America/Bahia")
	if err != nil {
		return time.FixedZone("America/Bahia", -3*60*60)
	}
	return loc
}

// ParseRachaWeekday mapeia labels do form (ex.: "quarta-feira", "terça", "sábado") para time.Weekday.
func ParseRachaWeekday(s string) (time.Weekday, bool) {
	wd, ok := weekdayLabels[strings.ToLower(strings.TrimSpace(s))]
	return wd, ok
}

// ParseStartTimeHM aceita HH:MM (hora com 1 ou 2 dígitos) e HH:MM:SS, validando faixas 0..23 e 0..59.
func ParseStartTimeHM(s string) (hour, min int, ok bool) {
	m := startTimeRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, false
	}
	hour, _ = strconv.Atoi(m[1])
	min, _ = strconv.Atoi(m[2])
	if hour < 0 || hour > 23 || min < 0 || min > 59 {
		return 0, 0, false
	}
	if m[3] != "" {
		sec, _ := strconv.Atoi(m[3])
		if sec < 0 || sec > 59 {
			return 0, 0, false
		}
	}
	return hour, min, true
}

// NextOccurrences calcula as próximas count ocorrências futuras estritas no fuso America/Bahia.
func NextOccurrences(weekday string, startTime string, count int, now time.Time) []time.Time {
	out := make([]time.Time, 0, max(count, 0))
	wd, okWD := ParseRachaWeekday(weekday)
	hour, min, okHM := ParseStartTimeHM(startTime)
	if !okWD || !okHM || count <= 0 {
		return out
	}
	nowLocal := now.In(bahiaLoc)
	days := (int(wd) - int(nowLocal.Weekday()) + 7) % 7
	first := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), hour, min, 0, 0, bahiaLoc).AddDate(0, 0, days)
	if !first.After(nowLocal) {
		first = first.AddDate(0, 0, 7)
	}
	for i := 0; i < count; i++ {
		out = append(out, first.AddDate(0, 0, 7*i))
	}
	return out
}

// lastDay devolve o último dia do mês m no ano y.
func lastDay(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// nextDueDate retorna o próximo vencimento (00:00 America/Bahia do dia dueDay deste ou do próximo mês).
func nextDueDate(dueDay *int, now time.Time) time.Time {
	day := 1
	if dueDay != nil && *dueDay >= 1 && *dueDay <= 31 {
		day = *dueDay
	}
	nowLocal := now.In(bahiaLoc)
	dueThisMonth := time.Date(nowLocal.Year(), nowLocal.Month(), min(day, lastDay(nowLocal.Year(), nowLocal.Month())), 0, 0, 0, 0, bahiaLoc)
	if nowLocal.Before(dueThisMonth) {
		return dueThisMonth
	}
	return dueThisMonth.AddDate(0, 1, 0)
}

// WindowOccurrences calcula ocorrências estritamente futuras (starts_at > now) e anteriores a windowEnd.
func WindowOccurrences(weekday, startTime string, windowEnd time.Time, now time.Time) []time.Time {
	out := make([]time.Time, 0)
	first := NextOccurrences(weekday, startTime, 1, now)
	if len(first) == 0 {
		return out
	}
	for t := first[0]; t.After(now) && t.Before(windowEnd); t = t.AddDate(0, 0, 7) {
		out = append(out, t)
	}
	return out
}

// monthlyWindowTargets retorna as ocorrências do ciclo até o próximo vencimento ou, se vazio, a 1ª futura.
func monthlyWindowTargets(weekday, startTime string, dueDay *int, now time.Time) []time.Time {
	targets := WindowOccurrences(weekday, startTime, nextDueDate(dueDay, now), now)
	if len(targets) == 0 {
		return NextOccurrences(weekday, startTime, 1, now)
	}
	return targets
}

// closesAtForFrequency define o corte da lista: início do jogo no mensal, 48h antes na diária.
func closesAtForFrequency(startsAt time.Time, paymentFrequency string) time.Time {
	if paymentFrequency == "mensal" {
		return startsAt
	}
	return startsAt.Add(-listCloseWindow)
}
