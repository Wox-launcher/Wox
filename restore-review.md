# Wox restore 重构审查

**建议合并前先修复两项 P1。** 延迟恢复可能把插件未声明的窗口信息传给插件。用户选中的快照动作消失后，Wox 也可能执行另一个默认动作。

本报告覆盖审查时工作区相对 `HEAD` 的 restore 改动，包含新增的 `mru_refresh.go`。共 12 项发现，其中 P1 有 2 项，P2 有 10 项。代码行号对应当时的工作区版本。

## P1 · 插件数据访问与动作执行

### 1. 延迟恢复绕过了插件的环境字段声明

首页缓存保留了活动窗口和浏览器上下文。首次恢复会通过 `buildPluginQueryEnv` 筛选插件声明的字段，但从快照执行动作时，`reRestoreMRUAction` 直接传入完整的 `q.Env`。**临时测试已复现**：一个没有声明 `queryEnv` 的插件收到了活动窗口标题。

建议让延迟恢复和首次恢复共用环境过滤逻辑，覆盖首页和结果别名两个入口。[cached_action.go，第 94 行](D:/dev/Wox/wox.core/plugin/cached_action.go:94)

### 2. 用户选中的动作消失后，可能执行另一个默认动作

用户在动作面板选择旧快照中的“打开”。如果插件更新后移除了“打开”，按 ID 和名称都找不到它，`matchRestoredMRUAction` 仍可能因为它曾是默认项，转而执行插件当前的默认动作。

建议只有通用的“执行默认动作”占位符可以回退到当前默认项。用户明确选择的动作匹配失败时，应停止执行并刷新面板。[cached_action.go，第 144 行](D:/dev/Wox/wox.core/plugin/cached_action.go:144)

## P2 · 持久化、升级与结果身份

### 3. 升级后，同一结果可能得到两个持久化哈希

部分内置插件切换了哈希规则。例如，计算器过去按 `RawQuery` 计算哈希，现在使用 `calculator:` 加表达式作为 `IdentityKey`。已有绑定仍持有旧哈希，普通查询无法识别或编辑它。后续执行还会新建 MRU 记录，分散同一结果的使用次数。

建议为受影响的插件迁移 MRU 和 `ResultBindings`，或在读取时兼容旧哈希。迁移需要保留别名、快捷键和使用次数。[result_binding.go，第 97 行](D:/dev/Wox/wox.core/plugin/result_binding.go:97)

### 4. 导入绑定会丢失结果身份和恢复数据

手动设置别名会保存 `IdentityKey` 和 `Restore.Data`。设置页的 Raycast 导入走 `stageResultBinding`，仍从默认动作的 `ContextData` 取值。**临时测试已复现**：导入返回成功，保存的身份和恢复数据却都为空。“播放/暂停”这类已将命令移入 `Restore.Data` 的快捷键因此无法恢复。

建议让导入和手动绑定共用快照构造逻辑，并验证导入后的快捷键可以实际执行。[result_binding.go，第 479 行](D:/dev/Wox/wox.core/plugin/result_binding.go:479)

### 5. 动态别名刷新成功后，再次输入仍会显示旧快照

别名从 `ResultBinding` 读取快照，刷新成功却只更新 MRU 表。只绑定了别名的结果甚至可能没有 MRU 行。再次输入别名时，标题、动作和恢复数据都会回退到创建绑定时的版本，15 秒冷却期还会阻止立即重刷。

建议按哈希更新绑定中的快照字段，保留用户设置的别名和快捷键。[mru_refresh.go，第 182 行](D:/dev/Wox/wox.core/plugin/mru_refresh.go:182)

### 6. 使用旧 MRU 协议的插件失去动态刷新

旧插件可以声明 `mru.Dynamic`、`RefreshIntervalSeconds` 并注册 `OnMRURestore`。重构后只读取 `HashBy`，旧记录和兼容写入路径中的 `IsDynamic` 又默认为假。打开首页时，这些插件的动态条目会一直显示保存的内容。

建议在旧协议路径继续识别动态声明和刷新间隔，同时覆盖升级前已有的记录。[metadata.go，第 314 行](D:/dev/Wox/wox.core/plugin/metadata.go:314)

