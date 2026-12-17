package pageaudit

import (
	"context"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

// chrome 并发闸（issue #362 chromium 风暴实证：多 run 并发审计各起一个 chrome-headless-shell，
// 机器 load 一度 50）——进程级同时 chrome 实例上限，缺省 2；scheme
// runtime.pageAudit.maxChrome 可调（>0 整数；缺席/非法=缺省 2——2026-12-17 用户令
// 「没有 env 不读 env」：CORE_SYSTEM_PAGEAUDIT_MAX_CHROME env 形态作废）。
// 闸在 Launch 顶获取、Browser.Close 归还（幂等关停面只归还一次）；获取阻塞尊重 ctx 取消。
const defaultMaxChrome = 2

// schRef scheme 声明面（装配期 ApplyScheme 注入一次；nil=缺省形态）。
var schRef *scheme.Scheme

// ApplyScheme 注入 scheme 声明面并按声明重排并发闸（cored 装配层 scheme 载入/Replace 后
// 调用；容量未变=零动作零翻转）。
func ApplyScheme(s *scheme.Scheme) {
	schRef = s
	if n, ok := maxChromeDeclared(); ok && n > 0 && n != cap(chromeGateLaunch) {
		chromeGateLaunch = make(chan struct{}, n)
	}
}

// maxChromeDeclared scheme 声明在册 chrome 并发上限（缺席=false 落缺省）。
func maxChromeDeclared() (int, bool) {
	if schRef == nil {
		return 0, false
	}
	return schRef.FacesOver(scheme.FacesConfig{}).PageAuditMaxChrome, true
}

// chromeGateLaunch 并发闸缺省实例（包级共享——所有 Launch 同一闸）。
var chromeGateLaunch = newChromeGate()

// maxChromeFromScheme 生效上限解析（scheme 声明 > 缺省 2——env 形态作废）。
func maxChromeFromScheme() int {
	if n, ok := maxChromeDeclared(); ok && n > 0 {
		return n
	}
	return defaultMaxChrome
}

func newChromeGate() chan struct{} {
	return make(chan struct{}, maxChromeFromScheme())
}

// acquireChrome 取一个 chrome 并发位（满额=排队；ctx 取消=显式失败不无限等）。
func acquireChrome(ctx context.Context) error {
	select {
	case chromeGateLaunch <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// releaseChrome 归还并发位（仅由 Browser.Close 成功路径调用一次）。
func releaseChrome() {
	select {
	case <-chromeGateLaunch:
	default:
	}
}
