// format.go —— 答案批 → 结构化文本（供 workflow 续行 / session 注入；纯函数）。
//
// 词形目标（人读+机读双可用）：
//
//	[decision:answer_to_pending_question] call=<callId>
//	1. <题面>（header）
//	   选项：A / B（多选）
//	   回答：A、B
//	   补充：自由文本
//	2. ...
//
// 规则：跳过的题（无 selected 且无 custom）显式标「未作答」——不编造默认选（session.md §9.2）；
// 选项 label 原样回显，description 仅当答案命中该 label 时附注（可追溯）。
package agentquestions

import (
	"fmt"
	"sort"
	"strings"
)

// AnswerLine 单题格式化结果（纯函数，node/Go 直测）。
type AnswerLine struct {
	ID      string
	Text    string
	Missing bool // 未作答（跳过=不产生答案，不冒充默认选）
}

// questionOf 按 id 找题（缺席=nil）。
func questionOf(qs []Question, id string) *Question {
	for i := range qs {
		if qs[i].ID == id {
			return &qs[i]
		}
	}
	return nil
}

// formatOne 单题 → AnswerLine（答案项缺席=Missing；空选+空补充=Missing）。
func formatOne(q *Question, a *AnswerItem) AnswerLine {
	if q == nil {
		return AnswerLine{ID: a.ID, Text: "", Missing: true}
	}
	head := strings.TrimSpace(q.Question)
	if q.Header != "" {
		head += "（" + strings.TrimSpace(q.Header) + "）"
	}
	if a == nil || (len(a.Selected) == 0 && strings.TrimSpace(a.Custom) == "") {
		return AnswerLine{ID: q.ID, Text: head + "\n   回答：（未作答——用户跳过，不得当默认选）", Missing: true}
	}
	var b strings.Builder
	b.WriteString(head)
	if len(q.Options) > 0 {
		labels := make([]string, 0, len(q.Options))
		for _, o := range q.Options {
			labels = append(labels, o.Label)
		}
		b.WriteString("\n   选项：" + strings.Join(labels, " / "))
		if q.MultiSelect {
			b.WriteString("（多选）")
		}
	}
	b.WriteString("\n   回答：" + strings.Join(a.Selected, "、"))
	if len(a.Selected) > 0 {
		var descs []string
		for _, sel := range a.Selected {
			for _, o := range q.Options {
				if o.Label == sel && o.Description != "" {
					descs = append(descs, sel+"="+o.Description)
				}
			}
		}
		if len(descs) > 0 {
			b.WriteString("（" + strings.Join(descs, "；") + "）")
		}
	}
	if c := strings.TrimSpace(a.Custom); c != "" {
		b.WriteString("\n   补充：" + c)
	}
	return AnswerLine{ID: q.ID, Text: b.String()}
}

// AnswerText 全部题按账内题序格式化（答案项按 id 对齐；answers 缺某题=该题 Missing）。
// 结果可直接注入续行 prompt（workflow agent 节点）或 session 消息。
func AnswerText(rec *Record, answers []AnswerItem) string {
	if rec == nil {
		return ""
	}
	byID := map[string]*AnswerItem{}
	for i := range answers {
		byID[answers[i].ID] = &answers[i]
	}
	lines := make([]AnswerLine, 0, len(rec.Questions))
	for i := range rec.Questions {
		q := &rec.Questions[i]
		lines = append(lines, formatOne(q, byID[q.ID]))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[decision:answer_to_pending_question] call=%s", rec.CallID)
	for i, line := range lines {
		fmt.Fprintf(&b, "\n%d. %s", i+1, line.Text)
	}
	return b.String()
}

// Validate 校验答案批：逐题唯一命名且 id 对得上账内题（错配/缺题=错误词形）。
// answers 空=错误（无答案不落账——零假答）。
func Validate(rec *Record, answers []AnswerItem) error {
	if rec == nil {
		return fmt.Errorf("询问不在账")
	}
	if len(answers) == 0 {
		return fmt.Errorf("答案为空——不落账")
	}
	seen := map[string]bool{}
	for _, a := range answers {
		id := strings.TrimSpace(a.ID)
		if id == "" || seen[id] {
			return fmt.Errorf("答案必须逐题唯一命名（id 非空且不重复）")
		}
		seen[id] = true
	}
	if len(seen) != len(rec.Questions) {
		return fmt.Errorf("答案题数与询问不一致（每题须答一次）")
	}
	for _, q := range rec.Questions {
		if !seen[q.ID] {
			return fmt.Errorf("答案缺题 %s", q.ID)
		}
	}
	for id := range seen {
		if questionOf(rec.Questions, id) == nil {
			return fmt.Errorf("答案题号与询问不匹配：%s", id)
		}
	}
	return nil
}

// SortByAsk 提问按 askAt 降序（展示序）。
func SortByAsk(recs []*Record) {
	sort.Slice(recs, func(i, j int) bool { return recs[i].AskAt > recs[j].AskAt })
}
