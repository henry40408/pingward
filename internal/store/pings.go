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
	rows, err := s.DB.QueryContext(ctx, recentPingSummariesQuery(s.DB.Dialect(), len(checkIDs)), args...)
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

// recentPingSummariesQuery takes the check IDs as $1..$checkCount, then the
// per-check limit. Each check reads only its own newest rows off
// idx_pings_check_id, so the cost does not grow with the retained history (a
// window function ranks every row first). The dialects differ because SQLite has
// no LATERAL, and Postgres can plan the SQLite join with its subquery as a join
// filter, run once per ping.
func recentPingSummariesQuery(dialect db.Dialect, checkCount int) string {
	ids := placeholders(checkCount, 1)
	limit := placeholders(1, checkCount+1)
	if dialect == db.Postgres {
		// A range, not check_id = c.id: with an equality Postgres drops check_id
		// from the sort order and may walk the primary key backwards, reading
		// every other check's rows to find a quiet check's own.
		return "SELECT p.id, p.check_id, p.kind, p.created_at FROM checks c CROSS JOIN LATERAL ( " +
			"SELECT id, check_id, kind, created_at FROM pings WHERE check_id >= c.id AND check_id <= c.id " +
			"ORDER BY check_id DESC, id DESC LIMIT " + limit + ") p " +
			"WHERE c.id IN (" + ids + ") ORDER BY p.check_id, p.id DESC"
	}
	// The subquery is the newest ID that falls outside the window. CROSS JOIN
	// keeps SQLite from reordering the join and scanning pings.
	return "SELECT p.id, p.check_id, p.kind, p.created_at FROM checks c CROSS JOIN pings p " +
		"ON p.check_id = c.id AND p.id > COALESCE(( " +
		"SELECT q.id FROM pings q WHERE q.check_id = c.id ORDER BY q.id DESC LIMIT 1 OFFSET " + limit + "), 0) " +
		"WHERE c.id IN (" + ids + ") ORDER BY p.check_id, p.id DESC"
}

// DeletePingsBefore: created_at is RFC 3339 UTC text, so the lexicographic <
// is chronological.
func (s *Store) DeletePingsBefore(ctx context.Context, cutoff string) (int64, error) {
	return s.deleteCount(ctx, "DELETE FROM pings WHERE created_at < $1", cutoff)
}
