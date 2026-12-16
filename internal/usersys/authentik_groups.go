package usersys

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ReadGroups reads Authentik's directory API with a dedicated service token.
func (a *Authentik) ReadGroups(ctx context.Context, cfg AuthentikConfig, tokenRef string) ([]DirectoryGroupSnapshot, error) {
	cfg = normalizeAuthConfig(cfg)
	endpoint, err := url.Parse(authBase(cfg.Issuer))
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, fmt.Errorf("Authentik 目录需要有效的 HTTPS 地址")
	}
	if a.resolver == nil || !strings.HasPrefix(tokenRef, RefSecret) {
		return nil, fmt.Errorf("Authentik 目录未配置 API Token Secret")
	}
	token, err := a.resolver.Resolve(tokenRef)
	if err != nil || strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("Authentik 目录 API Token 不可用")
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/api/v3/core/groups/"
	endpoint.RawPath = ""
	client := &http.Client{
		Timeout:       time.Duration(cfg.TimeoutSeconds) * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return readAuthentikDirectory(ctx, client, *endpoint, token, cfg.DirectorySource())
}

func readAuthentikDirectory(ctx context.Context, client *http.Client, endpoint url.URL, token, source string) ([]DirectoryGroupSnapshot, error) {
	query := url.Values{"include_users": {"true"}, "page_size": {"50"}}
	groups := make([]DirectoryGroupSnapshot, 0)
	total := -1
	for page := 1; ; page++ {
		query.Set("page", strconv.Itoa(page))
		endpoint.RawQuery = query.Encode()
		batch, err := readAuthentikGroupPage(ctx, client, endpoint.String(), token)
		if err != nil {
			return nil, err
		}
		if total < 0 {
			total = batch.Pagination.Count
		}
		if batch.Pagination.Current != page || batch.Pagination.Count != total ||
			len(groups)+len(batch.Results) > total || page > 1 && len(batch.Results) == 0 {
			return nil, fmt.Errorf("Authentik 目录分页不完整")
		}
		for _, row := range batch.Results {
			if row.Users == nil {
				return nil, fmt.Errorf("Authentik 目录缺少组成员数据")
			}
			group := DirectoryGroupSnapshot{Source: source, ID: NormalizeDirectoryID(row.ID),
				Name: row.Name, Members: make([]DirectoryGroupMember, 0, len(row.Users))}
			for _, user := range row.Users {
				if user.Username == "" {
					return nil, fmt.Errorf("Authentik 目录缺少成员账号")
				}
				if user.Active == nil || *user.Active {
					group.Members = append(group.Members, DirectoryGroupMember{Name: user.Username, ID: authentikDirectoryUID(user.UID)})
				}
			}
			slices.SortFunc(group.Members, func(a, b DirectoryGroupMember) int { return strings.Compare(a.Name, b.Name) })
			group.Members = slices.Compact(group.Members)
			groups = append(groups, group)
		}
		if batch.Pagination.Next == 0 && len(groups) == total {
			return groups, nil
		}
		if batch.Pagination.Next != page+1 || len(batch.Results) == 0 {
			return nil, fmt.Errorf("Authentik 目录分页不完整")
		}
	}
}

type authentikGroupPage struct {
	Pagination struct {
		Next, Current, Count int
	}
	Results []struct {
		ID    string `json:"pk"`
		Name  string
		Users []struct {
			Username string
			UID      string
			Active   *bool `json:"is_active"`
		} `json:"users_obj"`
	}
}

func readAuthentikGroupPage(ctx context.Context, client *http.Client, endpoint, token string) (authentikGroupPage, error) {
	var page authentikGroupPage
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return page, fmt.Errorf("Authentik 目录请求无效")
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	req.Header.Set("Accept", "application/json")
	reply, err := client.Do(req)
	if err != nil {
		return page, fmt.Errorf("Authentik 目录不可达")
	}
	defer reply.Body.Close()
	if reply.StatusCode != http.StatusOK {
		return page, fmt.Errorf("Authentik 目录返回 HTTP %d", reply.StatusCode)
	}
	const maxPageBytes = 16 << 20
	data, err := io.ReadAll(io.LimitReader(reply.Body, maxPageBytes+1))
	if err != nil || len(data) > maxPageBytes || json.Unmarshal(data, &page) != nil || page.Results == nil {
		return page, fmt.Errorf("Authentik 目录返回无效")
	}
	return page, nil
}

func authentikDirectoryUID(raw string) string {
	if len(raw) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(raw); err != nil {
		return ""
	}
	return strings.ToLower(raw)
}
