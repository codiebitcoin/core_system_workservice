package apiserver

import (
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/draft"
)

// Legacy clients omit the revision. A new editor supplies an empty string
// only when the initial GET found no draft.
func saveDesignDraft(store DraftStaging, d *draft.Draft, revision *string) error {
	if revision == nil {
		return store.Put(d)
	}
	writer, ok := store.(interface {
		PutAt(*draft.Draft, time.Time) error
	})
	if !ok {
		return draft.ErrNoStore
	}
	var expected time.Time
	if *revision != "" {
		var err error
		expected, err = time.Parse(time.RFC3339Nano, *revision)
		if err != nil || expected.IsZero() {
			return draft.ErrInvalid
		}
	}
	return writer.PutAt(d, expected)
}
