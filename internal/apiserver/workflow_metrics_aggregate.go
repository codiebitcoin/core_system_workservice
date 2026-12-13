package apiserver

import (
	"slices"
	"sort"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

// Fields shared by a workflow, a calendar-day bucket, and the entire window.
type workflowMetricStats struct {
	Runs              int      `json:"runs"`
	CompletedRuns     int      `json:"completeRuns"`
	WaitingRuns       int      `json:"waitingRuns"`
	ActiveRuns        int      `json:"activeRuns"`
	DurationSamples   int      `json:"durationSamples"`
	DurationMS        int64    `json:"durationMs,omitempty"`
	AvgDurationMS     *float64 `json:"avgDurationMs"`
	P50DurationMS     *int64   `json:"p50DurationMs"`
	P95DurationMS     *int64   `json:"p95DurationMs"`
	PromptTokens      int64    `json:"promptTokens"`
	CompletionTokens  int64    `json:"completionTokens"`
	TotalTokens       int64    `json:"totalTokens"`
	P50Tokens         int64    `json:"p50Tokens,omitempty"`
	P95Tokens         int64    `json:"p95Tokens,omitempty"`
	AvgTokens         *float64 `json:"avgTokens"`
	EligibleCalls     int      `json:"eligibleCalls"`
	RecordedCalls     int      `json:"recordedCalls"`
	Coverage          *float64 `json:"coverage"`
	ObservedUsageRuns int      `json:"observedUsageRuns"`
	CompleteUsageRuns int      `json:"completeUsageRuns"`
	UnknownUsageRuns  int      `json:"unknownUsageRuns"`
	LimitedUsageRuns  int      `json:"limitedUsageRuns"`
	CoverageStatus    string   `json:"coverageStatus"`
	ContextBytes      int      `json:"contextBytes,omitempty"`
	LowShare          float64  `json:"lowShare,omitempty"`
	ReuseRate         float64  `json:"reuseRate,omitempty"`
	Missing           int      `json:"missing,omitempty"`
}

type workflowMetricsDay struct {
	Day string `json:"day"`
	workflowMetricStats
}

type workflowMetricsRow struct {
	Workflow string `json:"workflow"`
	Scope    string `json:"scope"`
	workflowMetricStats
	Days     []workflowMetricsDay     `json:"days,omitempty"`
	Gaps     []string                 `json:"gaps,omitempty"`
	Business *workflowBusinessMetrics `json:"business,omitempty"`
}

type workflowMetricRun struct {
	Run              int64  `json:"run"`
	Workflow         string `json:"workflow"`
	Scope            string `json:"scope"`
	Title            string `json:"title,omitempty"`
	Status           string `json:"status"`
	Phase            string `json:"phase,omitempty"`
	SuspendWhy       string `json:"suspendWhy,omitempty"`
	StartedAt        string `json:"startedAt,omitempty"`
	EndedAt          string `json:"endedAt,omitempty"`
	ElapsedMS        *int64 `json:"elapsedMs"`
	LongestPhase     string `json:"longestPhase,omitempty"`
	LongestPhaseMS   int64  `json:"longestPhaseMs,omitempty"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	TotalTokens      int64  `json:"totalTokens"`
	EligibleCalls    int    `json:"eligibleCalls"`
	RecordedCalls    int    `json:"recordedCalls"`
	UsageStatus      string `json:"usageStatus"`
}

func buildWorkflowMetricRun(r workflow.RunRecord, m workflow.RunMetrics) workflowMetricRun {
	out := workflowMetricRun{
		Run: r.Run, Workflow: r.Workflow, Scope: metricRunScope(r), Title: r.Title,
		Status: r.Status, Phase: r.Phase, SuspendWhy: r.SuspendWhy,
		StartedAt: m.Duration.StartedAt, EndedAt: m.Duration.EndedAt, ElapsedMS: m.Duration.ElapsedMS,
		PromptTokens: m.Tokens.PromptTokens, CompletionTokens: m.Tokens.CompletionTokens, TotalTokens: m.Tokens.TotalTokens,
		EligibleCalls: m.Tokens.Calls + m.Tokens.MissingCalls, RecordedCalls: m.Tokens.Calls,
		UsageStatus: metricUsageStatus(r, m.Tokens),
	}
	for _, phase := range m.Duration.Phases {
		if phase.ElapsedMS > out.LongestPhaseMS {
			out.LongestPhase, out.LongestPhaseMS = phase.Phase, phase.ElapsedMS
		}
	}
	return out
}

func metricUsageStatus(r workflow.RunRecord, usage workflow.TokenMetrics) string {
	switch {
	case usage.RetentionLimited:
		return "limited"
	case usage.Calls > 0 && usage.MissingCalls == 0:
		return "complete"
	case usage.Calls > 0:
		return "partial"
	case !workflow.IsTerminalRunStatus(r.Status):
		return "pending"
	default:
		return "missing"
	}
}

type workflowMetricAccumulator struct {
	workflowMetricStats
	tokens, durations []int64
	lowSum, reuseSum  float64
	lowN, reuseN      int
	tokenSum          int64
}

func (a *workflowMetricAccumulator) observe(r workflow.RunRecord, m workflow.RunMetrics) {
	a.Runs++
	complete := workflow.IsTerminalRunStatus(r.Status)
	if complete {
		a.CompletedRuns++
		if m.Duration.ElapsedMS != nil {
			a.durations = append(a.durations, *m.Duration.ElapsedMS)
			a.DurationMS += *m.Duration.ElapsedMS
		}
	} else {
		a.ActiveRuns++
		if r.Status == workflow.RunSuspended || r.Status == workflow.RunTriggered {
			a.WaitingRuns++
		}
	}
	usage := m.Tokens
	a.PromptTokens += usage.PromptTokens
	a.CompletionTokens += usage.CompletionTokens
	a.TotalTokens += usage.TotalTokens
	a.RecordedCalls += usage.Calls
	a.EligibleCalls += usage.Calls + usage.MissingCalls
	if usage.Calls+usage.MissingCalls > 0 {
		a.ObservedUsageRuns++
	} else {
		a.UnknownUsageRuns++
	}
	if usage.RetentionLimited {
		a.LimitedUsageRuns++
	}
	if usage.Calls == 0 {
		a.Missing++
	}
	if usage.Calls > 0 && usage.MissingCalls == 0 && !usage.RetentionLimited {
		a.CompleteUsageRuns++
		if complete {
			a.tokens = append(a.tokens, usage.TotalTokens)
			a.tokenSum += usage.TotalTokens
		}
	}
	a.ContextBytes += m.Context.TotalBytes
	if m.Relevance.Injected > 0 {
		a.lowSum += m.Relevance.LowShare
		a.lowN++
	}
	if m.Relevance.RefsInjected > 0 {
		a.reuseSum += m.Relevance.ReuseRate
		a.reuseN++
	}
}

func (a *workflowMetricAccumulator) result() workflowMetricStats {
	s := a.workflowMetricStats
	s.DurationSamples = len(a.durations)
	if s.DurationSamples > 0 {
		sort.Slice(a.durations, func(i, j int) bool { return a.durations[i] < a.durations[j] })
		s.P50DurationMS = new(nearestRank(a.durations, 50))
		s.P95DurationMS = new(nearestRank(a.durations, 95))
		s.AvgDurationMS = new(roundFloat(float64(s.DurationMS) / float64(s.DurationSamples)))
	}
	if n := len(a.tokens); n > 0 {
		sort.Slice(a.tokens, func(i, j int) bool { return a.tokens[i] < a.tokens[j] })
		s.P50Tokens, s.P95Tokens = nearestRank(a.tokens, 50), nearestRank(a.tokens, 95)
		s.AvgTokens = new(roundFloat(float64(a.tokenSum) / float64(n)))
	}
	if s.EligibleCalls > 0 {
		s.Coverage = new(roundFloat(float64(s.RecordedCalls) / float64(s.EligibleCalls)))
	}
	s.CoverageStatus = "missing"
	if s.RecordedCalls > 0 {
		s.CoverageStatus = "partial"
		if s.RecordedCalls == s.EligibleCalls && s.UnknownUsageRuns == 0 && s.LimitedUsageRuns == 0 {
			s.CoverageStatus = "complete"
		}
	}
	if a.lowN > 0 {
		s.LowShare = roundFloat(a.lowSum / float64(a.lowN))
	}
	if a.reuseN > 0 {
		s.ReuseRate = roundFloat(a.reuseSum / float64(a.reuseN))
	}
	return s
}

func nearestRank(sorted []int64, percent int) int64 {
	return sorted[(len(sorted)*percent+99)/100-1]
}

func aggregateWorkflowMetricRows(runs []workflow.RunRecord, location *time.Location, now time.Time) ([]workflowMetricsRow, workflowMetricStats) {
	type key struct{ scope, name string }
	type bucket struct {
		total    workflowMetricAccumulator
		days     map[string]*workflowMetricAccumulator
		gaps     []string
		business *businessAccum
	}
	var summary workflowMetricAccumulator
	buckets := map[key]*bucket{}
	for _, r := range runs {
		k := key{metricRunScope(r), r.Workflow}
		b := buckets[k]
		if b == nil {
			b = &bucket{days: map[string]*workflowMetricAccumulator{}, business: newBusinessAccum()}
			buckets[k] = b
		}
		start, _ := workflow.EffectiveStartedAt(r)
		day := start.In(location).Format(metricDate)
		d := b.days[day]
		if d == nil {
			d = new(workflowMetricAccumulator)
			b.days[day] = d
		}
		m := workflow.BuildRunMetrics(r, now)
		summary.observe(r, m)
		b.total.observe(r, m)
		d.observe(r, m)
		b.business.observeRun(r, m)
		for _, gap := range m.Gaps {
			if len(b.gaps) < 4 && !slices.Contains(b.gaps, gap) {
				b.gaps = append(b.gaps, gap)
			}
		}
	}
	out := make([]workflowMetricsRow, 0, len(buckets))
	for k, b := range buckets {
		days := make([]workflowMetricsDay, 0, len(b.days))
		for day, values := range b.days {
			days = append(days, workflowMetricsDay{Day: day, workflowMetricStats: values.result()})
		}
		sort.Slice(days, func(i, j int) bool { return days[i].Day < days[j].Day })
		out = append(out, workflowMetricsRow{
			Workflow: k.name, Scope: k.scope, workflowMetricStats: b.total.result(),
			Days: days, Gaps: b.gaps, Business: buildBusinessMetrics(b.business),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Workflow == out[j].Workflow {
			return out[i].Scope < out[j].Scope
		}
		return out[i].Workflow < out[j].Workflow
	})
	return out, summary.result()
}

func roundFloat(f float64) float64 {
	return float64(int(f*100+0.5)) / 100
}
