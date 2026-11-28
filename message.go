package main

import (
	"fmt"
	"strings"
	"time"
)

const (
	msgFormatError = "⚠️ Не вдається прочитати графік Львівобленерго — схоже, змінився формат сайту.\n" +
		"Поки бот не полагоджено, перевіряйте вручну: https://poweron.loe.lviv.ua"
	msgFormatFixed = "✅ Бот знову читає графік Львівобленерго."
)

// FormatChange renders the Telegram message for a new or updated schedule, e.g.
//
//	📅 Графік на завтра, 30.11 — група 1.1
//	🔴 Без світла:
//	• 18:00–21:00
func FormatChange(c Change, group string, today time.Time) string {
	var b strings.Builder
	icon, title := "📅", "Графік"
	if c.Updated {
		icon, title = "🔄", "Оновлений графік"
	}
	fmt.Fprintf(&b, "%s %s на %s — група %s\n", icon, title, dayLabel(c.Schedule.Date, today), group)

	if len(c.Schedule.Outages) == 0 {
		b.WriteString("🟢 Світло буде весь день")
		return b.String()
	}
	b.WriteString("🔴 Без світла:")
	for _, o := range c.Schedule.Outages {
		fmt.Fprintf(&b, "\n• %s–%s", o.From, o.To)
	}
	return b.String()
}

func dayLabel(date, today time.Time) string {
	short := date.Format("02.01")
	switch {
	case date.Equal(today):
		return "сьогодні, " + short
	case date.Equal(today.AddDate(0, 0, 1)):
		return "завтра, " + short
	default:
		return short
	}
}

// startOfDay returns midnight of t's day in Kyiv.
func startOfDay(t time.Time) time.Time {
	y, m, d := t.In(kyiv).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, kyiv)
}
