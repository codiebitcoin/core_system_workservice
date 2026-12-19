package approvaldiff

import (
	"encoding/json"
	"testing"
)

// issue544_cluster_number_test.go —— run 2269 实证：judge 输出 cluster=[543,541,...] 纯数字
// 形态（字符串/对象之外的第三种）→ planMember.UnmarshalJSON 走 alias 分支报 "cannot
// unmarshal number into Go value of type approvaldiff.alias"，整批判决不可解析→judge fail
// →单波门死锁。补数字分支。
func TestPlanMemberNumberKey(t *testing.T) {
	var it planItem
	raw := `{"key":"543","title":"t","action":"fix","cluster":[543,541,540]}`
	if err := json.Unmarshal([]byte(raw), &it); err != nil {
		t.Fatalf("数字 cluster 解析失败: %v", err)
	}
	if len(it.Cluster) != 3 {
		t.Fatalf("簇员数=%d，期望 3", len(it.Cluster))
	}
	if it.Cluster[0].Key != "543" || it.Cluster[1].Key != "541" || it.Cluster[2].Key != "540" {
		t.Fatalf("簇员键错: %q %q %q", it.Cluster[0].Key, it.Cluster[1].Key, it.Cluster[2].Key)
	}
	// 字符串与对象形态回归零翻转。
	var it2 planItem
	raw2 := `{"key":"1","action":"fix","cluster":["2",{"key":"3","title":"x"}]}`
	if err := json.Unmarshal([]byte(raw2), &it2); err != nil {
		t.Fatalf("混合形态解析失败: %v", err)
	}
	if it2.Cluster[0].Key != "2" || it2.Cluster[1].Key != "3" || it2.Cluster[1].Title != "x" {
		t.Fatalf("混合形态簇员错: %+v", it2.Cluster)
	}
}
