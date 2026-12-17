// nodepool.go —— R17 Workflow 节点池选执行者（concepts/pool.md + concepts/selector.md 的引擎消费面）。
//
// 形态：phases 富节点 {unit: agent, pool: pool/<name>, selector: selector/<name>}。
// Pool 说"从哪选"（成员 ref 清单），Selector 说"怎么选"（filter→strategy→fallback 纯规则）。
// 引擎不感知文档库：PoolAgentResolver 由装配层注入（nil=零翻转，既有 run.Agent 投影不变）；
// 解析结果落 run.Agent + history 轨迹行（"当时选了谁、为什么"可审计——selector.md 规则 7）。
//
// 池选与直挂 spec.agent 两轨并存：节点声明优先（选中覆盖 workflow 级 agent 锚），
// 池解析失败（对象缺席/成员空）=诚实空 agent + 轨迹缺口注记，不谎称已派单。
package workflow

import (
	"strings"

	"gopkg.in/yaml.v3"
)

// EdgePoolAgentSelect 池选执行者落 run 的轨迹行词（history on——解析成功/失败皆留痕）。
const EdgePoolAgentSelect = "pool-agent-select"

// PoolAgentResolver 池选执行者解析面（装配层注入；nil=能力缺席零翻转）。
// Select 返回 (agent 名, 选择理由)；ok=false=池/选择器缺席或候选空（调用方诚实留痕）。
type PoolAgentResolver interface {
	Select(pool, selector string) (agent, reason string, ok bool)
}

// PoolAgentFunc 函数适配器（装配层零样板）。
type PoolAgentFunc func(pool, selector string) (agent, reason string, ok bool)

// Select 实现 PoolAgentResolver。
func (f PoolAgentFunc) Select(pool, selector string) (agent, reason string, ok bool) {
	return f(pool, selector)
}

// nodePoolAt 查节点在指定相位是否声明 pool（R17 窄口：仅 unit=agent 节点消费池选）。
func nodePoolAt(nodes []NodeView, phase string) (NodeView, bool) {
	for _, n := range nodes {
		if n.Phase == phase && n.Unit == "agent" && strings.TrimSpace(n.Pool) != "" {
			return n, true
		}
	}
	return NodeView{}, false
}

// poolOfDecl 解析 Pool 文档的最小声明面（宽松投影：字段缺席=零值——诚实缺席不报错）。
// 与 scheme.yaml kind: Pool 注册形态同源：spec.type/members[{ref,weight,labels}]/status.members[{healthy}]。
type poolOfDecl struct {
	Spec struct {
		Type    string `yaml:"type"`
		Members []struct {
			Ref    string         `yaml:"ref"`
			Weight int            `yaml:"weight"`
			Labels map[string]any `yaml:"labels"`
		} `yaml:"members"`
	} `yaml:"spec"`
	Status struct {
		Members []struct {
			Ref     string `yaml:"ref"`
			Healthy *bool  `yaml:"healthy"`
		} `yaml:"members"`
	} `yaml:"status"`
}

// selectorOfDecl 解析 Selector 文档的最小声明面（filter.matchLabels / strategy）。
type selectorOfDecl struct {
	Spec struct {
		Target   string         `yaml:"target"`
		Filter   map[string]any `yaml:"filter"`
		Strategy string         `yaml:"strategy"`
	} `yaml:"spec"`
}

// PoolCandidate 池成员投影（装配层读 Pool 文档→候选；engine 侧纯函数不读文件）。
type PoolCandidate struct {
	Ref     string
	Weight  int
	Healthy bool
	Labels  map[string]any
}