### 7. 首页会合并身份不同的同名结果

新协议允许插件单靠 `IdentityKey` 恢复条目，`Restore.Data` 可以为空。首页仍按插件、标题、副标题和上下文数据去重。两个身份不同但显示文字相同的条目都进入 MRU 后，首页只会显示一个。

建议优先使用持久化身份去重，为缺少身份的旧记录保留兼容逻辑。[manager.go，第 2533 行](D:/dev/Wox/wox.core/plugin/manager.go:2533)

## P2 · 可见动作与查询生命周期

### 8. 快照动作第一次能执行，第二次找不到

插件省略动作 ID 时，宿主每次恢复会生成新 ID。首次执行后，Core 缓存已换成新 ID，仍打开的界面继续发送旧 ID。**临时测试已复现**：连续执行同一个可见动作，第二次返回 `action not found: act-cached`。

建议保留稳定的界面动作 ID，或在替换 Core 缓存时同步更新可见行。验证应覆盖执行后保持窗口打开的动作。[cached_action.go，第 111 行](D:/dev/Wox/wox.core/plugin/cached_action.go:111)

### 9. 内置插件恢复超时后，快照动作无法执行

内置插件恢复超过 300 毫秒时，首页会回退到快照。快照只带动作元数据，回调需要重新恢复。执行路径遇到内置插件的 `i.process == nil` 却直接返回该动作，最终执行或提交表单时会得到 `cannot be dispatched`。

建议让标记为 `deferredRestore` 的内置插件动作重新调用恢复处理器，覆盖普通动作和表单提交。[cached_action.go，第 50 行](D:/dev/Wox/wox.core/plugin/cached_action.go:50)

### 10. 输入新字符取消查询后，动态条目可能一直无法刷新

遍历别名时，`canScheduleDynamicMRURefresh` 会先把哈希标为 `inFlight`，任务要等遍历结束才启动。如果用户继续输入导致查询提前返回，该哈希就没有任务负责释放。后续查询会持续跳过它，直到 Wox 重启。

建议在确定提交任务时再认领哈希，或在所有提前返回路径释放尚未提交的认领。[result_binding.go，第 925 行](D:/dev/Wox/wox.core/plugin/result_binding.go:925)

### 11. Node.js 和 Python 的恢复回调没有随查询释放

WebSocket 宿主只给 `query` 和 `onMRURestore` 注册查询结束后的清理。新增的 `restoreQueryResult` 也会缓存动作回调，却没有接入清理。结果快捷键每次使用独立 session，反复执行会让常驻插件积累 session 和回调。

建议把新 RPC 接入已有的 `QueryResultLifetime`，并验证快捷键执行结束后，宿主释放对应查询的回调。[RPC 调用，第 253 行](D:/dev/Wox/wox.core/plugin/host/host_websocket_plugin.go:253) · [生命周期判断，第 365 行](D:/dev/Wox/wox.core/plugin/host/host_websocket.go:365)

### 12. 刷新失败时，后台协程会并发改写可见结果

`refreshDynamicTitleTags` 通过 `findInSession` 拿到共享的 `QueryResultCache` 指针，直接改写 `TitleTags`。此时查询汇总可能正在读取同一个结果，形成 Go 数据竞争。

建议构造新的缓存条目并原子替换，或通过统一的同步更新路径发布标签。[mru_refresh.go，第 199 行](D:/dev/Wox/wox.core/plugin/mru_refresh.go:199)

## 验证范围

| 验证项 | 审查时的结果 |
| --- | --- |
| Go 插件包中匹配 `MRU\|Restore\|ResultBinding\|DynamicSnapshot` 的测试 | 通过 |
| Node.js 宿主 `resultActions.test.cjs` | 19 项通过 |
| Python 宿主 `test_result_actions.py` | 17 项通过 |
| Rust SDK `restore_query_result_and_legacy_mru_dispatch` | 通过 |
| 临时 Go 测试，通过 overlay 运行 | 复现第 1、4、8 项，未修改仓库测试文件 |

其余发现来自代码路径审查。本次验证范围为定向测试，未运行全量测试或原生 UI smoke 测试。
