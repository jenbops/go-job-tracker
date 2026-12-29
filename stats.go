package main

import (
	"database/sql"
	"fmt"
	"time"
)

// Count is one bar in a chart.
type Count struct {
	Label string
	N     int
	Pct   int // bar width from 3 to 100, relative to the biggest bar in its chart
}

// Stats holds everything the stats page shows.
type Stats struct {
	Total    int
	ByStatus []Count
	BySource []Count
	ByWeek   []Count
	TWC      []TWCWeek
}

const (
	twcWeeklyNeed = 5  // check against your TWC notice
	twcWeeksShown = 12 // how many benefit weeks to list
)

// TWCWeek is one Sunday-to-Saturday TWC benefit week.
type TWCWeek struct {
	Start, End          string // m/d/yyyy
	N, Need, Short, Pct int
	Met, Current        bool
}

// GetStats counts applications by status, source and week.
func GetStats(db *sql.DB) (Stats, error) {
	var s Stats
	if err := db.QueryRow(`SELECT COUNT(*) FROM applications`).Scan(&s.Total); err != nil {
		return s, fmt.Errorf("count applications: %w", err)
	}

	var err error
	s.ByStatus, err = countBy(db, `
		SELECT CASE WHEN status = '' THEN '(none)' ELSE status END, COUNT(*)
		FROM applications GROUP BY 1 ORDER BY COUNT(*) DESC, 1`)
	if err != nil {
		return s, err
	}
	s.BySource, err = countBy(db, `
		SELECT CASE WHEN source = '' THEN '(none)' ELSE source END, COUNT(*)
		FROM applications GROUP BY 1 ORDER BY COUNT(*) DESC, 1 LIMIT 10`)
	if err != nil {
		return s, err
	}
	// date(d, '-6 days', 'weekday 1') is the Monday on or before d.
	s.ByWeek, err = countBy(db, `
		SELECT date(date_reviewed, '-6 days', 'weekday 1') AS week, COUNT(*)
		FROM applications
		WHERE date(date_reviewed) IS NOT NULL
		GROUP BY week ORDER BY week DESC LIMIT 12`)
	if err != nil {
		return s, err
	}
	s.TWC, err = twcWeeks(db, time.Now())
	if err != nil {
		return s, err
	}
	for i := range s.ByWeek {
		s.ByWeek[i].Label = "Week of " + displayDate(s.ByWeek[i].Label)
	}
	return s, nil
}

// countBy runs a query that returns (label, count) rows and sizes the bars.
func countBy(db *sql.DB, query string) ([]Count, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("stats query: %w", err)
	}
	defer rows.Close()

	var out []Count
	biggest := 0
	for rows.Next() {
		var c Count
		if err := rows.Scan(&c.Label, &c.N); err != nil {
			return nil, fmt.Errorf("read stats row: %w", err)
		}
		if c.N > biggest {
			biggest = c.N
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Pct = out[i].N * 100 / biggest
		if out[i].Pct < 3 {
			out[i].Pct = 3 // keep tiny bars visible
		}
	}
	return out, nil
}
func twcWeeks(db *sql.DB, today time.Time) ([]TWCWeek, error) {
	rows, err := db.Query(`
		SELECT date(date_reviewed, '-6 days', 'weekday 0') AS week, COUNT(*)
		FROM applications
		WHERE date(date_reviewed) IS NOT NULL
		  AND LOWER(reported) = 'yes'
		  AND COALESCE(status, '') <> 'Passed'
		GROUP BY week`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int{}
	for rows.Next() {
		var week string
		var n int
		if err := rows.Scan(&week, &n); err != nil {
			return nil, err
		}
		counts[week] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	thisSunday := today.AddDate(0, 0, -int(today.Weekday()))
	var out []TWCWeek
	for i := 0; i < twcWeeksShown; i++ {
		start := thisSunday.AddDate(0, 0, -7*i)
		end := start.AddDate(0, 0, 6)
		n := counts[start.Format("2006-01-02")]
		short := twcWeeklyNeed - n
		if short < 0 {
			short = 0
		}
		pct := n * 100 / twcWeeklyNeed
		if pct > 100 {
			pct = 100
		}
		out = append(out, TWCWeek{
			Start:   start.Format("1/2/2006"),
			End:     end.Format("1/2/2006"),
			N:       n,
			Need:    twcWeeklyNeed,
			Short:   short,
			Pct:     pct,
			Met:     n >= twcWeeklyNeed,
			Current: i == 0,
		})
	}
	return out, nil
}