// SelectPoolMember 纯函数选型（filter→strategy→fallback；selector.md 三段式）：
//   - filter：healthyOnly（缺省 true）+ matchLabels（子集匹配；selector 未声明=全放行）；
//   - strategy：roundRobin（缺省）/leastBusy（在途小者优先——无观测数据退 roundRobin）/fixed（首成员）；
//   - fallback：候选空=选中失败（ok=false），由调用方走 Pool.spec.fallback 语义。
//
// roundRobin 游标由调用方提供（round 参数；同 round 同结果=可离线重放，selector.md 规则 1）。
func SelectPoolMember(cands []PoolCandidate, selectorYAML []byte, round int) (ref, reason string, ok bool) {
	var sel selectorOfDecl
	if len(selectorYAML) > 0 {
		_ = yaml.Unmarshal(selectorYAML, &sel) // 解析失败=空规则（全放行）——诚实退化，错误由 Lint 面报
	}
	healthyOnly := true
	match := map[string]any{}
	if sel.Spec.Filter != nil {
		if v, exists := sel.Spec.Filter["healthyOnly"]; exists {
			if b, isBool := v.(bool); isBool {
				healthyOnly = b
			}
		}
		if v, exists := sel.Spec.Filter["matchLabels"]; exists {
			if m, isMap := v.(map[string]any); isMap {
				match = m
			}
		}
	}
	eligible := make([]PoolCandidate, 0, len(cands))
	for _, c := range cands {
		if strings.TrimSpace(c.Ref) == "" {
			continue
		}
		if healthyOnly && !c.Healthy {
			continue
		}
		if !labelsMatch(c.Labels, match) {
			continue
		}
		eligible = append(eligible, c)
	}
	if len(eligible) == 0 {
		return "", "filter:0 候选（健康/标签裁剪后为空）", false
	}
	strategy := strings.TrimSpace(sel.Spec.Strategy)
	if strategy == "" {
		strategy = "roundRobin"
	}
	switch strategy {
	case "fixed":
		return eligible[0].Ref, "strategy:fixed（首成员）", true
	case "leastBusy":
		// 无在途观测数据时退 roundRobin（Pool.status.inflight 由装配层注入 Weight 之外的观测面，
		// v1 未接线——诚实降级并把理由写进轨迹，不假装真的按负载选）。
	}
	total := 0
	for _, c := range eligible {
		w := c.Weight
		if w <= 0 {
			w = 1
		}
		total += w
	}
	if total <= 0 {
		return eligible[0].Ref, "strategy:roundRobin（无权重）", true
	}
	target := ((round % total) + total) % total
	acc := 0
	for _, c := range eligible {
		w := c.Weight
		if w <= 0 {
			w = 1
		}
		acc += w
		if target < acc {
			return c.Ref, "strategy:" + strategy + "（权重轮转 " + strings.TrimSpace(c.Ref) + "）", true
		}
	}
	return eligible[len(eligible)-1].Ref, "strategy:" + strategy + "（末成员兜底）", true
}

// labelsMatch 子集匹配：selector.matchLabels 的每个键须在成员 labels 同值；空条件=全放行。
func labelsMatch(labels, match map[string]any) bool {
	for k, want := range match {
		got, exists := labels[k]
		if !exists || got != want {
			return false
		}
	}
	return true
}

// DecodePoolCandidates Pool 文档原文 → 候选清单（健康位取 status.members.healthy；
// 无 status 行=健康缺省 true——声明对象刚登记未被观测时的诚实起点）。
func DecodePoolCandidates(poolYAML []byte) []PoolCandidate {
	var p poolOfDecl
	if err := yaml.Unmarshal(poolYAML, &p); err != nil {
		return nil
	}
	health := make(map[string]bool, len(p.Status.Members))
	for _, m := range p.Status.Members {
		h := true
		if m.Healthy != nil {
			h = *m.Healthy
		}
		health[strings.TrimSpace(m.Ref)] = h
	}
	out := make([]PoolCandidate, 0, len(p.Spec.Members))
	for _, m := range p.Spec.Members {
		ref := strings.TrimSpace(m.Ref)
		if ref == "" {
			continue
		}
		h, seen := health[ref]
		if !seen {
			h = true
		}
		out = append(out, PoolCandidate{Ref: ref, Weight: m.Weight, Healthy: h, Labels: m.Labels})
	}
	return out
}
