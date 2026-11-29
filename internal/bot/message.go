package bot

import (
	"fmt"
	"strings"
	"time"

	"github.com/rillsvai/luz/internal/loe"
	"github.com/rillsvai/luz/internal/state"
)

const (
	msgFormatError = "⚠️ Не вдається прочитати графік Львівобленерго — схоже, змінився формат сайту.\n" +
		"Поки бот не полагоджено, перевіряйте вручну: https://poweron.loe.lviv.ua"
	msgFormatFixed = "✅ Бот знову читає графік Львівобленерго."
)

// FormatChanges renders one Telegram message for changes that share a date, e.g.
//
//	📅 Графік на завтра, 30.11
//
//	🏠 Малиняки
//	🔴 Без світла:
//	• 18:00–21:00
//
//	🏠 Муроване
//	🟢 Світло буде весь день
//
// names maps a group id to its display name.
func FormatChanges(changes []state.Change, names map[string]string, today time.Time) string {
	if len(changes) == 0 {
		return ""
	}
	icon, title := "🔄", "Оновлений графік"
	for _, c := range changes {
		if !c.Updated {
			icon, title = "📅", "Графік"
			break
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s на %s", icon, title, dayLabel(changes[0].Schedule.Date, today))
	for _, c := range changes {
		name := names[c.Schedule.Group]
		if name == "" {
			name = "група " + c.Schedule.Group
		}
		fmt.Fprintf(&b, "\n\n🏠 %s\n", name)

		if len(c.Schedule.Outages) == 0 {
			b.WriteString("🟢 Світло буде весь день")
			continue
		}
		b.WriteString("🔴 Без світла:")
		for _, o := range c.Schedule.Outages {
			fmt.Fprintf(&b, "\n• %s–%s", o.From, o.To)
		}
	}
	return b.String()
}

// GroupByDate splits changes into runs sharing a date, keeping first-seen order.
func GroupByDate(changes []state.Change) [][]state.Change {
	var groups [][]state.Change
	index := map[time.Time]int{}
	for _, c := range changes {
		i, ok := index[c.Schedule.Date]
		if !ok {
			i = len(groups)
			index[c.Schedule.Date] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], c)
	}
	return groups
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
	y, m, d := t.In(loe.Location).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loe.Location)
}
