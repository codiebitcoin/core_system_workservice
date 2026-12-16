package docimport

import (
	"encoding/json"
	"fmt"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// credentialRecords splits explicit credential tables into independently referenceable secrets.
// The original sensitive document remains sealed for recovery and traceability.
func (c *converter) credentialRecords(root *html.Node) error {
	number := 0
	var visit func(*html.Node) error
	visit = func(node *html.Node) error {
		switch node.DataAtom {
		case atom.Head, atom.Script, atom.Style, atom.Template, atom.Object, atom.Svg:
			return nil
		case atom.Table:
			number++
			return c.captureCredentialTable(node, number)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(root)
}

func (c *converter) captureCredentialTable(table *html.Node, number int) error {
	var rows [][]string
	var collect func(*html.Node)
	collect = func(node *html.Node) {
		if node.DataAtom == atom.Tr {
			var cells []string
			for cell := node.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.DataAtom == atom.Td || cell.DataAtom == atom.Th {
					cells = append(cells, strings.TrimSpace(textOf(cell)))
				}
			}
			if len(cells) > 0 {
				rows = append(rows, cells)
			}
			return
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			collect(child)
		}
	}
	collect(table)
	if len(rows) < 2 {
		return nil
	}
	var sensitive []int
	for i, heading := range rows[0] {
		if credentialText.MatchString(heading) {
			sensitive = append(sensitive, i)
		}
	}
	for rowNumber, row := range rows[1:] {
		var fields []map[string]string
		for _, i := range sensitive {
			if i < len(row) && row[i] != "" && row[i] != "-" && row[i] != "—" {
				fields = append(fields, map[string]string{"field": rows[0][i], "value": row[i]})
			}
		}
		if len(fields) == 0 {
			continue
		}
		raw, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		if c.secrets == nil {
			return safeError("附件包含凭据，cored 须先启用加密 Secret 存储")
		}
		ref, err := c.secrets.Seal(c.scope, raw)
		if err != nil {
			return safeError("凭据写入失败，文档批次未提交")
		}
		c.sealed++
		c.facts.Records = append(c.facts.Records, record{
			Kind: "credential", Name: fmt.Sprintf("凭据表 %d 行 %d", number, rowNumber+2),
			Table: number, Row: rowNumber + 2, SecretRef: ref,
		})
	}
	return nil
}
