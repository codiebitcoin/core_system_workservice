# workflow 供给链契约（#418）——executor ref 化 + supplyChain + plan-item 成对形态

验收锚：#414 全链；swap 零改动口径 = 换供给端后 workflow 其余零 diff（#401 swap test 收口）。

## 1. 节点 executor ref 形态（供给端可替换）

节点执行通路不再内联绑定 `executor: dsh`（#401 唯一泄漏点——builtin-devops-core 的
plan-design 节点）。ref 形态：

```yaml
phases:
  - name: plan-design
    unit: agent
    op: plan-design
    executor: {ref: "provider-ops/global/<组件名>"}
    outputs: [PlanDoc, ImplDoc]
```

- 形态：`provider-ops/<scope>/<组件名>`（scope 与 metadata.scope 四层物化词同词域：
  `global|builtin|<system>[/<instance>]`）；
- 解析：写路径与 Apply 闸 fail-closed——形态非法或查无对象=拒绝（不静默回落 dsh 内联，
  那正是泄漏面）；组件经 #416 component-install 落位后 ref 命中放行；
- 旧标量形态（`dsh|inner`）存量兼容，零翻转；ref 形态优先。

## 2. spec.supplyChain（组件依赖清单 + pin，Apply 前 preflight 全量校验）

```yaml
spec:
  supplyChain:
    - {component: connectops-codex, pin: v0.1.0}
    - {component: connectops-docs, pin: ">=0.1"}
```

- pin 支持 semver 精确词与 `>=x.y` 约束词；空/`*`=只判在账；
- Apply 时逐项在账判定（`SupplyChainResolver` 注入——market 索引缓存/安装登记表）：
  组件不在账或版本不满足 pin=拒绝，依赖满足才放行；
- 解析器缺席=提示不阻塞（形态校验仍是权威闸，不误杀存量）。

## 3. plan-item 成对形态（R-ENG-22 律一/律三）

```yaml
spec:
  planItem:
    doc: <设计文档 diff/正文>
    scheme: <scheme diff/正文>
```

- 成对写入、成对 verify：doc+scheme 同批一次 Apply；
- 半对（只有 doc 或只有 scheme）=Apply 拒绝——分链写入正是被收口的泄漏面；
- 一致性判定（律三）：结构面缺省=两侧同非空；语义面由装配层接 judge agent
  （`PairJudge`——doc 声明的变更点必须能在 scheme diff 里找到对应物，反之亦然）。

## 4. 供给端可替换（swap 零改动口径）

供给端组件（executor ref 指到的对象 + supplyChain 清单）与 workflow 逻辑零耦合：

- 换供给端 = 改 `provider-ops/<scope>/<组件>` 指向 + supplyChain 对应行；phases、
  transitions、审批、verify 等其余声明零 diff；
- 引擎对组件只消费 ref 与在账判定两个面，不感知组件实现（组件经 #416 component-install
  落位：scheme 进装配面、CLI 依赖树 install-cli 逐项回执、安装登记表入库）；
- builtin-devops-core 本体已按本契约回改：plan-design executor ref 形态（见
  internal/workflow/workflow.go builtin case 注记）。

## 5. 形态清单

| 形态 | 位置 | 判据 |
|---|---|---|
| `executor: {ref: provider-ops/<scope>/<组件>}` | workflow 节点 | 形态+在册 fail-closed |
| `executor: dsh\|inner`（旧） | workflow 节点 | 存量兼容，零翻转 |
| `supplyChain: [{component, pin?}]` | workflow spec | 形态+在账 preflight |
| `planItem: {doc, scheme}` | workflow spec | 成对校验（半对拒绝） |

## 6. 运行时执行目标

执行机器由数据库中的 `type: machine` Provider 指定。Provider 的 `endpoint` 声明 SSH 地址，`auth.secretRef` 和 `config.knownHostsSecretRef` 分别引用 SSH 身份和固定的主机公钥。CLI 信封通过 SSH stdin 送到执行宿主。

`NodeExecuteOps.spec.remote.provider` 选择机器。声明 `container.image` 后，执行宿主在指定镜像中运行同一 Shell 或 CLI 声明。机器预装 `nodeexecute-ops` 后，运行时可以用下面的形态选择镜像。

```yaml
spec:
  name: example-dependency-check
  schemeMode: skip
  remote: {provider: example-executor}
  container: {image: "node:22-bookworm-slim"}
  requiresCommands: [node]
  implementation:
    type: script
    script:
      runtime: shell
      body: |
        printf '%s\n' '{"decision":"ready","result":{"ready":true}}'
  ops: [check]
```

声明的命令在实际执行环境中检查。缺少命令时，节点返回 `dependency-missing` 和 `result.missingCommands`。Workflow 可以把该结果传给 Agent，再派发独立的检查节点。

Codex 执行使用 Agent 的 `spec.remote.provider` 选择宿主，Agent 缺该声明时读取 `ConnectorOps.spec.remote.provider`。ConnectorOps 的 `spec.config.chrootImage` 指定在宿主启动的镜像。Agent、模型 Provider、代理 Provider 和 Secret 均从实例数据库读取。

需要凭据文件的 Shell 或 CLI 声明填写 `NodeExecuteOps.spec.credentialFiles`，键为节点输入名称，值为 Secret 引用。执行器在当前执行环境创建仅执行账号可读的临时文件，把路径放入输入的 `credentialFiles`，执行后清理。远程通道从私有 stdin 信封传递凭据。

Codex 节点声明 `outputs: [planItem, diff, result]` 时，可在最终消息中返回包含 `planItem` 和 `diff` 的 JSON 对象。节点需要返回判断时，在 JSON 后另起一行输出判断标记。引擎按声明归档结构化产物和会话回执，下游通过 `contextPassing.fields` 读取。

## 7. 节点前置要求

执行节点可以通过 `prerequisiteRef` 引用数据库中的初始化声明。引擎在派发节点前读取声明和机器 Provider。探测与初始化发生在节点进入业务执行前，前置检查结果与 Agent 会话随原 run 归档。

```yaml
name: verify
phase: Verifying
unit: nodeExecute
nodeExecute: NodeExecuteOps/global/verify-change
op: check
prerequisiteRef: NodeExecuteOps/global/verify-worker-prerequisites
```

初始化声明可以被多个节点引用。示例中的初始化 Agent 可以运行在已有 Codex 的独立执行环境，目标机器由此对象的 `remote.provider` 指定。

```yaml
apiVersion: core/v1
kind: NodeExecuteOps
metadata:
  name: verify-worker-prerequisites
  scope: global
spec:
  name: verify-worker-prerequisites
  schemeMode: skip
  remote: {provider: example-executor}
  implementation:
    type: bootstrap
    bootstrap:
      checks:
        - name: node-worker
          command: /usr/local/bin/nodeexecute-ops
          install: /opt/approved-tools/install-nodeexecute-ops
        - name: verify-image
          image: example/verify:v1
          install: /opt/approved-tools/load-verify-image
      initializer:
        agentRef: Agent/global/initialize-executor
        connector: connectops-codex
        prompt: 检查依赖报告，仅确认声明中可初始化的缺项。
```

引擎经固定主机密钥的 SSH 用 POSIX Shell 检查宿主命令、可执行文件和本地 Docker 镜像。检查通过时直接派发业务节点。缺项时，初始化 Agent 收到缺项清单，返回 `[decision:initialize]` 后引擎只执行当前缺项对应的 `install` 声明。安装命令应可重复执行。引擎独立复查全部要求，复查通过后派发业务节点。Agent 拒绝、缺少安装动作、安装失败或复查仍有缺项时，run 记录失败原因并停止。
