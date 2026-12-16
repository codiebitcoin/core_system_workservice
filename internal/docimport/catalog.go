package docimport

import (
	"context"
	"fmt"
	"strings"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
)

type catalogEntry struct {
	name  string
	title string
	facts sourceFacts
}

func (s *Service) catalog(ctx context.Context, scope, filename string, entries []catalogEntry, providerRefs []string) (*repository.Object, error) {
	var b strings.Builder
	b.WriteString("# 运行时资源与运维索引\n\n")
	b.WriteString("按来源文档整理的服务、运行环境和操作资料。Provider 为文档中发现的资源登记，连接信息和上游关系须经核验后接入执行流程。\n")
	categories := []struct{ kind, heading string }{
		{"inventory", "资产清单"},
		{"topology", "架构与拓扑"},
		{"service-guide", "环境与服务"},
		{"service-record", "独立服务与组件记录"},
		{"runbook", "运维手册"},
		{"delivery-guide", "项目交付"},
		{"access-and-configuration", "访问与配置"},
		{"diagram", "图稿"},
		{"image", "图片资料"},
		{"reference", "其他参考"},
	}
	facts := sourceFacts{Category: "catalog"}
	for _, category := range categories {
		var section strings.Builder
		for _, entry := range entries {
			if entry.facts.Category != category.kind {
				continue
			}
			fmt.Fprintf(&section, "- [%s](doc:%s)\n", escapeText(entry.title), entry.name)
			facts.Refs = append(facts.Refs, "Doc/"+scope+"/"+entry.name)
		}
		if section.Len() > 0 {
			fmt.Fprintf(&b, "\n## %s\n\n%s", category.heading, section.String())
		}
	}
	if len(providerRefs) > 0 {
		b.WriteString("\n## Provider 清单\n\n")
		for _, ref := range providerRefs {
			fmt.Fprintf(&b, "- [%s](provider:%s)\n", escapeText(ref), ref)
		}
		facts.Refs = append(facts.Refs, providerRefs...)
	}
	return s.object(ctx, scope, "运行时资源与运维索引", docID(filename, ".runtime-catalog"), b.String(), nil, facts)
}

// serviceDocuments preserves individual service entries as referenceable runtime documents.
func (s *Service) serviceDocuments(ctx context.Context, scope string, sources []inventorySource) ([]*repository.Object, []catalogEntry, error) {
	var objects []*repository.Object
	var catalog []catalogEntry
	known := make(map[string]bool)
	for _, source := range sources {
		for _, item := range source.records {
			if item.Kind != "service" && item.Kind != "component" {
				continue
			}
			// Without an explicit environment, retain the source boundary instead of
			// conflating same-name objects described in different inventories.
			environment := item.Environment
			if environment == "" {
				environment = source.document
			}
			id := docID(item.Kind, environment+"/"+item.Namespace+"/"+strings.ToLower(item.Name))
			if known[id] {
				continue
			}
			known[id] = true
			facts := sourceFacts{Category: "service-record", Records: []record{item},
				Refs: []string{"Doc/" + scope + "/" + source.document}}
			title := item.Name
			if item.Environment != "" {
				title += " · " + item.Environment
			}
			var body strings.Builder
			fmt.Fprintf(&body, "# %s\n\n", escapeText(title))
			fmt.Fprintf(&body, "来源 [运行时清单](doc:%s)，表 %d 第 %d 行。此记录描述导入时的服务信息。\n", source.document, item.Table, item.Row)
			if item.Namespace != "" {
				fmt.Fprintf(&body, "\n- 命名空间 %s\n", escapeText(item.Namespace))
			}
			if item.Endpoint != "" {
				fmt.Fprintf(&body, "\n- 入口 %s\n", code(item.Endpoint))
			}
			object, err := s.object(ctx, scope, title, id, body.String(), nil, facts)
			if err != nil {
				return nil, nil, err
			}
			objects = append(objects, object)
			catalog = append(catalog, catalogEntry{name: id, title: title, facts: facts})
		}
	}
	return objects, catalog, nil
}
