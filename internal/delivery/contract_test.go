package delivery

import (
	"strings"
	"testing"
)

func TestDeliveryAcceptanceScope(t *testing.T) {
	u := Unit{Name: "checkout", Repo: "app/core", WritePaths: []string{"internal/pay/"}, AcceptanceRefs: []string{"pay"}}
	c := Criterion{Owner: u.Name, Level: "integration", Evidence: []string{"settle"}, Participants: []string{"backend", "ledger"}}
	cfg := Config{Units: []Unit{u}, Acceptance: map[string]Criterion{"pay": c}}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	a := Assignment{Digest: "snapshot", Unit: u, Acceptance: cfg.Acceptance}
	for _, path := range []string{"internal/payments/a", "internal/pay/../account/a", "internal/pay/.git/config", "/internal/pay/a"} {
		if a.ValidateWriteSet(&WriteSet{Repo: u.Repo, InputDigest: a.Digest, Paths: []string{path}}) == nil {
			t.Fatal(path)
		}
	}
	if err := a.ValidateWriteSet(&WriteSet{Repo: u.Repo, InputDigest: a.Digest, Paths: []string{"internal/pay/a"}}); err != nil {
		t.Fatal(err)
	}
	p := Proof{Criterion: "pay", Owner: u.Name, Level: "integration", Checks: []string{"settle"}, Receipts: []ParticipantReceipt{{Participant: "backend", Ref: "request/7", SHA256: strings.Repeat("a", 64), Correlation: "txn-7"}, {Participant: "ledger", Ref: "ledger/21", SHA256: strings.Repeat("b", 64), Correlation: "txn-7"}}}
	passed := map[string]bool{"settle": true}
	if err := a.Verify([]Proof{p}, passed); err != nil {
		t.Fatal(err)
	}
	p.Receipts[1].Correlation = "txn-8"
	if a.Verify([]Proof{p}, passed) == nil {
		t.Fatal("mixed transactions")
	}
	p.Receipts = p.Receipts[:1]
	if a.Verify([]Proof{p}, passed) == nil {
		t.Fatal("one participant accepted")
	}
	p.Level = "unit"
	if a.Verify([]Proof{p}, passed) == nil {
		t.Fatal("wrong layer")
	}
	c.Owner = "someone-else"
	cfg.Acceptance["pay"] = c
	if cfg.Validate() == nil {
		t.Fatal("cross-unit ownership")
	}
}
