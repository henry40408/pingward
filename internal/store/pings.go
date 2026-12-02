package store

import (
	"context"
	"time"

	"github.com/henry40408/pingward/internal/db"
	"github.com/henry40408/pingward/internal/models"
)

type NewPing struct {
	CheckID  int64
	Kind     models.PingKind
	ExitCode *int64
	Body     string
	SourceIP *string
}

func (s *Store) InsertPing(ctx context.Context, ping NewPing, now time.Time) error {
	_, err := s.DB.ExecContext(ctx,
		"INSERT INTO pings (check_id, kind, exit_code, body, source_ip, created_at) VALUES ($1,$2,$3,$4,$5,$6)",
		ping.CheckID, string(ping.Kind), ping.ExitCode, ping.Body, ping.SourceIP, timeText(now))
	return err
}

func (s *Store) ListRecentPings(ctx context.Context, checkID, limit int64) ([]models.Ping, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT * FROM pings WHERE check_id = $1 ORDER BY id DESC LIMIT $2", checkID, limit)
	if err != nil {
		return nil, err
	}
	return readRows(rows, decodePing)
}

// ListRecentPingSummaries returns the newest limit pings without their body.
func (s *Store) ListRecentPingSummaries(ctx context.Context, checkID, limit int64) ([]models.PingSummary, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT id, check_id, kind, created_at FROM pings "+
			"WHERE check_id = $1 ORDER BY id DESC LIMIT $2", checkID, limit)
	if err != nil {
		return nil, err
	}
	return readRows(rows, decodePingSummary)
}

// ListRecentPingSummariesForChecks is the batched ListRecentPingSummaries: the
// dashboard's hot query, hence no body. Checks with no pings are absent.
func (s *Store) ListRecentPingSummariesForChecks(ctx context.Context, checkIDs []int64, perCheckLimit int64) (map[int64][]models.PingSummary, error) {
	byCheck := map[int64][]models.PingSummary{}
	if len(checkIDs) == 0 {
		return byCheck, nil
	}
	args := append(int64Args(checkIDs), perCheckLimit)
	window := pingWindowQuery(s.DB.Dialect(), len(checkIDs), allPings)
	rows, err := s.DB.QueryContext(ctx, window+" ORDER BY p.check_id, p.id DESC", args...)
	if err != nil {
		return nil, err
	}
	summaries, err := readRows(rows, decodePingSummary)
	if err != nil {
		return nil, err
	}
	for _, summary := range summaries {
		byCheck[summary.CheckID] = append(byCheck[summary.CheckID], summary)
	}
	return byCheck, nil
}

// ListRunTalliesForChecks tallies each check's newest perCheckLimit finished
// runs. Checks with none are absent.
func (s *Store) ListRunTalliesForChecks(ctx context.Context, checkIDs []int64, perCheckLimit int64) (map[int64]models.RunTally, error) {
	byCheck := map[int64]models.RunTally{}
	if len(checkIDs) == 0 {
		return byCheck, nil
	}
	args := append(int64Args(checkIDs), perCheckLimit)
	window := pingWindowQuery(s.DB.Dialect(), len(checkIDs), finishedPings)
	rows, err := s.DB.QueryContext(ctx,
		"SELECT check_id, COUNT(*) AS finished, COUNT(CASE WHEN kind = 'success' THEN 1 END) AS succeeded "+
			"FROM ("+window+") w GROUP BY check_id", args...)
	if err != nil {
		return nil, err
	}
	_, err = readRows(rows, func(r *row) (struct{}, error) {
		byCheck[r.int64("check_id")] = models.RunTally{Succeeded: r.int64("succeeded"), Finished: r.int64("finished")}
		return struct{}{}, r.err
	})
	if err != nil {
		return nil, err
	}
	return byCheck, nil
}

// pingScope says which pings a window counts.
type pingScope bool

const (
	allPings      pingScope = false
	finishedPings pingScope = true
)

// condition is the WHERE clause tail that narrows kindColumn to the scope.
func (s pingScope) condition(kindColumn string) string {
	if s == allPings {
		return ""
	}
	return "AND " + kindColumn + " IN ('success', 'fail') "
}

// postgresLimit is the LATERAL limit. Postgres often estimates fewer finished
// runs per check than the window holds, and then collects the whole history
// through a bitmap scan and sorts it. It cannot see a limit behind a subquery,
// so it assumes it will stop early and walks the index. Over all pings the plain
// limit already does, and hiding it only inflates the plan's estimated cost.
func (s pingScope) postgresLimit(placeholder string) string {
	if s == allPings {
		return placeholder
	}
	return "(SELECT " + placeholder + "::bigint)"
}

// pingWindowQuery selects the newest pings in scope of each check, unordered. It
// takes the check IDs as $1..$checkCount, then the per-check limit. Each check
// is read off idx_pings_check_id from its newest ping back to the limit'th one
// in scope, so older history costs nothing (a window function ranks every row
// first); a check with fewer in scope is read whole. The dialects differ because
// SQLite has no LATERAL, and Postgres can plan the SQLite join with its subquery
// as a join filter, run once per ping.
func pingWindowQuery(dialect db.Dialect, checkCount int, scope pingScope) string {
	ids := placeholders(checkCount, 1)
	limit := placeholders(1, checkCount+1)
	if dialect == db.Postgres {
		// A range, not check_id = c.id: with an equality Postgres drops check_id
		// from the sort order and may walk the primary key backwards, reading
		// every other check's rows to find a quiet check's own.
		return "SELECT p.id, p.check_id, p.kind, p.created_at FROM checks c CROSS JOIN LATERAL ( " +
			"SELECT id, check_id, kind, created_at FROM pings WHERE check_id >= c.id AND check_id <= c.id " +
			scope.condition("kind") +
			"ORDER BY check_id DESC, id DESC LIMIT " + scope.postgresLimit(limit) + ") p " +
			"WHERE c.id IN (" + ids + ")"
	}
	// The subquery is the newest ID that falls outside the window. CROSS JOIN
	// keeps SQLite from reordering the join and scanning pings.
	return "SELECT p.id, p.check_id, p.kind, p.created_at FROM checks c CROSS JOIN pings p " +
		"ON p.check_id = c.id AND p.id > COALESCE(( " +
		"SELECT q.id FROM pings q WHERE q.check_id = c.id " + scope.condition("q.kind") +
		"ORDER BY q.id DESC LIMIT 1 OFFSET " + limit + "), 0) " + scope.condition("p.kind") +
		"WHERE c.id IN (" + ids + ")"
}

// DeletePingsBefore: created_at is RFC 3339 UTC text, so the lexicographic <
// is chronological.
func (s *Store) DeletePingsBefore(ctx context.Context, cutoff string) (int64, error) {
	return s.deleteCount(ctx, "DELETE FROM pings WHERE created_at < $1", cutoff)
}
