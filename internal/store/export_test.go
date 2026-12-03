package store

import "github.com/henry40408/pingward/internal/db"

// PingWindowQueries lets the query plan tests explain the real SQL: the window
// over all pings, then the one over finished runs.
func PingWindowQueries(dialect db.Dialect, checkCount int) []string {
	return []string{
		pingWindowQuery(dialect, checkCount, allPings),
		pingWindowQuery(dialect, checkCount, finishedPings),
	}
}
