package sqlcompat

import (
	"testing"
	"time"
)

func TestQueryRowCanBeScannedAfterQueryReturns(t *testing.T) {
	db, err := Open(SQLite, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	row := db.QueryRow("SELECT 42")
	time.Sleep(time.Millisecond)
	var value int
	if err := row.Scan(&value); err != nil || value != 42 {
		t.Fatalf("query returned %d, %v", value, err)
	}
}
