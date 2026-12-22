package timersched

import "testing"

func TestDisabledWorkflowCannotSchedule(t *testing.T) {
	for _, tc := range []struct {
		enabled string
		want    bool
	}{{"enabled: false,", false}, {"enabled: true,", true}, {"", true}} {
		_, ok := ParseTimerDecl([]byte("spec: {" + tc.enabled + " triggers: {timer: {enabled: true, interval: 2m}}}"))
		if ok != tc.want {
			t.Fatalf("spec %s scheduled=%v", tc.enabled, ok)
		}
	}
}
