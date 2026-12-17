package sessionpolicy

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/contextidx"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
)

// The partition deliberately excludes the runtime, model and workflow.
func (e Effective) Partition(scope, work, repo string) string {
	if scope == "" || work == "" || repo == "" || e.MemoryRef == "" {
		return ""
	}
	return fmt.Sprintf("memory/%x", sha256.Sum256([]byte(strings.Join([]string{scope, work, repo, e.MemoryRef}, "\x00"))))
}

type Usage struct {
	Reference string   `json:"ref,omitempty"`
	History   int      `json:"history"`
	Lessons   int      `json:"lessons"`
	Cache     string   `json:"cache,omitempty"`
	Sources   []string `json:"sources,omitempty"`
	Chars     int      `json:"chars"`
	Warning   string   `json:"warning,omitempty"`
}
type Ledger interface {
	MemoryRows(context.Context, string, int) ([]repository.SessionWriteback, error)
}

// History is already filtered for the authenticated session. Cache results are
// candidates only. Never inject the global pack or cached private memories.
func (e Effective) Recall(ctx context.Context, src Reader, ix *contextidx.Index, partition, query, history string, allowed []string, now time.Time) (string, Usage) {
	m := e.Memory
	u := Usage{Reference: e.MemoryRef}
	if !m.Enabled {
		return "", u
	}
	var b strings.Builder
	add := func(text string) bool {
		if text == "" || u.Chars >= m.MaxChars {
			return false
		}
		chars := []rune(text + "\n")
		if len(chars) > m.MaxChars-u.Chars {
			chars = chars[:m.MaxChars-u.Chars]
		}
		b.WriteString(string(chars))
		u.Chars += len(chars)
		return true
	}
	if m.Uses("history") && m.HistoryTurns > 0 && add(history) {
		u.History = len([]rune(history))
		if u.History > u.Chars {
			u.History = u.Chars
		}
	}
	cutoff := now.Add(-time.Duration(m.TTLMinutes) * time.Minute)
	if m.Uses("session_writeback") && partition != "" && m.MaxLessons > 0 {
		if store, ok := src.(Ledger); ok {
			rows, err := store.MemoryRows(ctx, partition, m.MaxLessons)
			if err != nil {
				u.Warning = "经验记录暂不可用"
			}
			seen := map[string]bool{}
			for _, r := range rows {
				at, err := time.Parse(time.RFC3339Nano, r.At)
				if err != nil || at.Before(cutoff) || r.Resource != partition {
					continue
				}
				for _, lesson := range r.Lessons {
					if !seen[lesson] && u.Lessons < m.MaxLessons && add(lesson) {
						u.Lessons++
						seen[lesson] = true
					}
				}
			}
		} else {
			u.Warning = "未配置经验存储"
		}
	}
	if m.Uses("CtxCache") {
		u.Cache = "unavailable"
		if ix != nil {
			k := 8
			if m.Full() {
				if m.MaxDocs > 0 {
					k = m.MaxDocs
				}
				if k > 50 {
					k = 50
				}
			}
			pack := contextidx.Assemble(ix, contextidx.DeriveTags(query), nil, nil, k)
			u.Cache = pack.CacheWhy
			if pack.GeneratedAt.Before(cutoff) {
				u.Cache = "expired"
			} else {
				// basic：白名单简介（既有口径零翻转）。
				// full：Relevance Score(0–100) ≥ minRelevance 门槛 + 白名单内 TopK；
				// 另随包装配规则锚与 docType 概念锚（全系统检索面，不占白名单）。
				for _, c := range pack.Chunks {
					ref := c.Kind + "/" + c.Scope + "/" + c.Name
					if m.Full() && m.MinRelevance > 0 && c.Score < float64(m.MinRelevance) {
						continue
					}
					if slices.Contains(allowed, ref) && add(ref+" "+c.Brief) {
						u.Sources = append(u.Sources, ref)
					}
				}
				if m.Full() {
					// 概念/规则锚为稀疏检索面：随包装配，不占白名单（docType 概念 + rule/ 族）。
					anchors := []contextidx.ChunkRef(nil)
					if m.InjectConcepts {
						anchors = append(anchors, pack.Concepts...)
					}
					if m.InjectRules {
						anchors = append(anchors, pack.Rules...)
					}
					for _, c := range anchors {
						ref := c.Kind + "/" + c.Scope + "/" + c.Name
						if add(ref + " " + c.Brief) {
							u.Sources = append(u.Sources, ref)
						}
					}
				}
			}
		}
	}
	return b.String(), u
}
