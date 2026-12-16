package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var directoryOps = []string{
	"directory-user-get", "directory-user-create", "directory-user-update",
	"directory-group-get", "directory-group-create",
	"directory-member-add", "directory-member-remove",
}

var directoryID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type directoryParams struct {
	UserID      string   `json:"userId"`
	GroupID     string   `json:"groupId"`
	IDType      string   `json:"idType"`
	Name        string   `json:"name"`
	Mobile      string   `json:"mobile"`
	Email       string   `json:"email"`
	Description string   `json:"description"`
	Departments []string `json:"departmentIds"`
}

func (c *Client) directory(ctx context.Context, op string, params []byte) ([]byte, error) {
	var p directoryParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("飞书通讯录参数无效")
	}
	if p.IDType == "" {
		p.IDType = "user_id"
	}
	if p.IDType != "user_id" && p.IDType != "open_id" && p.IDType != "union_id" {
		return nil, fmt.Errorf("飞书用户 ID 类型无效")
	}
	const api = "/open-apis/contact/v3"
	query := url.Values{"user_id_type": {p.IDType}, "department_id_type": {"open_department_id"}}
	method, path := http.MethodGet, ""
	var body any
	switch op {
	case "directory-user-get", "directory-user-update":
		if !directoryID.MatchString(p.UserID) {
			return nil, fmt.Errorf("需要有效的飞书用户 ID")
		}
		path = api + "/users/" + p.UserID + "?" + query.Encode()
		if op == "directory-user-update" {
			fields := userFields(p)
			if len(fields) == 0 {
				return nil, fmt.Errorf("请选择要更新的用户字段")
			}
			method, body = http.MethodPatch, fields
		}
	case "directory-user-create":
		if p.Name == "" || p.Mobile == "" || len(p.Departments) == 0 {
			return nil, fmt.Errorf("创建飞书用户需要姓名、手机号和部门 ID")
		}
		method, path, body = http.MethodPost, api+"/users?"+query.Encode(), userFields(p)
	case "directory-group-get":
		if !directoryID.MatchString(p.GroupID) {
			return nil, fmt.Errorf("需要有效的飞书用户组 ID")
		}
		path = api + "/group/" + p.GroupID
	case "directory-group-create":
		if strings.TrimSpace(p.Name) == "" {
			return nil, fmt.Errorf("需要飞书用户组名称")
		}
		method, path = http.MethodPost, api+"/group"
		body = map[string]any{"name": p.Name, "description": p.Description, "type": 1}
	case "directory-member-add", "directory-member-remove":
		if !directoryID.MatchString(p.GroupID) || !directoryID.MatchString(p.UserID) {
			return nil, fmt.Errorf("需要有效的飞书用户组 ID 和用户 ID")
		}
		action := strings.TrimPrefix(op, "directory-member-")
		method, path = http.MethodPost, api+"/group/"+p.GroupID+"/member/"+action
		body = map[string]string{"member_type": "user", "member_id": p.UserID, "member_id_type": p.IDType}
	default:
		return nil, fmt.Errorf("未知的飞书通讯录操作")
	}
	var out struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := c.doJSON(ctx, method, path, body, &out, true); err != nil {
		var apiError *APIError
		if errors.As(err, &apiError) {
			return nil, fmt.Errorf("飞书通讯录请求失败（HTTP %d，代码 %d）", apiError.Status, apiError.Code)
		}
		return nil, fmt.Errorf("飞书通讯录请求失败")
	}
	if out.Code == nil {
		return nil, fmt.Errorf("飞书通讯录返回格式无效")
	}
	if *out.Code != 0 {
		return nil, fmt.Errorf("飞书通讯录拒绝操作（代码 %d）", *out.Code)
	}
	if len(out.Data) == 0 || string(out.Data) == "null" {
		return []byte(`{"ok":true}`), nil
	}
	return out.Data, nil
}

func userFields(p directoryParams) map[string]any {
	fields := map[string]any{}
	if p.Name != "" {
		fields["name"] = p.Name
	}
	if p.Mobile != "" {
		fields["mobile"] = p.Mobile
	}
	if p.Email != "" {
		fields["email"] = p.Email
	}
	if len(p.Departments) > 0 {
		fields["department_ids"] = p.Departments
	}
	return fields
}
