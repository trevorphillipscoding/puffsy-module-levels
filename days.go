package main

import (
	"strconv"
	"time"
	_ "time/tzdata" // TinyGo builds have no timezones of their own

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// This file is how much XP the whole Server earned each day, for the chart
// on the Leaderboard Page.
//
// A document in the "days" Collection is one day:
//   - day, its date in the Server Timezone, as days since 1970, which is
//     also the document's ID;
//   - chat, reactions and voice, the XP members earned from each.

const daysCollection = "days"

const (
	// chartDays is how many days the chart shows, today the last.
	chartDays = 30
	// keepDays is how many days before today the daily XP goes back.
	keepDays = 90
)

// sources are the chart's series, in order: the field of a day's document,
// and its name.
var sources = []struct{ field, name string }{
	{"chat", "Chat"},
	{"reactions", "Reactions"},
	{"voice", "Voice"},
}

// source is the field of a day's document that an activity counts toward.
func (a activity) source() string {
	switch a {
	case chatting:
		return "chat"
	case talking:
		return "voice"
	}
	return "reactions"
}

// dated is what the daily XP needs of any handler.
type dated interface {
	Collection(name string) *puffsy.Documents
	Now() time.Time
	ServerTimezone() (string, error)
}

// today is the Server's date now, as days since 1970.
func today(c dated) (int64, error) {
	name, err := c.ServerTimezone()
	if err != nil {
		return 0, err
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return 0, err
	}
	y, m, d := c.Now().In(zone).Date()
	return dayNumber(time.Date(y, m, d, 0, 0, 0, 0, time.UTC)), nil
}

// addToday adds XP members earned to today's.
func addToday(c dated, by activity, xp int64) error {
	day, err := today(c)
	if err != nil {
		return err
	}
	_, err = c.Collection(daysCollection).Increment(strconv.FormatInt(day, 10), by.source(), xp, puffsy.WithInt("day", day))
	return err
}

// clearUp drops the daily XP from more than keepDays ago. There's one
// document a day, so one query finds far more than a day's worth.
func clearUp(f *puffsy.Firing) error {
	day, err := today(f)
	if err != nil {
		return err
	}
	days := f.Collection(daysCollection)
	old, err := days.Query(puffsy.ByInt("day").LessThan(day - keepDays))
	if err != nil {
		return err
	}
	for _, doc := range old {
		if err := days.Delete(doc.ID); err != nil {
			return err
		}
	}
	return nil
}

// dailyChart is the XP members earned on each of the last chartDays days,
// or a sentence when there was none.
func dailyChart(c dated) (puffsy.Block, error) {
	last, err := today(c)
	if err != nil {
		return puffsy.Block{}, err
	}
	first := last - chartDays + 1
	docs, err := c.Collection(daysCollection).Query(puffsy.ByInt("day").Between(first, last))
	if err != nil {
		return puffsy.Block{}, err
	}
	if len(docs) == 0 {
		return puffsy.Paragraph(puffsy.Text("Nobody has earned any XP in the last 30 days.")), nil
	}
	noons := make([]time.Time, chartDays)
	for i := range noons {
		// At noon UTC, a day reads as its own date almost anywhere.
		noons[i] = time.Unix(0, 0).UTC().Add(time.Duration(first+int64(i))*day + day/2)
	}
	var series []puffsy.ChartSeries
	for _, s := range sources {
		daily := make([]int64, chartDays)
		for _, doc := range docs {
			on, _ := doc.Int("day")
			daily[on-first], _ = doc.Int(s.field)
		}
		series = append(series, puffsy.Series(s.name, daily...))
	}
	return puffsy.LineChart("XP each day", puffsy.Times(noons...), series...), nil
}
