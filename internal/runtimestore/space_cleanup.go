package runtimestore

import (
	"slices"
	"strings"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/sqlcompat"
)

// DeleteEndedRuns removes selected terminal run records in one transaction.
func (s *SQLiteStore) DeleteEndedRuns(ids []int64) ([]int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var removed []int64
	for batch := range slices.Chunk(ids, 256) {
		args := make([]any, len(batch))
		for i, id := range batch {
			args[i] = id
		}
		keys := "run IN (" + strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",") + ")"
		where := keys + " AND status IN (" + TerminalStatusSQLList() + ")"
		query := "SELECT run FROM rt_run_records WHERE " + where
		if s.backend == sqlcompat.MariaDB {
			query += " FOR UPDATE"
		}
		rows, err := tx.Query(query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			removed = append(removed, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if _, err := tx.Exec("INSERT OR IGNORE INTO rt_removed_runs (run) SELECT run FROM rt_run_records WHERE "+where, args...); err != nil {
			return nil, err
		}
		if _, err := tx.Exec("DELETE FROM rt_run_records WHERE "+where, args...); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return removed, nil
}

func (m *MemoryStore) DeleteEndedRuns(ids []int64) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	selected := make(map[int64]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	if m.removedRuns == nil {
		m.removedRuns = make(map[int64]bool)
	}
	var removed []int64
	m.runs = slices.DeleteFunc(m.runs, func(row RunRow) bool {
		if selected[row.Run] && IsTerminalRunStatus(row.Status) {
			removed = append(removed, row.Run)
			m.removedRuns[row.Run] = true
			return true
		}
		return false
	})
	return removed, nil
}

// RunHighWater preserves the sequence after deleted runs leave no live rows.
func (s *SQLiteStore) RunHighWater() (int64, error) {
	var id int64
	err := s.db.QueryRow("SELECT COALESCE(MAX(run), 0) FROM rt_removed_runs").Scan(&id)
	return id, err
}

func (m *MemoryStore) RunHighWater() (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var high int64
	for id := range m.removedRuns {
		high = max(high, id)
	}
	return high, nil
}
