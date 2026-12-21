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
