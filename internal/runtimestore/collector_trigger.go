package runtimestore

// CollectorTrigger reads only one event after eviction from the trigger ring.
// Duplicate IDs cannot establish ownership. SQL backends share this store.
func (s *SQLiteStore) CollectorTrigger(event string) (TriggerRow, bool, error) {
	var r TriggerRow
	err := s.db.QueryRow(`SELECT min(seq) FROM rt_trigger_records WHERE event_id=? HAVING count(*)=1`, event).Scan(&r.Seq)
	if err != nil {
		return TriggerRow{}, false, err
	}
	rows, err := s.ListTriggers(1, r.Seq-1)
	if err != nil || len(rows) != 1 || rows[0].Seq != r.Seq || rows[0].EventID != event {
		return TriggerRow{}, false, err
	}
	return rows[0], true, nil
}

// CollectorRun is an identity lookup, including prior accepted events with the
// same workflow and deduplication key. Never use a substring search here.
func (s *SQLiteStore) CollectorRun(event, workflow, key string) (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT COALESCE(MIN(run),0) FROM rt_run_records WHERE event_id=? OR (workflow=? AND dedup_key=?)`, event, workflow, key).Scan(&id)
	return id, err
}
func (m *MemoryStore) CollectorRun(event, workflow, key string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var first int64
	for _, v := range m.runs {
		if (v.EventID == event || (v.Workflow == workflow && v.DedupKey == key)) && (first == 0 || v.Run < first) {
			first = v.Run
		}
	}
	return first, nil
}
