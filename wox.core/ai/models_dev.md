# Wox 接入 Models.dev 的设计方案

2026-12-12 · 接入设计及后续计划。基于 Wox `7669b1fef` 及工作区已有的 AI 命令参数改动。上游契约、许可与固定版本源码见[核查附录](models_dev_sources.md)。

## 首期实现

**把 Models.dev 用作共享的模型能力目录。** 用户配置的 Provider 决定有哪些模型可选，目录按模型与协议补充资料，Wox 的适配器决定哪些能力能够实际使用。AI 命令、聊天、模型选择器和请求校验共用这份结果。目录不参与每次对话的网络请求。

1. 运行时按需请求 v2.0 供应商分片，在本地缓存已解析的字段。安装包不包含模型目录。首版覆盖 7 家能精确匹配的云端 Provider。
2. 第一批用户可见收益是 OpenAI 推理强度、模型用途和图片输入提示。同步处理聊天中已知不支持工具的组合，避免文字对话也发出无效工具请求。
3. 首期已接入按模型窗口压缩上下文和估算用量。OpenAI 已支持 Responses，后续再补齐实际用量和截断提示。随后接入价格、结构化输出和更多协议。不同工作可以独立上线。
4. 保留 [#4814](https://github.com/Wox-launcher/Wox/issues/4814) 要求的按命令设置“附加请求参数（JSON）”的能力。最大输出 Token、Temperature、Top P 继续留在这里。默认请求不增加这些字段。

### 以截图中的 GPT-6.3 Astra 为验收样例

[OpenAI 模型列表](https://developers.openai.com/api/reference/resources/models/methods/list/)没有提供推理档位。[Models.dev 的 OpenAI 分片](https://models.dev/experimental/v2.0/providers/openai.json)列出了五档，[OpenAI 的推理文档](https://developers.openai.com/api/docs/guides/reasoning?api-mode=chat)也确认了五档和两种请求写法。以下假定 Wox 配置的是 OpenAI 官方地址，且该账号的模型列表中包含此 ID。

| 场景 | 应有行为 |
| --- | --- |
| AI 命令选中 `gpt-6.3-astra` | 显示「Provider 默认、low、medium、high、xhigh、max」。无独立思考开关，不补 `none`，也不猜默认档位。 |
| 普通命令选 `high` | 手动选择 Chat Completions 时发送 `{"reasoning_effort":"high"}`。选默认时省略。默认使用 Responses 时发送 `{"reasoning":{"effort":"high"}}`。 |
| 图片和参数 | 提示支持图片输入。保留命令原有 Vision 选项。目录标注 `temperature=false`、`top_p=false`，用户在 JSON 中填写时给出行内提示。 |
| 聊天需要工具 | 即使模型级 `tools.supported=true`，该型号在 Chat Completions 下也无法调用工具。[OpenAI 明确要求使用 Responses](https://developers.openai.com/api/docs/guides/deployment-checklist)。自动模式默认用 Responses 完成工具往返。手动固定 Chat Completions 后保留纯文字路径。 |
| 同名模型来自自定义网关 | 只信该网关明确返回的能力和已有适配器逻辑。缺信息时保留手填和高级 JSON，避免套用官方站点的请求规则。 |

## 实际覆盖了什么

抽查使用 [v2.0 全量 JSON](https://models.dev/experimental/v2.0/api.json) 和[索引](https://models.dev/experimental/v2.0/index.json)。本次默认响应含 334 家 Provider、11,190 个供应商模型条目，其中 9,733 个为 `type=chat` 且能输出文本。不同供应商提供相同基础模型时分别计数。以下统计没有访问用户账号，也不代表模型可用率。

| Wox 配置 → 目录 ID | 全部 | 对话 | 兼容接口 | 推理 | 有档位 | 有开关 | 图片 | 工具 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| [openai](provider_openai.go) → `openai` | 75 | 48 | 33 | 23 | 22 | 0 | 29 | 32 |
| [openrouter](provider_openrouter.go) → `openrouter` | 642 | 353 | 353 | 269 | 170 | 82 | 238 | 312 |
| [google](provider_google.go) → `google` | 57 | 24 | 22 | 22 | 17 | 4 | 22 | 22 |
| [deepseek](provider_deepseek.go) → `deepseek` | 4 | 4 | 4 | 4 | 4 | 4 | 3 | 4 |
| [siliconflow](provider_siliconflow.go) → `siliconflow-cn` | 39 | 39 | 39 | 25 | 7 | 14 | 17 | 37 |
| [groq](provider_groq.go) → `groq` | 13 | 9 | 9 | 4 | 4 | 0 | 1 | 6 |
| [ollama cloud](provider_ollama.go) → `ollama-cloud` | 31 | 30 | 30 | 29 | 20 | 18 | 18 | 30 |
| **合计** | **861** | **507** | **490** | **376** | **244** | **122** | **328** | **443** |

上表记录迁移前的基线。“兼容接口”取对话条目中 `api` 含 `chat-completions` 的模型。右侧各列只在这个子集内按模型声明统计，尚未扣除协议限制和 Wox 适配缺口。图片含 `image` 和 `image/*` 下的具体 MIME。开关、档位、预算可以重叠。

- **132 个**支持推理的条目没有档位，**26 个**条目有预算描述。仅凭 `reasoning.supported` 无法生成控件。OpenAI 的 `chat-latest` 就只标注了可推理。
- **490 个**都有正的上下文窗口，只有 **69 个**单列输入上限。未知窗口沿用原来的固定阈值。**392 个**标注支持结构化输出，只有 **4 个**显式标注了 `stream_usage`。缺少标注时还需查适配器或一手文档。
- OpenAI 的 75 个条目中只有 33 个列出 Chat Completions。例如 `gpt-5.4-pro` 没有列出 Chat Completions，`omni-moderation-latest` 虽然标记为 chat，实际列出的协议是审核。选择器不能只看模型名或 `type`。

**其余配置的处理**。当前 [MiniMax](provider_minimax.go) 固定提供两个模型，默认地址为 `api.minimaxi.com/v1`，目录中 `minimax-cn` 的兼容地址为 `api.minimax.cn/v1`。先核实官方别名和协议，再单独加入映射。保留现有模型列表和 `reasoning_split`。本地 Ollama、LM Studio、Magpie 的模型部署可能与公共目录不同，优先读本机。五种 [CLI](provider_cli_base.go) 使用已安装工具自身的目录、命令参数和工具桥。订阅版、云端 API、本地运行时之间不继承价格或请求规则。

## 从上游字段到产品行为

以 [v2.0 模型结构](https://github.com/anomalyco/models.dev/blob/7d8b4ab993ac610a33f011a721fc11622c7ec76d/packages/core/src/schema-v2.ts#L782-L807)为准。下表中 `C` 表示模型的 `capabilities`，`A` 表示 Wox **实际选择的** `api[协议]`。只把 Wox 当前功能会用到的字段写入本地缓存。

| 字段 | Wox 用途 | 启用条件或限制 |
| --- | --- | --- |
| `id`、`canonical_id`、`name`、`family`、`description`、`status` | 按 ID 和名称搜索，详情显示系列、预览或弃用状态 | 仅关联基础模型资料。保留供应商原始 ID 和历史选择，不自动换代 |
| `type`、`modalities.input/output`、`api` | 筛选文本对话、图片输入和可用协议。区分向量、重排、图像生成、语音等用途 | 文本输出与当前协议分别判断。图片输入无需图片输出能力。非对话类型预留给对应功能 |
| `C.reasoning.supported / toggle / effort / budget / default` | 思考开关、强度选项与默认值提示。预算范围给高级 JSON 做说明 | 选项保序去重，默认值按类型解释。预算不换算成高低档，支持推理也不保证能返回推理文本 |
| `C.tools.supported`、`A.capabilities.tools` | 普通聊天、内置工具、MCP、插件提及。检查 `choice`、`strict`、`updates` 等 | 适配器还需能编码、解析、回放。`search`、`freeform`、`async` 不会自动开启 Wox 工具或改变授权 |
| `C.system_updates / effort_updates` 与协议覆盖 | 判断同一有状态会话中能否改系统指令和推理强度 | 协议值优先。当前每次重建消息的聊天与复用远端状态的会话分开处理 |
| `A.compatibility.reasoning_field / max_tokens_field` | 校对流式推理字段、工具回放及高级参数名 | 只映射到适配器已验证的字段。保留 DeepSeek 回放和现有标签解析，不自动改写用户 JSON |
| `limit.context / input / output` | 可用空间提示、对话压缩、超限和输出截断诊断 | 三项分别建模，缺失或非正值无法提供正的预算。模型输出上限不写入请求 |
| `C.temperature / top_p / top_k / structured_output` | 高级参数提示、内置任务输出格式校验 | 保持原有编辑入口。支持结构化输出不保证支持任意严格 JSON Schema |
| `C.stream_usage`、`C.cache`、`C.prompt_cache_key`、`cost` | 实际用量、缓存命中、标价和可解释的费用估算 | 只对已验证协议请求用量。缓存描述不授权缓存用户内容 |
| `C.store / batch / service_tier`、`experimental.modes` | 作为以后功能评估的资料 | 不自动切付费档、持久存储、批处理，不合并上游的 `body` |
| `knowledge`、`release_date`、`last_updated`、`open_weights` | 可选的模型详情 | 日期不用于判定新旧或可用性，开放权重不推导本地可用 |
| Provider 的 `doc / env`、`A.base_url / path / sdk`、`recommended_api` | 开发时核对适配器和文档 | 只使用本地审核过的连接和协议。目录不得改变地址、读取环境变量、加载代码或接收凭据 |

## 如何让设置与实际请求一致

[UI 枚举模型](../ui/settings_catalog_services.go)和[插件运行时](../plugin/manager.go)都根据当前 Provider 配置创建轻量适配器。[解析器](model_capabilities.go)按完整模型身份读取实时信息，结合当前协议和已缓存的目录生成能力数据。打开选择器、发送消息或执行命令都不会阻塞等待 Models.dev。

### 共享一条解析路径

```text
Provider.Models() ── 当前配置可见的模型、实时能力 ─┐
本地目录快照 ─────── 供应商、完整模型 ID、协议 ─┼─→ ai 解析能力 ─→ 模型选择器、命令表单、聊天预算
Wox 适配器 ───────── 可用协议、编码与限制 ─────┘             └→ 请求检查和编码
```

- 在 `wox.core/ai/catalog` 放只读目录、版本解码与精确查找。它只认识供应商条目，不依赖插件、UI 或用户配置。在 `wox.core/ai` 合并实时能力与适配器限制，保留 [`ai.ModelInfo`](provider.go#L16) 作为内部投影。只需“列出当前配置的模型”和“解析指定模型及用途”两条入口，后者必须可以纯本地完成。
- [`common.Model`](../common/ai.go#L252) 仍只保存 `Provider + ProviderAlias + Name`。命令只保存用户选择，公共目录、来源和价格不写入命令、聊天历史或 Cloud Sync。[UI 契约](../ui/contract/settings.go#L315)只传展示与交互需要的摘要。既有插件和 Node.js、Python SDK 的线协议保持不变。
- 实时模型信息按配置实例隔离。缓存键含 Provider、别名和配置修订号，再按完整 ID、协议和目录版本解析。变更地址、凭据、CLI 路径或默认值时使 Provider 实例、实时信息和 UI 缓存一起失效。用修订号丢弃晚到的旧结果，不能把密钥放进键或日志。每轮聊天及其工具迭代固定使用同一版本，下轮再读更新。
- 目录使用不可变快照。跨协程共享的缓存和正在进行的刷新用 `util.HashMap` 的原子操作合并，参考[语言包下载](../i18n/packs.go#L151)。刷新不占用 UI 锁。普通执行不等待 `/models`，没有实时信息时仅用允许的离线资料，保留已保存的用户参数。

### 匹配和冲突规则

1. 先依据本地适配器与实际地址选目录 ID。按 URL 解析后精确检查协议、主机、端口和基础路径，允许标准默认端口与尾斜杠。含额外查询参数、代理路径或未知域名时不自动匹配。禁止用域名子串或 `gpt-*` 前缀推断。别名只区分 Wox 配置，不参与目录检索。
2. 在该供应商内精确匹配完整模型 ID，保留大小写、斜杠、版本和 `:free` 等后缀。`openrouter/openai/gpt-6.3-astra` 的模型键是 `openai/gpt-6.3-astra`。不可回退到 OpenAI 直连的同名记录。`canonical_id` 只用于展示关联。自定义镜像若需复用，可在后续提供显式且按配置保存的映射。
3. 每个字段记录支持、不支持、未知及来源。另记“当前适配器不可用”的原因。能力状态与协议使用 Go 命名枚举，上游可扩展的强度值保留原文。先由 Provider 解释原始值，再用目录补未知项。显式否定、完整列表、语义明确的空值均不可被覆盖，两个来源的档位不取并集。默认值只在同类型且与可选集合相容时标注。
4. 适配器的协议限制和已核实的官方例外最后生效。例外按精确型号、协议和具体能力记录原因、依据和测试，随适配器维护。目录中明确不支持的图片和工具会限制当前聊天请求，未知字段继续沿用既有行为。对已确认不可编码的显式意图，在发请求前给出可操作的错误。
5. 可用模型列表继续由 Provider、CLI 或手动输入提供。`/models` 失败保留同一配置上次成功的结果并标记过期，没有缓存仍可手填。目录里的新型号不自动加入用户账号。旧型号、未知型号和已弃用型号不自动删除。

### 按 Provider 落地推理设置

| 来源 | 采用的规则 |
| --- | --- |
| OpenAI 官方 API | [协议选择](openai_format.go)决定使用 `reasoning.effort` 或 `reasoning_effort`。避免在 [OpenAI 兼容基类](provider_openai_base.go)为所有兼容端点注入同一字段 |
| [DeepSeek](https://api-docs.deepseek.com/api/list-models/) | 优先 `effort.supported_levels` 和服务端默认值，开关用 `thinking.type`，档位用 `reasoning_effort`。明确关闭时不发强度 |
| [OpenRouter](https://openrouter.ai/docs/guides/best-practices/reasoning-tokens) | `reasoning.supported_efforts` 是数组时保序，`null` 表示接受网关全部档位，省略表示不提供选择。`mandatory=true` 时去掉关闭选项及 `none`。保留 `reasoning.effort` 编码。当前 `[]string` 解码需保留缺失与 `null` 的区别。同步利用[网关的参数声明](https://openrouter.ai/docs/guides/overview/models) |
| SiliconFlow | 使用中国站目录，保留 `sub_type=chat` 和 `enable_thinking`。从按 Provider 显示开关转到模型级判断。预算和强度分别验证编码后开放 |
| Google、Groq、Ollama Cloud | 先补资料和提示。逐家核对兼容协议后启用参数。[Google 的兼容接口](https://ai.google.dev/gemini-api/docs/openai)会将同一参数映射到不同模型的级别或预算，不能照抄原生协议 |
| 本地与 CLI | 保留本地发现、参数校验和工具桥。命令显式值优先于 CLI 配置，最后由 CLI 自行决定。当前 CLI 拒绝图片，隐藏 HTTP JSON 编辑器 |

## 各功能如何使用

### 选择器与 AI 命令

- [设置](../ui/launcher/ai_controller.go)、[聊天切换模型](../ui/launcher/chat_preview.go#L469)、[命令模板](../ui/launcher/plugin_templates.go#L112)和[插件需求表单](../ui/launcher/requirement_preview.go#L145)共享模型资料。列表优先显示名称、Provider 与别名，可用空间允许时显示图片、工具和窗口大小。选中后再展示精确 ID、协议、资料来源和限制。明确不适合当前用途的型号放入可展开分组并说明原因。未知项仍可选，打开选择器不改默认模型。
- [命令表单](../ui/launcher/form_table_ai_command.go)根据实际能力分别显示开关和强度。若只有档位则只显示一个下拉框。`none` 仅在来源明确接受时出现，`Provider 默认` 用空值表示，与字面上的 `none`、`default` 区分。主动切换模型、关闭思考时处理不兼容选择。被动刷新、打开旧命令、加载失败时保留原值并提示核对，不静默清空。将来聊天可复用相同控件，单次会话的选择不回写 AI 命令。
- [命令执行](../plugin/system/ai_command.go#L562)与[保存检查](provider_openai_base.go#L150)使用相同配置和编码器。每条命令独立合并 JSON 到请求体顶层，保留数字、布尔值、数组和嵌套对象，不包装成 `extra_body`。无效 JSON、非对象、受保护键和已生成的字段冲突继续报错。目录提示不支持的采样参数只警告，未知键保留。服务端拒绝时显示原始错误，不删字段重发。
- `Vision` 继续表达[命令接受的选区类型](../plugin/system/ai_command.go#L811)，不因模型支持图片就自动勾选。[聊天附件](provider_openai_base.go#L745)和[截图转聊天](../plugin/system/screenshot/screenshot.go#L1212)按实际图片格式检查。不支持时保留草稿并提示换模型，未知时沿用现有行为。[文件和目录目前以文本引用](../common/ai.go#L668)，不得根据 PDF 或音频能力自动上传内容。

#### 旧命令和手写 JSON 的验收用例

| 用户配置 | 发送行为 |
| --- | --- |
| 旧命令没有选档位，JSON 为空 | 即使目录提供了默认值，也不写入新参数。打开再保存不新增覆盖项 |
| 同一模型的命令 A 在 JSON 中手写 `reasoning_effort`，命令 B 选了下拉档位 | A 原样使用 JSON，B 只使用自己的档位。目录更新不把 A 的 JSON 自动搬到下拉框 |
| 同时选档位和手写同名字段，或 OpenRouter 已生成 `reasoning` 而 JSON 也提供该对象 | 在保存和执行时指出冲突的顶层键。用户可改选“Provider 默认”以完全交给 JSON 控制 |
| 自定义网关提供未知字段，或旧命令的显式档位在目录中消失 | 保留原值。适配器仍能编码且没有实时否定时允许发送。若当前协议确定无法表达该档位，应提示修改配置，不能无声回落到默认值 |
| JSON 尝试替换 `model`、`messages`、`stream`、`tools`、`tool_choice`、`functions` 或 `function_call` | 在发请求前拒绝，即使本次请求没有工具 |

### 聊天与工具

[聊天插件](../plugin/system/chat/README.md)协调交互和压缩，[工具循环](../plugin/api.go#L927)继续负责权限、执行、重试和结果回传。解析能力要早于[组装系统消息](../plugin/system/chat/chat.go#L910)和[生成初始工具](../plugin/system/chat/chat.go#L768)。

| 已知条件 | 处理 |
| --- | --- |
| 支持工具且请求方式受支持 | 维持内置工具、按需加载的 MCP、显式提及的插件及禁用策略。仅在协议支持时发送 `tool_choice=auto`。动态加载还要检查同一远端会话是否允许改工具集 |
| 已确认当前协议无法使用工具，普通文字聊天 | 同时省略工具列表、`tool_choice`、可用工具和加载工具的系统提示。界面说明当前只支持普通对话。已有工具历史若无法合法回放，保留原记录并提示切换模型或另开对话 |
| 明确提及插件、任务依赖某工具，或插件调用者传入工具 | 无法满足时在请求前说明原因。不得静默降级、丢掉用户意图，或在已执行工具之后自动换接口重试 |
| 资料缺失 | 保留现有行为。历史消息和权限检查始终保留 |

**OpenAI Responses**。官方地址默认优先 Responses，自定义地址默认 Chat Completions。连接测试支持按模型验证协议，缓存只在本次进程内生效。用户指定的格式优先。详见[设置指南](../../www/docs/zh/guide/ai/settings.md)。[适配器](openai_responses.go)使用 `store: false`，保留当前工具循环的输出项并按 `call_id` 回传工具结果。[事件解析](openai_responses_stream.go)只在收到完成事件后交付可执行的调用。加密推理内容不写入聊天记录。

### 上下文、用量与费用

1. **估算实际请求。** [聊天上下文](../plugin/system/chat/chat_context.go)计入系统提示、工具定义和运行时消息。文字按照 UTF-8 字节数除以四估算，每张图暂计 1,024 Token。圆环显示最近一次估算和草稿的合计，未获得窗口大小时隐藏。用量是本地估算值。
2. **按模型计算预算。** 已知窗口时预留四分之一，最多 8,192 Token，且不超过已知输出上限。用剩余空间和模型输入上限中的较小值作为输入预算，达到约 80% 时尝试压缩，保留目标约为触发值的一半。已知模型至少保留最新一轮。未知上限的模型沿用 24,000 触发、12,000 近期目标和至少 3 个用户轮次。
3. **保留原文。** 用户也可从圆环发起手动压缩，保留最新的完整轮次。摘要请求失败、返回空字符串或未缩短上下文时不写入检查点。后续可结合每次迭代的实际用量，进一步处理单轮超长输入和工具返回。
4. **先用量，后金额。** [当前流结构](openai_client.go#L110)还没有 `usage` 或 `finish_reason`。适配器分别解析末尾仅含用量的块、长度截断和错误，按调用 ID 去重。区分主请求、工具回合、标题和摘要。没有用量时展示估算或未知，不能显示零。价格必须匹配供应商、单位、阈值、缓存和服务档位。Astra 本次数据的文本阶梯是 `context > 272000`，恰好等于阈值仍按基础档计算。缺条件时只给参考单价，CLI 订阅和自建网关默认不估金额。

**结构化输出先在内部试用**。[Emoji 匹配](../plugin/system/emoji/emoji.go#L351)已有明确 JSON 结构，适合在协议和 Schema 都确认兼容时试点，保留文本解析与校验。其关闭思考的偏好只在模型能关闭时发送。标题生成、摘要、主题编辑和第三方插件不自动继承 AI 命令参数。

## 在线目录和本地缓存

[目录管理器](model_catalog.go)只请求已配置且与官方地址精确匹配的供应商分片。同一供应商的多个账号共用公开资料。无需下载索引或全站数据，构建和安装均不携带目录。

- 启动和配置变更时先加载有效的磁盘缓存。单个后台任务每 15 分钟检查到期情况，分片刷新周期为 24 小时。离线时跳过联网，失败后等待下一轮检查。
- 使用 Wox 的网络代理和离线策略。请求超时 15 秒，单个响应解压后最多 8 MiB。使用 ETag 条件请求，304 仅更新时间。完整响应通过供应商 ID、模型键和字段检查后发布，临时文件写完再替换原缓存。
- 只保存 Wox 使用的字段。目录不控制请求地址和身份认证。请求会向 Models.dev 暴露供应商标识，详见[数据与隐私说明](../../DATA_AND_PRIVACY.md)。
- 首次离线或资料缺失时沿用已知 Provider 行为。已加载的命令编辑器和聊天界面可直接使用更新后的资料，无需重新运行已安装的 CLI。

## 推荐交付次序和验收

| 顺序 | 交付范围 | 合入前验证 |
| --- | --- | --- |
| 1 · 目录和解析 | 7 家云端目录、按需缓存和刷新、精确匹配、实时字段语义、缓存失效。先不改请求 | 固定样本离线重放。两别名、同名代理、换 Host、切换凭据、迟到结果、未知模型、损坏快照均不串用。原有默认请求快照不变 |
| 2 · AI 命令 | OpenAI 官方强度、DeepSeek 与 OpenRouter 实时优先、模型级开关、JSON 冲突校验 | 使用本地模拟服务核对实际请求体。五档可选，默认不发送，`high` 仅发一次。覆盖 `null`、省略、空列表、强制推理、手写 JSON、模板和旧命令冷启动 |
| 3 · 模型选择与聊天 | 多入口复用、Vision 提示、普通聊天无工具路径、显式工具需求检查 | 截图、图片选区、纯文字、插件提及、MCP 加载和 CLI 工具桥分别测试。无工具路径的系统提示和请求体一致，未知模型仍可用 |
| 4 · 补协议 | 独立 OpenAI Responses 适配器，按已验证组合路由。其他云端适配器按各自协议增量接入 | Astra 文本和工具两条路径，流式参数、回放、取消、异常、跨轮切模型。验证同一工具不会因切协议重复执行 |
| 5 · 上下文和用量 | 与第 4 步可并行。已实现动态压缩、手动压缩和圆环，后续接入服务端实际用量 | 不同窗口、中文、长代码、图片、长工具返回、摘要失败、用量空块和截断。原始历史可恢复，实际用量不重复累计 |
| 6 · 按需增强 | 估价、结构化输出、模型详情 | 阶梯边界、缓存和缺价不误报。输出格式失败可回退。坏更新可恢复上次有效快照 |

首期交付覆盖 **1–4** 和第 5 步的上下文管理。第 4 步解决 Astra 等型号在工具场景下的完整体验。新增界面文案同步内置和可下载语言包，更新[中文](../../www/docs/zh/guide/ai/commands.md)与[英文](../../www/docs/guide/ai/commands.md)说明。验证范围包括 `ai`、`plugin`、`plugin/system`、`plugin/system/chat`、`ui` 和 `ui/launcher`，并单独跑缓存并发测试。

## 统计复核

本次 v2.0 默认响应的 SHA-256 为 `7357a8b18f55fbe6f505ad599bb60a48c48cbc35d05745eee2f108ad5ddc39f9`。保存公开全量响应为 `v2.json` 后，可用以下代码复算首表。目录会变动，未来的数值以当时响应为准。

```python
import json
from pathlib import Path

data = json.loads(Path("v2.json").read_bytes())
for provider in ("openai", "openrouter", "google", "deepseek", "siliconflow-cn", "groq", "ollama-cloud"):
    models = list(data[provider]["models"].values())
    chat = [m for m in models if m["type"] == "chat" and "text" in m["modalities"]["output"]]
    rows = [m for m in chat if "chat-completions" in m["api"]]
    reasoning = [m["capabilities"]["reasoning"] for m in rows]
    print(provider, len(models), len(chat), len(rows),
          sum(r["supported"] for r in reasoning),
          sum(bool(r.get("effort")) for r in reasoning),
          sum(bool(r.get("toggle")) for r in reasoning),
          sum(any(v == "image" or v.startswith("image/") for v in m["modalities"]["input"]) for m in rows),
          sum(m["capabilities"]["tools"]["supported"] for m in rows))
```
