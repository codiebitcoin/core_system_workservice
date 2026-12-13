package workflow

import (
	"fmt"
	"slices"
)

// DeleteEndedRunRecords applies a reviewed selection without interrupting active runs.
func (r *RunLog) DeleteEndedRunRecords(ids []int64) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	selected := make(map[int64]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	for _, run := range r.ring {
		if !IsTerminalRunStatus(run.Status) {
			delete(selected, run.Run)
		}
	}
	if len(selected) != len(ids) {
		return 0, fmt.Errorf("运行状态已变化，请刷新清理预览")
	}
	if r.opts.Store != nil {
		store, ok := r.opts.Store.(interface {
			DeleteEndedRuns([]int64) ([]int64, error)
		})
		if !ok {
			return 0, fmt.Errorf("运行存储不支持空间清理")
		}
		removed, err := store.DeleteEndedRuns(ids)
		if err != nil {
			return 0, err
		}
		clear(selected)
		for _, id := range removed {
			selected[id] = true
		}
	}
	r.ring = slices.DeleteFunc(r.ring, func(run RunRecord) bool { return selected[run.Run] })
	return len(selected), nil
}
