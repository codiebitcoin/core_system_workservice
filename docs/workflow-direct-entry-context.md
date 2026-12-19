# R-WF-CTX-1 直入入口的 contextFields 契约（#544）

> 2026-12-20 run 2075 实证收口。所属：workflow.md §1.3 执行单元四型 / §9c.2 内置对齐的补充契约。

## 现象与根因（引用 issue）

gh-issue-trigger 子链经 `entry:sub:dev-execute` 直入 builtin-devops-core 的 developer 节点时，
会话报 `missingContextFields=[judge,planItem,plan,diff,approval,result]` 全缺，48s blocked 空运行。
三层根因（core_system_workservice#544）：

1. **绑定时序**：嵌套/fanout 子 run 的入口节点（agent-cli/connector-agent 形态）在
   acceptStart 内同步冻结 prompt 输入，而绑定钩子（NestedChildStarted/ChildStarted）在子 run
   建成后才回调——绑定晚于输入冻结。
2. **键形缺口**：嵌套绑定读父 run 账 `planItems`（复数），而普通 fanout 只写 `planItem`
   （单数）；实体回读找 `plan-run<子 run>` 而计划实体在祖父 run 名下——judge 计划明细必落到
   锚壳回退。
3. **声明矛盾**：developer 节点 `contextPassing.fields` 声明了 plan/diff/approval，但直入入口
   不经过 plan-design/approval-gate 相位——三键结构性不可达，报 missing=把声明面缺陷伪装成
   会话侧问题。

## 契约（引擎已落地，此为声明面文档）

1. **预绑定**：launcher 实现 `ChildPrepareLauncher`（`ChildContextOf` 受理前产载荷 +
   `CommitChildContext` 建行后落账）——上下文键在入口节点 inputs 冻结前命中。旧
   `ChildBindLauncher`/`NestedChildStarted` 保留为收尾绑定（parentRun 等需序号的键），实现须幂等。
2. **读侧键回退**：嵌套绑定读源顺序=`planItems` 复数 → `planItem` 单数 → `plan-run<祖先>`
   实体（≤4 跳）→ involved Repository 锚 enrich。键形不齐不再只剩锚壳。
3. **直入入口 missing 语义**：run 未到达过产出某键的相位（Designing→plan/diff、
   AwaitingApproval→approval）时，该键不计入 `missingContextFields`——结构性缺席≠数据缺席。
4. **检出回退**：agent 节点未声明 `checkoutRepository` 时，run involved 带
   `Repository/<repo>#<n>` 锚的子 run 自动推导检出（基线 main、分支 `agent/issue-<N>-r<run>`）；
   无锚/gh 不可读=不出 checkout（诚实降级，会话按 blocked 纪律上报）。
5. **merge 失败分类**：`decision=blocked` 的失败链单列 `[blocked-chain-gap]` 计数；
   blockedN>0 时 decision 强制留空（不发版）——blocked 空运行不再静默收敛。

## 反例

```yaml
# ✗ 直入入口节点声明 plan/diff/approval 还依赖 missing 提示改声明——三键在该入口不可达，
#   应按本契约第 3 条收口（引擎侧已过滤），声明面保持与主链一致不算缺陷。
# ✗ 依赖「子 run 会话自己 git clone」——workspace 空目录=blocked 空运行；检出由引擎推导。
```

## 验收锚

- 回归：`internal/workflow/issue544_prebind_test.go`（预绑定时序/拒绝清槽/幂等无残留）。
- run 卡判据：`missingContextFields` 不含结构不可达键；planItem.involved/repo/number 齐全；
  会话有检出工作区；fix 项端到端产出 commit 且 verify 绿。
