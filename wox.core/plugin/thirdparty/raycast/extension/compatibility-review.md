# Raycast 插件迁移后，用户能否继续原来的工作

**优先让用户已经在用的命令活下来。** 本机用两个命令做了最小复现。只给第二条添加一个可选的 appPicker 设置，Wox 就从能识别两条变成一条都不能导入。另一个样例的两条命令都有效，仅仅因为备份里一个旧下拉值已失效，安装前的设置校验也会失败。详见 M01、P01、P04。

从导入到完成操作，有三处设计最值得借鉴。

| 用户遇到的问题 | 上游做法 | Wox 可以先做的改动 |
| --- | --- | --- |
| 一条坏命令挡住整个扩展 | Tinycast 筛出已经构建的命令。Vicinae 在 Linux 商店呈现兼容等级。[T·发现][T发现-210] [V·状态][V状态-13] | 保留包级安全检查，逐条报告命令是否缺入口、配置或系统能力。 |
| 页面打开后，选中、下一页或返回不可用 | Vicinae 将选中与分页接到原生列表，导航时保留 React 页面实例。[V·列表][V列表-279] [V·分页][V分页-10] [V·导航][V导航-28] | 建立带页面身份的双向事件，复用 Wox 原生列表、筛选和表单。 |
| 操作显示成功，工作流却中断 | Tinycast 等待系统操作后调用回调，粘贴时使用原窗口。[T·组件][T组件-377] [T·桥接][T桥接-213] | 先核对操作目标和结果，再触发回调。失败要能重试，不能把文件交给错误的应用。 |

**建议用两条路径验收。** 一条从原快捷键进入列表，选中、翻页、打开详情，返回后仍在原位置。另一条从原应用选中文本，运行命令，在表单中补参数，把结果粘回原窗口。两条都要在重启 Wox 后再走一次。需要账户的命令另加登录、续期和退出测试。

## 阅读方式

- 本文以 Wox `16400d00c` 的 Raycast 适配层为基线，W 链接指向仓库文件。对照 [Vicinae 固定快照](https://github.com/vicinaehq/vicinae/tree/fb4934cdb1c563474922fd84aa406a8da1ac27dc)（V）、[Tinycast v0.22.0](https://github.com/abue-ammar/tinycast/tree/v0.22.0)（T）和 Raycast 开发者文档（R）。链接给出主要实现位置，表格最后一列均是给 Wox 的建议和待验收行为。
- **Tinycast 只作历史参考。** v0.23.0 更换了扩展运行时，旧的 JS 兼容层不能代表现版本。[变更说明](https://github.com/abue-ammar/tinycast/pull/2143) · [发行记录](https://github.com/abue-ammar/tinycast/releases/tag/v0.23.0)。旧版自报 37 个扩展中 32 个、147 个视图命令中 114 个能打开并渲染。分母来自开发机，未覆盖完整操作。[T·实测][T实测-8]
- **Vicinae 的 Linux 兼容表可借鉴分类，不能直接移植结论。** 商店按扩展名查表，区分完整、部分、不可用及未知。社区还区分是否依赖补丁。Wox 应记录到命令、平台和版本。[安装文档](https://docs.vicinae.com/install-extensions) · [社区表](https://docs.google.com/spreadsheets/d/1GAdVeSaKQxXCVJv2_M5zi-mA1IoHieW_Py-VXmPYpeg/edit) · [V·分级][V分级-145] [V·状态][V状态-13]
- **实测** 表示用临时合成输入验证了 Wox 对应层的行为，详见文末。其余为源码对照，标有 **风险** 的是静态推断，需按验收场景复现。V、T 均未在本机执行。P0 优先解除阻塞、错误执行或数据风险，P1 补全工作流，P2 按平台和需求推进。分级不代表开发成本。

## Wox 已有的基础

保留本地预构建包、身份与平台核验、分阶段复制和失败回滚。保留每个命令独立的 Node 进程、React 状态、原生查询结果与表单、空列表加载等待、已有行级确认和本地存储。显式操作才执行无界面命令。普通导入不运行安装脚本。Node 有用户级系统访问权限，进程分离提供生命周期隔离，不能当成安全沙箱。[W·指引][W指引] [W·安装][W安装-32] [W·会话][W会话-60] [W·权限][W权限-345]

## 建议交付顺序

| 批次 | 面向用户的结果 | 对应条目和完成条件 |
| --- | --- | --- |
| 1 · 保住能用的命令 | 导入前能判断，导入后原入口能找到 | M01–M03、P01–P05、P08。混合包保留可用命令，能补配置，坏字段不牵连其他命令。验证真实触发词、版本变化和快捷键冲突。 |
| 2 · 完成一次操作 | 空态可创建，能指定应用、复制或粘回原窗口 | A01、A03–A05、S01、S03–S04。先处理可能打开错程序、取错选区或丢保密标记的路径，再开放更多动作。 |
| 3 · 页面可交互 | 搜索、选择、翻页、详情返回和表单联动都可用 | L01–L08、F01–F02、R06–R07。共用少量按需事件，避免各功能单独做一套通信。 |
| 4 · 能持续使用 | 重启后仍有正确账号和数据，多个命令能接力 | P06–P07、R01–R05、C01–C04、D01–D05。OAuth 构造和缓存一致性可先独立修复，真实授权按提供方逐项验证。 |
| 5 · 扩大范围 | 补齐特定桌面能力，处理后台、菜单栏和更多安装来源 | M04–M09、C05–C08、S06–S07。按实际失败记录排序。先验证目标系统和权限，再对外宣称支持。 |

P0 表示该环节内需要优先处理的问题。建议第一个改动只做 **M01、M02、P04**。让导入预览明确告诉用户哪些命令能用、哪些需要处理，以及具体原因，再逐项补上缺失的能力。

## 差距与处理建议

按用户路径阅读各表。共 76 项，其中 P0 有 16 项。38 项至少有一个现象在合成输入下复现，其余来自源码对照。优先级按失败后果和依赖关系排列，条目数量不能推算真实插件兼容率。

- [M · 获取、迁移与重新找到命令](#part-m)（9 项）
- [P · 设置、身份与授权](#part-p)（8 项）
- [R · 加载、旧版包和错误恢复](#part-r)（8 项）
- [L · 列表、网格、搜索与导航](#part-l)（12 项）
- [F · 表单、校验与草稿](#part-f)（6 项）
- [A · 动作、快捷键与反馈](#part-a)（10 项）
- [S · 前台应用、剪贴板与系统集成](#part-s)（7 项）
- [C · 跨命令工作流、后台与平台能力](#part-c)（8 项）
- [D · 状态持久化、并发与运行稳定性](#part-d)（8 项）

<a id="part-m"></a>

### M · 获取、迁移与重新找到命令

| 编号 | Wox 现状与影响 | 对照依据 | 处理建议与验收 |
| --- | --- | --- | --- |
| **M01** P0 | **实测** 两条命令中只缺第二个 JS，解析结果从 2 条变成 0 条。命令级可选设置不支持也会整包失败。[W·清单][W清单-123] [W·清单][W清单-188] | T 安装时筛出已构建入口，启动时再处理缺包。[T·发现][T发现-210] [T·管理][T管理-402] | 拆出包级校验和逐命令校验。身份、路径、安全、重复名仍整包拒绝。缺入口或局部字段错误只隔离该命令。两条中至少一条可运行时允许部分导入，列出另一条原因。 |
| **M02** P0 | 向导有缺失、身份不符、已导入等状态，但解析错误和平台不符都可能只显示不支持。就绪也未验证命令可执行。[W·导入][W导入-84] [W·宿主][W宿主-27] | V 有兼容分级，T 区分缺设置与缺入口。[V·分级][V分级-161] [T·管理][T管理-392] | 返回逐命令原因码、处理入口和证据阶段。区分可安装、需配置、需授权、缺依赖、平台受限、未验证、已验证。预览不执行 JS，不把静态通过标为运行成功。 |
| **M03** P0 | 插件偏好已按 UUID 和命令名关联，但常规快捷键和别名分支未把第三方命令 ID 映射到导入后的命令。[W·导入][W导入-27] [W·映射][W映射-146] [W·映射][W映射-202] | T 可按命令入口 ID 直接解析启动目标。[T·管理][T管理-147] | 建立导出 ID → 已安装插件 ID + 命令名映射。成功安装后再写绑定，冲突让用户选。测试单命令变多命令、改触发词、已有绑定、未选中及失败项，不能串到同名插件。 |
| **M04** P1 | 向导依赖备份引用和一个默认安装根，只有本地构建目录或另一个安装根时无入口。[W·导入][W导入-60] [W·指引][W指引] | T 识别两个安装根，还能单独导入构建包。[T·发现][T发现-104] [T·发现][T发现-266] [T·管理][T管理-221] | 把代码发现和备份设置匹配分开。支持用户选择本地目录，macOS 检测常规和 raycast-x 根。相同作者、所有者、名称和版本才合并候选，身份冲突时显式选择。无备份也能安装，设置标为未迁移。 |
| **M05** P1 | 只有备份、原包已删除时，只能看到缺失。备份记录版本，匹配时未比较版本。[W·备份][W备份-39] [W·导入][W导入-84-111] | V 提供商店下载，T 区分预构建包和源码构建。[V·商店][V商店-66] [T·安装][T安装-8] | 先做定位本地包和版本差异预览，再评估允许分发的预构建来源。展示来源、版本和校验结果，重新核验身份，版本变化重验设置。无可信来源时保留待补项，避免自动构建或执行未知脚本。 |
| **M06** P1 | 已导入的插件会被跳过。底层具备替换和回滚能力，向导缺少主动修复或更新入口。[W·导入][W导入-110] [W·安装][W安装-74] | T 更新只替换程序目录。[T·管理][T管理-294] | 区分重试、修复、升级。先展示新增或移除的命令和配置差异，保留设置、绑定和本地状态。新版本加载失败能回旧版，重复普通导入仍幂等。 |
| **M07** P1 | 仅以清单名为默认触发词，命令发现只按名称、标题和扩展标题分词。没有映射清单的命令关键词和副标题。[W·清单][W清单-55] [W·清单][W清单-163] [W·命令][W命令-204] | V 把命令作为根搜索条目，T 独立发布命令。[V·入口][V入口-12] [V·禁用][V禁用-40] [T·管理][T管理-156] [R·清单][R清单] | 复用 Wox 命令索引，补关键词、副标题、别名和来源标识。只索引静态描述。测试两个作者同名、单命令隐式查询，搜索阶段不能运行有副作用的命令。 |
| **M08** P1 | **实测** 默认禁用命令直接被排除。只有一条时甚至没有可安装入口。支持数量变化还会改变单命令路由。[W·清单][W清单-126] [W·命令][W命令-100] [W·命令][W命令-189] | V 保存默认禁用位供宿主使用。[V·清单][V清单-229] [V·禁用][V禁用-45] | 将清单存在、运行支持、用户启用分开保存。在设置中逐条开启，尊重用户覆盖，触发词与命令身份分开。测试启用第二条后旧绑定仍指向第一条。 |
| **M09** P2 | 声明仅支持 macOS 或 Windows 时，Linux 无法导入，即使部分命令只做纯 JS 处理。平台未知和明确不匹配也需区分。[W·清单][W清单-171] [W·安装][W安装-45] | V 在非原生平台放宽目录过滤，与真正能执行是两回事。[V·商店][V商店-6] [V·分级][V分级-145-159] | 保留默认平台检查。先报告不匹配和替代路径。若做实验模式，只允许用户显式选择通过平台验证的命令，标明系统依赖，分别测试 macOS、Windows、Linux。 |

<a id="part-p"></a>

### P · 设置、身份与授权

| 编号 | Wox 现状与影响 | 对照依据 | 处理建议与验收 |
| --- | --- | --- | --- |
| **P01** P0 | **实测** 可选 appPicker、directory 使解析失败。file 同样未被类型分支接受。[W·清单][W清单-217] [W·设置][W设置-19] | V 处理多选并转成应用对象，T 也将路径解析成对象。[V·清单][V清单-165] [V·应用][V应用-10] [T·清单][T清单-37] [R·清单][R清单] | 清单、向导导入、设置控件、运行参数四处统一类型。路径支持单选及数组，应用返回带标识的对象。应用卸载或路径失效时能重新选择，可选项留空时仍能启动。 |
| **P02** P1 | **实测** 平台字典被转成形如 `map[Windows:alt macOS:local]` 的普通字符串，设置页和启动均有同样转换。[W·清单][W清单-228] [W·命令][W命令-264] | V 按平台取值，仅路径类型展开主目录。T 明确选择 macOS。[V·清单][V清单-100] [T·清单][T清单-110] | 在清单规范化时解析一次，按当前系统取值，无对应项保持缺省。测试字符串、布尔值、目录、缺平台及文本中保留字面量 ~。 |
| **P03** P1 | **实测** 存储返回空串时启动层再次回退默认值。导入层保留的显式清空在运行时失效。[W·设置][W设置-22] [W·命令][W命令-267] | T 区分未存储和显式值，Wox 已有带存在位的读取。[T·清单][T清单-40] [W·存储][W存储-53] [W·能力][W能力-796] | 让设置层统一解析默认值，保持平台覆盖顺序。启动层只做类型转换和必填校验。测试缺失、null、空串、false、命令级覆盖扩展级同名键。 |
| **P04** P0 | **实测** 一个过时下拉值让偏好校验失败。安装入口会因此拒绝整个包，值类型错误也有同样影响。[W·设置][W设置-28] [W·安装][W安装-40] | T 分离配置缺失状态与命令加载。[T·管理][T管理-392] | 预览逐字段给出不含值的原因。可选失效项经提示后跳过，必填项阻塞受影响的命令。仍在事务中写入有效值，写库失败整批回滚，已有 Wox 值优先。 |
| **P05** P0 | **实测** openCommandPreferences 无实现。缺必填设置只展示错误，视图模式甚至已启动进程。[W·命令][W命令-135] [W·命令][W命令-264-274] [W·接口][W接口-43] | T 提供配置状态。V 的两个设置入口实际落到同一位置。[T·管理][T管理-391] [V·命令][V命令-58] [R·配置][R配置] | 启动前校验，给出打开对应设置分组的动作。保存后恢复命令、搜索词和非敏感参数。无界面命令由用户再次确认执行，避免重放副作用。 |
| **P06** P0 | **实测** 模块顶层构造 OAuth.PKCEClient 就失败，即使用户选择手填令牌路径也可能进不了首屏。[W·加载][W加载-69] [W·接口][W接口-101] | T 历史上遇到同类初始化问题。[上游修复](https://github.com/abue-ammar/tinycast/pull/1502) · [T·授权][T授权-31] [V·授权][V授权-261] | 先实现无副作用的构造、枚举和真实令牌查询，未登录返回未登录状态。授权不可用时明确拒绝。验证模块加载不弹窗，手动凭据路径可运行，不伪造授权成功。 |
| **P07** P1 | 没有浏览器授权、回调、令牌刷新所需的读写删除链路。普通调用有 30 秒超时。[W·会话][W会话-205] [W·加载][W加载-25] | V 按扩展及提供方保存令牌，T 拒绝后台发起登录。[V·令牌][V令牌-19] [T·桥接][T桥接-411] [R·授权][R授权] | 仅支持服务方允许的客户端和回调。用标准库处理 PKCE，校验 state，按会话等待、取消、超时。令牌进系统凭据库，由扩展或工具库按契约刷新。测试拒绝、超时、重启、撤销和双账号隔离。 |
| **P08** P0 | 密码与文本走相同导入路径并标记为可同步。这里能确认的是写入策略，不能由此断言实际上传或泄露。[W·设置][W设置-32] [W·设置][W设置-68] [W·同步][W同步-297] | T 将令牌和表单值分字段存放，分字段本身没有提供安全存储保证。[T·存储][T存储-8] | 在导入前说明凭据处理方式，将密码、令牌、机器路径分类。默认本机敏感存储，普通偏好保留同步。设置页二次编辑沿用同一策略。验证日志、同步记录和导出均不出现合成秘密，已有数据变更走 [W·迁移][W迁移]。 |

<a id="part-r"></a>

### R · 加载、旧版包和错误恢复

| 编号 | Wox 现状与影响 | 对照依据 | 处理建议与验收 |
| --- | --- | --- | --- |
| **R01** P1 | **实测** 旧式 ListItem 在渲染时失败，现代 List.Item 能显示。[W·接口][W接口-9] | 两边有旧版导出表。[V·别名][V别名-18] [T·导出][T导出-163] | 给已有组件、动作、样式加兼容别名，必要时转换旧参数。新旧写法应产生相同结果和回调，未实现的能力继续明确报错。 |
| **R02** P1 | **实测** 全局 _jsx 的第三参为 key 且 props 已有 children 时，真实列表变为空态。显式导入 jsx-runtime 正常。[W·加载][W加载-69-78] | V 识别经典与自动 JSX 调用形状。字符串子项与 key 仍可能有歧义。[V·加载][V加载-40] | 优先保留显式 runtime 和已验证的经典路径，仅在形状明确时适配。回归单个文本、数字、嵌套节点、Fragment、数组及带 key 的 children。[W·测试][W测试-109] |
| **R03** P1 | **实测** 没有随包提供的 @raycast/utils 会在 require 阶段失败。即使已打包，内部仍可能依赖 OAuth、Cache、表单或 Toast。[W·加载][W加载-69-81] [W·指引][W指引] | V 定向覆盖少数运行时模块。T 安装时保留随包依赖。[V·加载][V加载-67] [T·发现][T发现-210-238] | 预检清单 external 和明显的外部导入，动态依赖留到运行时分类。报出缺包、入口、ABI 或 API 缺失。先保留随包版本，验证工具库常用行为，避免自动 npm 安装和全局替换。 |
| **R04** P1 | **风险** 某些旧包带尾斜杠的依赖导入可能被 Node 标准解析拒绝。[W·加载][W加载-70] | V 只在指定导出错误后尝试回退。[V·加载][V加载-6] [V·加载][V加载-100] | 先用合成依赖复现。仅规范化已知等价且包公开允许的入口，限定扩展目录，禁止绕过 exports。测试正常路径、其他错误和越界路径均不改写。 |
| **R05** P1 | **实测** 异步视图 await 25 ms 后返回列表。启动及 1.8 秒后两次查询只有 reply ID，没有结果或加载状态。[W·加载][W加载-83] [W·渲染][W渲染-47] | T 对 async 组件单独适配，渲染器模式与 Wox 不同。[T·异步][T异步-1] | 单独追踪首个有效提交。等待期间报告 loading，处理拒绝、取消和超时。按组件实例稳定持有异步结果，避免重复触发请求。覆盖异步根、嵌套组件和普通 hooks，先定位原因再选适配方式。 |
| **R06** P1 | **实测** Action.Trash、Form.DatePicker 缺失会报 React #130，用户看不到具体缺哪一项。未知顶层代理也没有递归记录完整路径。[W·接口][W接口-24] [W·接口][W接口-102] | V 延迟到调用、构造或渲染时按完整路径报告，并排除 React 探测字段。[V·占位][V占位-1] | 区分可选动作、核心字段和未知命名空间。可选动作显示禁用原因，关键输入不能静默省略。测试缺失次要动作时主动作仍可执行，必填字段缺失时禁止错误提交。 |
| **R07** P1 | **实测** 一次查询引入不支持的回调后，下一次移除它仍返回旧错误。[W·加载][W加载-36] [W·命令][W命令-165] [W·会话][W会话-142] | V 区分视图清理与终止。Wox 也已有独立会话。[V·进程][V进程-173] [W·会话][W会话-262] | 区分输入、动作、页面和进程错误。可恢复错误只影响本次请求，致命错误提供重启命令动作。成功更新清除旧错误，旧请求不能清除新错误，重试不得重放写操作。 |
| **R08** P1 | **实测** captureException 自身抛出不支持，可能覆盖原始异常。控制台和 stderr 原文进入调试日志。[W·加载][W加载-17] [W·会话][W会话-94] [W·会话][W会话-143] | V 用本地控制台承接该接口。[V·系统][V系统-41] | 接入本地诊断，按加载、配置、渲染、回调、宿主分类。默认记录阶段、错误码、能力路径，截断并过滤敏感参数，原异常保留。测试异常上报不会再次抛错。 |

<a id="part-l"></a>

### L · 列表、网格、搜索与导航

| 编号 | Wox 现状与影响 | 对照依据 | 处理建议与验收 |
| --- | --- | --- | --- |
| **L01** P0 | **实测** 只声明 onSelectionChange 就整页报错。Wox 现有选中通知会跳过已归属插件的查询。[W·视图][W视图-88] [W·主界面][W主界面-2820] [W·选中][W选中-727] | V 的 List 和 Grid 均发送选中 ID。T 专门转发首次选择和变更。[V·列表][V列表-279] [V·网格][V网格-208] [T·选择][T选择-22] | 增加按需订阅的通用结果选中事件。验证窗口、查询、页面和行 ID 后回传原 ID。首选、鼠标、键盘、清空和切页各触发一次有效变化，详情刷新不能形成循环。 |
| **L02** P1 | **实测** selectedItemId 未映射。重排时刷新只保留索引，可能选到另一条。[W·视图][W视图-92] [W·命令][W命令-450] | V 的 List 与 Grid 对受控选择支持不一致，不能直接照搬。[V·模型][V模型-358] [V·网格][V网格-242] | 优先使用受控 ID，其次保留上次有效 ID，再回退索引。用现有 SelectedResultId 传递带会话前缀的行 ID。测试插入、删除、重排、重复 ID 和过期响应。[W·能力][W能力-1622] [W·主界面][W主界面-2759] |
| **L03** P0 | **实测** 一旦有 pagination 就拒绝整页，连第一页也不可用。[W·视图][W视图-88-92] | V 用可见范围与内容增长触发请求，TS 再用进行中的 Promise 防重。[V·滚动][V滚动-52] [V·滚屏][V滚屏-36] [V·分页][V分页-10] | 复用滚动几何，先支持显式加载更多，再补近底自动加载。按页面和搜索代次去重。测首屏不足、网格同行追加、无增长、失败重试及换词后旧请求返回。[W·滚动][W滚动-20] |
| **L04** P1 | **实测** searchText 没有回写到查询。回调只按字符串去重，慢回调还可能堵住后续输入。[W·视图][W视图-92-99] [W·视图][W视图-142] [W·加载][W加载-125] | V 按每次编辑递增序号，节流期间也拒绝旧值。[V·输入][V输入-236] | 每页维护输入序号，合并未发编辑，抑制程序回写造成的重复通知。保留触发词、筛选及上下文。快速输入后旧回写不应覆盖新词，程序清空不能触发循环。[W·桥接][W桥接-62] |
| **L05** P1 | 有 onSearchTextChange 且未设置 filtering 时，当前默认关闭本地过滤。开启时只做分词包含，未做模糊排序。[W·视图][W视图-111] | V 对标题、副标题和关键词赋权，但明确未处理 keepSectionOrder。[V·列表][V列表-12] [V·模型][V模型-348] [R·列表][R列表] | 先按契约区分本地过滤、扩展自行过滤和保留分组顺序，再复用 Wox 模糊匹配。覆盖缩写、中文、关键词、跨组排序和服务端已过滤结果。[W·搜索][W搜索-109] |
| **L06** P1 | **实测** 未传 refinement 时首屏有默认选项，Node 端未调用 onChange。所有页共享 raycast.dropdown 和上次值，存在串值风险。[W·视图][W视图-94] [W·视图][W视图-142] | T 仅给非受控菜单补首次通知，并按节点保存。[T·管理][T管理-774] | 先验证完整 UI 是否回送默认值，再统一初始通知。区分受控值、持久值、默认值和首项。按命令与稳定控件身份分区，返回上一页不串值，旧持久项失效时可回退。 |
| **L07** P1 | 下拉菜单被压成一维选项，缺少分组、菜单内检索和异步候选更新。[W·视图][W视图-94] | V 的模型保留更多下拉字段，表单也能发送独立搜索事件。[V·模型][V模型-221] [V·表单][V表单-131] | 扩展通用筛选控件的可选分组和搜索事件，保持 Wox 热键避让逻辑。验收同名异值、异步更新、选项被移除，搜索菜单时不改变主查询。[W·命令][W命令-357] |
| **L08** P1 | **实测** List → Detail → 返回，原组件的挂载计数从 1 变成 2。Action.Push 也未调用 onPush。[W·加载][W加载-57] [W·接口][W接口-34] | V 挂载整栈，原生端只更新需要的页面。T 保存搜索位置。[V·导航][V导航-28] [V·页面][V页面-188] [T·搜索][T搜索-9] [T·组件][T组件-453] | 保留 React 页面实例，仅映射顶页。按页保存选中、滚动、筛选和搜索，统一 Esc、Back、popToRoot 和生命周期回调。隐藏页不能抢焦点或执行动作，真正出栈只清理一次。 |
| **L09** P1 | **实测** 字符串 tag 丢失，对象 text 显示 [object Object]。日期、着色和标签语义缺失。[W·视图][W视图-120] | V 分别解包字符串和对象，保留颜色及标签。[V·模型][V模型-541] | 先统一把联合类型解析成可读值，再映射 Wox 尾部样式。测试 0、空串、日期、图标加文字、颜色和工具提示的顺序及异步更新。[W·测试][W测试-154] |
| **L10** P1 | 详情元数据拼入 Markdown，丢失标签组标题、分隔、颜色和交互。特殊符号可能改变排版。[W·视图][W视图-34] | T 单独渲染标签、链接和分隔。V 有独立元数据类型。[T·详情][T详情-68] [V·模型][V模型-252] [R·详情][R详情] | 优先保证纯文本、链接和标签语义，转义展示内容，区分链接目标与文本。有交互时映射为独立动作。测试方括号、换行、空值、带括号的 URL 和标签点击。 |
| **L11** P1 | Grid 主要接收列数和宽高比，内容走图标解析。纯色块、fit、分区布局可能丢失。[W·视图][W视图-16] [W·视图][W视图-102] | V 在模型中区分布局和颜色内容。[V·模型][V模型-381] [V·模型][V模型-520] [R·网格][R网格] | 为通用网格补可选色块、裁切和分区属性，不支持时给可读色值。用长图、透明图、两种比例和无标题色板测试选中及预览。 |
| **L12** P2 | 符号图标只有少数映射，其他回退为同一图标。对象的 mask、tint 未保留。[W·命令][W命令-391] [W·视图][W视图-16] | V 在图像模型保留着色和遮罩。[V·模型][V模型-476] [R·图像][R图像] | 扩充语义图标到 Wox 目录的映射，分别处理主题图、固定品牌色、文件图标与 emoji。未知图标仍可读，测试浅深色、圆形遮罩和带 emoji 的真实路径。 |

<a id="part-f"></a>

### F · 表单、校验与草稿

| 编号 | Wox 现状与影响 | 对照依据 | 处理建议与验收 |
| --- | --- | --- | --- |
| **F01** P0 | **实测** 静态表单可用，增加任一 onChange、onFocus、onBlur 会拒绝带提交动作的表单。[W·视图][W视图-46] | V 按字段发送值和焦点变化，T 用受控字段解码事件。[V·表单][V表单-78] [T·组件][T组件-291] | 给现有表单增加按需事件。以字段 ID 对齐值和焦点，支持依赖输入动态增删字段。测试异步联动、受控回写和中文输入法组合期间光标不跳。 |
| **F02** P1 | 提交动作映射为一次性表单，当前 UI 在处理结果前就关表单，字段 error 也没有回传。[W·表单][W表单-343] [W·视图][W视图-47] | V 合并字段状态，T 显示字段错误。[V·表单][V表单-151] [T·表单][T表单-125] [R·表单][R表单] | 增加可保持打开的提交结果，等待异步校验，错误贴到对应字段，保留值与焦点。测试连续 Enter 只提交一次，失败可改正，成功或明确退栈才关闭。 |
| **F03** P1 | **实测** DatePicker 创建时失败。当前提交仅恢复 checkbox 布尔值。[W·接口][W接口-24-27] [W·视图][W视图-65] | V 显式标记并恢复 Date，T 有日期控件。[V·日期][V日期-12] [T·表单][T表单-152] | 区分日期和日期时间，桥接层标记类型，JS 端还原 Date 或空值。测试清空、跨时区与夏令时边界，日期不偏移。 |
| **F04** P1 | FilePicker、TagPicker 没有组件或数组提交路径。[W·接口][W接口-24-27] [W·视图][W视图-47-74] | T 两者有原生控件。V 文件值走数组，但 TagPicker 在反序列化时丢弃。[T·表单][T表单-137] [V·表单][V表单-111] [V·模型][V模型-1190] | 先复用现有路径控件，按契约始终返回数组，再增加多选、目录限制和标签增删。测试单选、多选、取消、空数组与含逗号的路径。[W·表单][W表单-473] |
| **F05** P1 | 没有映射 storeValue、恢复草稿和前次表单值。[W·视图][W视图-46-76] [W·加载][W加载-83-90] | T 把表单值按命令存储。V 提交代码会跳过 storeValue 为 false 的字段，需避免沿用。[T·桥接][T桥接-342] [V·表单][V表单-225] [R·表单][R表单] | 区分本次提交、成功后记忆和未提交草稿。禁止记忆仍应正常提交。按命令和字段隔离，默认不存密码。测试退出再开、取消、字段改名和清空记忆。 |
| **F06** P1 | Description 和 Separator 被过滤，根 Form 需经动作打开，缺少插件可调用的 focus/reset。[W·视图][W视图-46-57] [W·视图][W视图-102-107] [W·渲染][W渲染-17] | T 呈现说明和焦点。V 的焦点句柄仍有空实现。[T·表单][T表单-48] [V·焦点][V焦点-10] | 根表单允许直达输入，保留说明、分区、焦点顺序和次级动作。通过明确的字段句柄请求聚焦或重置。测试无提交动作的说明页、动态字段和返回后焦点恢复。 |

<a id="part-a"></a>

### A · 动作、快捷键与反馈

| 编号 | Wox 现状与影响 | 对照依据 | 处理建议与验收 |
| --- | --- | --- | --- |
| **A01** P0 | **实测** 空列表的 EmptyView 有“创建”动作，输出却是零动作。行和根同时有面板时则直接合并。[W·视图][W视图-130] | V 优先选行或空态面板，缺失时才使用根面板。[V·列表][V列表-85] [V·列表][V列表-258] | 为有行、空态、加载态分别确定面板和默认动作，保留空态图标。测试空库可创建首条数据，根与行快捷键重复时只执行预期动作。 |
| **A02** P1 | Submenu 展平后，只有打开或搜索时才生成的选项永远不会出现，分区和返回层级丢失。[W·接口][W接口-27] [W·视图][W视图-59] | V 在打开与检索子菜单时发送事件。[V·菜单][V菜单-7] [R·面板][R面板] | 给通用动作面板补层级和局部搜索，按需请求子项。测试两级菜单、异步生成、Esc 返回和切换选中行。隐藏层快捷键不能触发。 |
| **A03** P1 | **实测** 复制会调用宿主却跳过 onCopy。打开类动作也未调用 onOpen。当前 Copy 没有成功返回值，宿主写失败可能只记录日志。[W·接口][W接口-32] [W·桥接][W桥接-49] [W·能力][W能力-1636] | T 等待系统效果后回调，V 的复制和粘贴未等待完成。[T·组件][T组件-377] [V·动作][V动作-159] [R·动作][R动作] | 使用可返回错误的内部写入能力，保留现有公开签名。成功后附原参数回调一次，失败不回调。验证依赖 onCopy 更新最近记录的行为和写失败路径。 |
| **A04** P0 | **实测** Action.Paste 可见但执行时报错。Clipboard.paste 也直接拒绝。[W·接口][W接口-37] [W·接口][W接口-50] | T 先取得粘贴目标，V 交给系统服务。[T·桥接][T桥接-213] [V·剪贴后端][V剪贴后端-13] | 先桥接 Wox 现有 Paste，核对权限、目标窗口和切焦结果。成功后再 onPaste，失败明确给出手动粘贴选项。测试两个窗口、目标退出、拒绝权限及禁用后迟到的请求。[W·粘贴][W粘贴-44] |
| **A05** P0 | **实测** Action.Open 忽略 application，直接 open 指定应用则拒绝。可能把文件交给错误程序。[W·接口][W接口-32-35] [W·接口][W接口-59] [W·桥接][W桥接-54] | T 传递应用并提供选择器，V 有 OpenWith 子菜单。[T·导出][T导出-30] [T·桥接][T桥接-452] [V·动作][V动作-213] [R·动作][R动作] | 统一处理目标、应用名称和应用对象，区分默认打开、指定程序、交互选择。缺指定程序时提示重新选择，不能静默退回默认。测试取消时没有 onOpen。 |
| **A06** P1 | Trash、OpenWith 等缺失可能令整页无法渲染。普通动作丢失 destructive 样式。[W·接口][W接口-31] [W·视图][W视图-59-76] | V 实现 Trash 回调，T 交给系统废纸篓。[V·动作][V动作-257] [T·桥接][T桥接-461] | 先让次要动作可独立禁用，再接入系统回收站和危险操作提示。测试取消、部分失败、回收站不可用时不永久删除，回调只反映真实结果。 |
| **A07** P1 | CreateQuicklink 可显示但点击失败，其他创建型动作甚至无定义。[W·接口][W接口-37] | V 将 Quicklink 送进原生创建流程，PickDate、ToggleQuickLook 和 CreateSnippet 仍返回空。T 的部分动作明确拒绝。[V·动作][V动作-355] [V·构建][V构建-15] [V·动作][V动作-401] [T·导出][T导出-42] | 优先复用 Wox 网址模板校验和编辑页，展示变量转换结果。保存、取消、重复名、未知变量分别测试。片段及预览独立评估，不做空成功。[W·网址][W网址-30] |
| **A08** P1 | Keyboard.Shortcut.Common 仅四项。非 macOS 将 cmd 和 ctrl 都转为 Ctrl，可能碰撞。[W·接口][W接口-97] [W·视图][W视图-30] | V 和 T 都维护常用快捷键集合，内部表示不同。[V·键盘][V键盘-93] [T·导出][T导出-54] [R·键盘][R键盘] | 先规范化语义快捷键，再按平台生成组合。与动作、筛选、系统保留键统一查重。测试方向键、特殊键、重复组合和键盘提示与执行一致。[W·命令][W命令-370] |
| **A09** P1 | **实测** 进度 Toast 改标题、状态、调用 hide 后，桥接层只收到初始通知。主次操作和 HUD 也未独立处理。[W·接口][W接口-61] [W·桥接][W桥接-58] | V 和 T 都有可更新通知和回调标识。[V·通知][V通知-59] [T·系统][T系统-252] [R·反馈][R反馈] | 引入通知 ID 与更新、隐藏、操作事件。区分进度、成功、失败及短暂 HUD。测试失败后重试、并发通知、命令退出清理和无界面命令的最终反馈。 |
| **A10** P1 | confirmAlert 只在结果动作期间工作。初始化或无界面调用没有 actionResultID，会得到 false，易与用户主动取消混淆。[W·确认][W确认-18] [W·会话][W会话-231] | V 通过 UI 服务请求确认，保留动作样式。[V·确认][V确认-55] [R·确认][R确认] | 保留已有行内确认，前台无行场景使用窗口级确认，后台禁止弹窗并返回明确原因。测试超时暂停、离开取消、双窗口隔离和只触发一次对应回调。 |

<a id="part-s"></a>

### S · 前台应用、剪贴板与系统集成

| 编号 | Wox 现状与影响 | 对照依据 | 处理建议与验收 |
| --- | --- | --- | --- |
| **S01** P1 | **实测** getFrontmostApplication 不支持。当前生成的元数据也没有声明需要原窗口信息。[W·清单][W清单-163] [W·接口][W接口-43] | T 优先用呼出前应用，V 转换应用标识。[T·桥接][T桥接-484] [V·系统][V系统-12] | 使用 Wox 已记录的外部窗口快照，按需声明查询环境，按 PID 和窗口 ID 解析应用。验证弹窗后读到原应用、目标退出和多窗口隔离。[W·窗口][W窗口-157] [W·环境][W环境-360] |
| **S02** P1 | 没有 getApplications 和 getDefaultApplication 的宿主分支，使用应用筛选的命令无法运行。[W·桥接][W桥接-37] | V 和 T 均区分枚举、默认处理程序与前台应用。[V·系统][V系统-12] [T·桥接][T桥接-475] [R·系统][R系统] | 复用应用索引，补系统按文件或 URL 查处理程序的窄接口。与 appPicker 共用返回类型。测试同名应用、无默认程序及不同平台标识缺失。 |
| **S03** P1 | getSelectedText 在调用时取当前选区，Wox 自身编辑器可能优先。文件选区的路径未返回，缺 getSelectedFinderItems。[W·桥接][W桥接-64] [W·选区][W选区-25] | T 对 Finder 有专用路径，V 的同名函数明确抛错。[T·桥接][T桥接-490] [V·系统][V系统-46] | 优先使用本次选择查询的快照，必要时经授权从原应用取值。文本和文件分别验证类型，文件返回路径对象数组。测试搜索框有选区、原应用无选区、多文件和不支持的桌面环境。 |
| **S04** P0 | **实测** concealed 选项在 copy 消息中消失。请求历史偏移 3 与读当前值发出的消息相同。未测系统历史是否实际留存。[W·接口][W接口-50] [W·桥接][W桥接-49-54] | V 映射 concealed 和 transient，但也注明未支持 offset。[V·剪贴板][V剪贴板-5] [V·剪贴内容][V剪贴内容-80] [R·剪贴板][R剪贴板] | 传递敏感标志，在本机历史捕获和平台剪贴板两端验证。不能满足时明确拒绝该模式。历史读取单独授权，未支持的偏移应报错，避免返回错误内容。 |
| **S05** P1 | **实测** 仅含 file 的复制失败。HTML 加文本会只剩文本，读取只有文本，没有 clear。[W·接口][W接口-50] [W·桥接][W桥接-50] | V 在两端转换文件 URI 与 HTML。T 支持文件与清空。[V·剪贴内容][V剪贴内容-12] [V·剪贴后端][V剪贴后端-23] [T·桥接][T桥接-213-253] | 建立文本、文件、HTML 的显式类型转换，优先接通 Wox 已有的文件读写。测试 Unicode 路径、文件 URI、HTML 加纯文本、清空与格式不支持。[W·剪贴板][W剪贴板-333] |
| **S06** P1 | **实测** BrowserExtension.getTabs 抛错。Wox 实际已有浏览器接入，但当前快照未提供完整标题和活跃态。[W·接口][W接口-103] [W·浏览器][W浏览器-534] | V 通过浏览器服务取得标签，getContent 仍未实现。[V·浏览][V浏览-6] [V·标签页][V标签页-13] [R·浏览器][R浏览器] | 通过通用只读能力接入，核验连接、授权、浏览器和窗口身份。补齐标题和活跃字段后再宣告支持。网页内容独立授权。测试断连、多个浏览器、同 URL 多窗口。 |
| **S07** P2 | WindowManagement 不在当前接口中。[W·接口][W接口-97-111] | V 有窗口转换文件，但当前兼容入口未导出，尺寸也有零值占位。[V·窗口][V窗口-32] [V·导出][V导出-8] [R·窗口][R窗口] | 先做可靠的只读活动窗口查询，移动和调整大小另行按平台评估。验证负坐标、混合 DPI、跨屏切换与桌面权限，不能用假尺寸冒充有效数据。 |

<a id="part-c"></a>

### C · 跨命令工作流、后台与平台能力

| 编号 | Wox 现状与影响 | 对照依据 | 处理建议与验收 |
| --- | --- | --- | --- |
| **C01** P1 | **实测** launchCommand 报错。打开另一命令继续处理或无界面命令跳转到视图的流程中断。[W·加载][W加载-79] [W·命令][W命令-225] | V 实际导出的是可用实现，按目标查找。TS 未发 fallbackText，服务端未传启动类型。T 转发这些参数。[V·导出][V导出-41] [V·启动][V启动-50] [V·命令][V命令-13] [T·桥接][T桥接-496] | 先支持同扩展，再扩到明确安装且启用的目标。统一传入 arguments、launchContext、launchType、fallbackText。应答后再切换会话，避免调用者等待自己退出。测试循环启动、关闭中调用和同名不同作者。[R·启动][R启动] |
| **C02** P1 | **实测** owner 和 author 不同时，生成的配置只有 author，运行环境把它当成 ownerOrAuthorName。且启动类型固定，普通搜索词总被当作 fallbackText。[W·命令][W命令-289] [W·接口][W接口-43-49] [W·加载][W加载-83-85] | V 在跨命令解析中使用所有者或作者字段。Raycast 明确 owner 优先。[V·启动][V启动-54] [R·环境][R环境] | 复用创建插件 ID 时的所有者规则。构造唯一的启动参数对象，同步供环境和组件读取，明确区分普通搜索、参数与回退启动。测试组织所有的插件和普通作者插件。[W·清单][W清单-114] |
| **C03** P1 | 备份含深链字段。当前适配未声明 Wox 深链能力，已有链接不能直接路由到迁移后的命令。[W·备份][W备份-76] [W·快捷][W快捷-58] [W·清单][W清单-163] | Raycast 深链可带参数、上下文和启动类型。Wox 已有按插件 ID 分发接口。[R·链接][R链接] [W·能力][W能力-909] [W·链接][W链接-2605] | 只将能明确解析并匹配已安装目标的命令链接转换为 Wox 路由。严格校验参数和编码，敏感动作需确认。保留未知链接和原协议归属，测试畸形链接不执行。 |
| **C04** P1 | **风险** 同窗口复用主要看命令名，后续请求只发搜索词和筛选。未来携带新参数再次直达同一命令可能仍用旧 props。[W·命令][W命令-112] | T 将启动参数和上下文分别传递。[T·桥接][T桥接-496] | 为显式启动分配新调用身份，区分用户继续编辑与重新运行。输入变化保留 React 状态，换参数或上下文重建对应页。测试多次运行同名命令和单文本参数的既有语义。 |
| **C05** P1 | 没有 updateCommandMetadata。后台更新的状态无法显示在下次搜索的副标题中。[W·命令][W命令-251] [W·桥接][W桥接-49-70] | V 更新或清除副标题后触发条目刷新，T 有命令元数据存储。[V·命令][V命令-68] [T·桥接][T桥接-514] [T·管理][T管理-169] | 将动态副标题和清单描述分开管理，按安装身份与命令名保存。更新或清空后只刷新相关索引，卸载清理。测试重启后状态和恢复默认值。[R·启动][R启动] |
| **C06** P1 | **实测** 有 interval 的 no-view 命令被过滤，连手动运行也不可用。[W·清单][W清单-126-135] | V 校验周期并跳过禁用或未完成的任务。T 首次手动运行后才激活调度。[V·清单][V清单-235] [V·调度][V调度-93] [T·管理][T管理-413] | 先开放手动执行，再由用户开启后台刷新。复用 CreateAlarm 与 RunAlarm，按命令防重入。持久周期最短 30 秒，更短周期明确只在运行期间生效。测试慢任务、缺配置、重启、禁用与卸载。[W·闹钟][W闹钟-10] [W·契约][W契约-27] [W·调度][W调度-458] |
| **C07** P2 | **实测** menu-bar 被过滤，无对应常驻入口。[W·清单][W清单-126-135] [W·视图][W视图-88-92] | T 保留菜单快照，打开时重载，关闭后释放。V 的 MenuBarExtra 是占位。[T·介绍][T介绍-35] [V·占位][V占位-30] [R·菜单栏][R菜单栏] | 先向用户解释模式限制，再评估显式启用的托盘或菜单栏适配。快照和可执行回调分开，打开后重新绑定。测试刷新、休眠恢复、关闭与卸载，无需默认常驻 Node。 |
| **C08** P2 | environment.canAccess 为固定集合，raycastVersion 固定为 1.0.0。配置、权限及连接变化不会改变结果。[W·接口][W接口-43-49] [W·接口][W接口-103] | T 的 canAccess 固定为 false。V 的兼容入口将 AI 导出为占位。两者都不足以证明 AI 可用。[T·系统][T系统-159] [T·导出][T导出-80] [V·导出][V导出-59] [R·环境][R环境] | 建立能力表，关联实现、平台、权限和连接状态。只能在真实可用时报告支持。AI 单列为需用户选定服务和授权的可选能力。测试未授权时走插件回退，不能伪装高版本来绕开探测。 |

<a id="part-d"></a>

### D · 状态持久化、并发与运行稳定性

| 编号 | Wox 现状与影响 | 对照依据 | 处理建议与验收 |
| --- | --- | --- | --- |
| **D01** P0 | **实测** 两个独立缓存实例先读同一空命名空间，分别写入 a、b，重新打开只剩 b。原子替换文件无法合并旧快照。[W·缓存][W缓存-6] [W·缓存][W缓存-29] | T 给宿主发送按键增量。此设计可参考，尚未证明其跨进程一致性。[T·系统][T系统-51] [T·系统][T系统-109] [T·桥接][T桥接-322] | 保持同步 Cache 接口，使用进程间安全的按键事务，或在同一命名空间锁内重读并提交。写成功后再通知。测试两窗口和后台写不同键、同键冲突、异常退出及写失败。 |
| **D02** P1 | 同进程订阅已有支持，跨进程不会看到后续写入，长期不重启的视图可能读到旧内容。[W·缓存][W缓存-6-26] [W·缓存][W缓存-59] | T 将订阅与命名空间关联。[T·系统][T系统-98] [R·缓存][R缓存] | 宿主按插件和命名空间转发版本变化，接收方重读并去重，自写不重复通知。验收前台视图感知后台更新、取消订阅、clear 静默选项和命令退出清理。 |
| **D03** P1 | 只读取 namespace，未执行 capacity 限制或淘汰策略。整份 JSON 会持续重写。[W·缓存][W缓存-9] [W·缓存][W缓存-46] | V 实现容量和最近最少使用淘汰，还有额外期限能力。[V·缓存][V缓存-110] [R·缓存][R缓存] | 先匹配 Raycast 容量和淘汰契约，按字节计量，单条过大应失败。测试多字节值、替换同键、读取后淘汰顺序和磁盘写失败。无需默认引入额外期限语义。 |
| **D04** P1 | supportPath 与 Cache 共用可清理目录。**风险** 插件把持久文件放在这里时，清理缓存可能影响业务数据。[W·命令][W命令-299] [W·接口][W接口-91] | Raycast 将 supportPath 作为扩展文件目录。T 的升级设计分离程序和用户状态。[R·环境][R环境] [T·管理][T管理-323] | 分开可清缓存、长期文件和程序目录。升级时明确旧文件归属，保留未知用户文件，按迁移规范处理旧路径。测试清缓存、升级、回滚、保留数据卸载。[W·迁移][W迁移] |
| **D05** P1 | LocalStorage 已本地化并有锁，但所有键共用一个最大 2 MiB 的 JSON。导入偏好也不等于恢复旧状态。[W·桥接][W桥接-70] [W·指引][W指引] | V 按命名空间逐键读写，R 强调扩展内共享及本地存储语义。[V·存储][V存储-13] [R·存储][R存储] | 显式说明哪些数据需要重建，避免读取其他应用私有数据库。先验证存储保护和配额错误，再评估按键事务。测试同扩展跨命令可见、不同扩展隔离、重启、容量超限和旧数据迁移。 |
| **D06** P1 | **风险** 扩展级 queryMu 覆盖启动、调用及加载等待。一个窗口慢，其他窗口也可能排队。[W·命令][W命令-87] [W·命令][W命令-150] [W·会话][W会话-166] | V 以会话标识管理 Worker 及清理。Wox 已有独立命令进程。[V·进程][V进程-169] [W·会话][W会话-60-94] | 先用两个窗口加可控阻塞验证，再将串行范围缩到所属会话。等待 I/O 时释放全局锁。验证慢窗口取消、并行查询、设置变化及卸载，旧响应不能更新新窗口。 |
| **D07** P1 | **风险** 运行时发送完整快照，单帧超过 8 MiB 会触发读取失败。稳定列表哪怕只改一行也逐行更新。[W·加载][W加载-40] [W·会话][W会话-114] [W·命令][W命令-438] | V 延迟挂载邻近行的动作并处理等待状态。[V·列表][V列表-100] [V·输入][V输入-306] | 先限制内联大图、明确超限提示并只更新变化行。测量后再决定增量帧和延迟动作。用合成大列表测试仅改末行、快速换行回车、超限恢复，不能执行旧行动作。 |
| **D08** P1 | **风险** 无界面函数返回后宿主立即结束会话。未等待的宿主写入、通知或命令跳转可能与退出竞争。[W·命令][W命令-306] [W·加载][W加载-25] [W·加载][W加载-83-85] | V 区分命令生命周期，T 的部分宿主写入不等待应答，不能据此认定写成功。[V·进程][V进程-189] [T·系统][T系统-109] | 仅对已发出的关键宿主请求设有界收尾期，保留主动取消和强制退出。用延迟应答验证已等待和未等待请求、失败提示、禁用中止，无界面命令不能变成常驻服务。 |

## 建议的实现边界

1. **在现有清单和导入层建立同一个命令清单。** 每条记录包含来源身份、安装身份、命令名、模式、启用状态、平台、缺失条件、原因和可采取的动作。发现、向导、设置、快捷键和执行共用它。包级安全检查保持严格，命令级可用性可以不同。预览阶段不写设置、不运行扩展。
2. **保留 Node 与 Go 分工。** Node 持有 React 树、组件实例、回调、原始 ID 和页面栈。Go 处理安装、配置、系统授权、窗口和生命周期。宿主增加通用的选中变化、接近末尾、表单编辑和分层动作事件，UI 无需引用 Raycast 的组件类型。未订阅的插件保持原行为。
3. **让每次交互都有明确归属。** 使用已有会话 ID 与查询 ID，加页面和输入序号。切页、换词、卸载时丢弃过期事件。等待宿主应答的队列不能阻塞该应答本身，长时间用户操作有单独取消机制。确认、粘贴、跨命令启动和授权尤其需要核对所有者。[W·加载][W加载-125] [W·确认][W确认-18-38] [W·会话][W会话-205-252]
4. **按数据用途决定生命周期。** 同步偏好、本地凭据、长期文件、临时缓存、界面记忆分别管理。保留现有安装回滚和已有设置优先规则。修改已持久化字段时，使用有序、幂等的 [W·迁移][W迁移]，处理本地专用标记与同步日志。用户主动导入与升级旧版 Wox 数据分别处理。

## 本机验证记录

基线为 macOS arm64、Go 1.26.5、Node 26.3.1。用临时 Go overlay 调用真实 Parse、importedPreferences 和 launchConfig，其中设置读取用返回空串的替身。用仓库现有 esbuild 将 host.cjs 按生产模式打包到临时目录，逐个进程加载合成 CommonJS 命令，经标准输入输出发送 launch、query、action 请求。宿主效果由记录方法和参数的替身应答。另用两个独立的 createCache 实例读写同一临时目录。

没有读取真实插件、用户备份或个人配置。以下结果验证了解析、运行时和消息内容。未验证 Wox 原生界面、系统焦点、剪贴板历史、真实账户或跨平台端到端行为。临时探针未加入常规测试。已有的 [W·测试][W测试-50] 可作为后续编写合成回归测试的起点。

| 合成输入或操作 | 本次观察 | 关联项 |
| --- | --- | --- |
| 两个 view 命令，均有构建文件 | 基线返回 2 条。第二条加可选 appPicker 或 directory，或仅缺第二个 JS，均返回 0 条并报错 | M01、P01 |
| 两条有效命令，第二条的可选下拉设置在旧备份中取值已被移除 | 清单解析返回 2 条，导入校验却返回选项不可用错误 | P04 |
| 仅改变第二条的模式或标记 | menu-bar、带 1m 周期的 no-view、默认禁用分别只剩 1 条 | M08、C06、C07 |
| owner 与 author 不同，设置为空，另有按平台的默认值 | 启动配置传 author，空串回退到非空默认值，平台字典变成字符串 | P02、P03、C02 |
| 现代 List、静态 Form、普通复制 | 列表和表单有结果，复制产生预期的 copy 消息，作为阳性对照 | A03、F01 |
| 选中、分页、表单实时回调、日期组件 | 前三者明确报不支持，日期组件报 React #130 | L01、L03、F01、F03 |
| 全局 _jsx 和显式 jsx-runtime 传相同 children 与 key | 全局入口返回空态，显式导入入口返回真实行 | R02 |
| 旧 ListItem、缺少随包 utils、模块顶层创建 PKCE 客户端 | 分别在渲染、模块加载或初始化时报错 | R01、R03、P06 |
| 异步根组件、可消除的映射错误、捕获异常 | 异步根没有返回快照，映射错误在下一次查询仍存在，异常捕获 API 再次抛错 | R05、R07、R08 |
| 设受控搜索值和选中 ID，另测非受控下拉默认值 | 消息未带受控输入和选中指令，下拉只有默认值，没有首次回调。完整 UI 是否回送仍待测 | L02、L04、L06 |
| 详情往返、空态操作、根和行各有动作 | 列表重新挂载，onPush 未发送预期通知，空态动作缺失，根与行动作同时出现 | L08、A01 |
| 字符串标签、对象文本、对象标签 | 分别丢失、显示 [object Object]、正常显示 | L09 |
| 复制后回调发通知，指定应用打开，粘贴，可选 Trash | 仅发 copy，open 只有目标，粘贴点击失败，Trash 令整页报 React #130 | A03–A06 |
| 进度 Toast 后改标题再隐藏、保密复制、读 offset 3、文件复制 | 仅一次通知，复制消息没有保密位，读取参数为空，文件复制拒绝 | A09、S04、S05 |
| 打开命令设置、获取前台应用、读取浏览器标签、启动另一命令 | 都在运行时报告未支持 | P05、S01、S06、C01 |
| 两份独立缓存先初始化，按顺序写 a 和 b，再用第三份重读 | a 为 undefined，b 为 2。此处模拟独立快照，未做真实多进程压力测试 | D01 |

## 如何判断迁移真的成功

以**原来在用的命令**为统计单位。每个系统、Wox 版本、扩展版本分别记录，保留原始分母。没有证据时记为未验证。对一个含十条命令的扩展，不能用其中一条能打开推断其余九条可用。

| 阶段 | 通过条件 | 必须保留的失败信息 |
| --- | --- | --- |
| 找到并识别 | 备份与本地包身份匹配，列出所有原始命令 | 缺包、版本差异、平台限制、禁用和缺入口分别记录 |
| 导入并能找到 | 已选择的命令安装成功，可通过新旧入口定位同一目标 | 未选择、冲突、安装失败和待配置分开记录 |
| 首次使用 | 配置及授权后，视图得到有效结果或可操作的空态，无界面命令得到明确完成信号 | 初始化异常、超时、未授权和无法渲染 |
| 完成任务 | 选中、输入、翻页、导航后，目标应用或数据确实按预期变化，回调只触发一次 | 不支持、用户取消、宿主失败、错误目标和无效果 |
| 再次使用 | 重启、升级、断连重连或多窗口后，入口、持久状态和权限行为仍正确 | 丢状态、串账号、重复写入、旧会话回调 |

常规测试用仓库自有的合成命令和可控宿主。真实兼容性反馈独立记录，只收集必要的公开标识、平台版本、失败阶段与脱敏原因。不要自动执行用户的无界面命令来测成功率，也不要把第三方安装目录或个人配置接入构建和回归测试。

[R表单]: https://developers.raycast.com/api-reference/user-interface/form
[R菜单栏]: https://developers.raycast.com/api-reference/menu-bar-commands
[R窗口]: https://developers.raycast.com/api-reference/window-management
[R存储]: https://developers.raycast.com/api-reference/storage
[R动作]: https://developers.raycast.com/api-reference/user-interface/actions
[R反馈]: https://developers.raycast.com/api-reference/feedback/toast
[R环境]: https://developers.raycast.com/api-reference/environment
[R缓存]: https://developers.raycast.com/api-reference/cache
[R剪贴板]: https://developers.raycast.com/api-reference/clipboard
[R键盘]: https://developers.raycast.com/api-reference/keyboard
[R链接]: https://developers.raycast.com/information/lifecycle/deeplinks
[R列表]: https://developers.raycast.com/api-reference/user-interface/list
[R浏览器]: https://developers.raycast.com/api-reference/browser-extension
[R面板]: https://developers.raycast.com/api-reference/user-interface/action-panel
[R配置]: https://developers.raycast.com/api-reference/preferences
[R启动]: https://developers.raycast.com/api-reference/command
[R清单]: https://developers.raycast.com/information/manifest
[R确认]: https://developers.raycast.com/api-reference/feedback/alert
[R授权]: https://developers.raycast.com/api-reference/oauth
[R图像]: https://developers.raycast.com/api-reference/user-interface/icons-and-images
[R网格]: https://developers.raycast.com/api-reference/user-interface/grid
[R系统]: https://developers.raycast.com/api-reference/utilities
[R详情]: https://developers.raycast.com/api-reference/user-interface/detail
[T安装-8]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/website/content/docs/extensions/installing.md#L8-L29
[T表单-125]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/UI/ExtensionFormView.swift#L125-L150
[T表单-137]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/UI/ExtensionFormView.swift#L137-L167
[T表单-152]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/UI/ExtensionFormView.swift#L152-L159
[T表单-48]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/UI/ExtensionFormView.swift#L48-L105
[T存储-8]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionStorage.swift#L8-L18
[T导出-163]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/index.js#L163-L190
[T导出-30]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/index.js#L30-L39
[T导出-42]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/index.js#L42-L46
[T导出-54]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/index.js#L54-L78
[T导出-80]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/index.js#L80-L91
[T发现-104]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionCatalog.swift#L104-L114
[T发现-210]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionCatalog.swift#L210-L235
[T发现-210-238]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionCatalog.swift#L210-L238
[T发现-266]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionCatalog.swift#L266-L290
[T管理-147]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L147-L154
[T管理-156]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L156-L187
[T管理-169]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L169-L187
[T管理-221]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L221-L224
[T管理-294]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L294-L330
[T管理-323]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L323-L330
[T管理-391]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L391-L407
[T管理-392]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L392-L407
[T管理-402]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L402-L407
[T管理-413]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L413-L421
[T管理-774]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionManager.swift#L774-L806
[T介绍-35]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/website/content/docs/extensions/index.md#L35-L47
[T桥接-213]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L213-L237
[T桥接-213-253]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L213-L253
[T桥接-322]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L322-L338
[T桥接-342]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L342-L352
[T桥接-411]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L411-L444
[T桥接-452]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L452-L464
[T桥接-461]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L461-L475
[T桥接-475]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L475-L489
[T桥接-484]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L484-L490
[T桥接-490]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L490-L495
[T桥接-496]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L496-L512
[T桥接-514]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Service/ExtensionHostBridge.swift#L514-L518
[T清单-110]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Model/ExtensionManifest.swift#L110-L123
[T清单-37]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Model/ExtensionManifest.swift#L37-L67
[T清单-40]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Model/ExtensionManifest.swift#L40-L49
[T实测-8]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/website/content/docs/extensions/compatibility.md#L8-L12
[T授权-31]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/oauth.js#L31-L75
[T搜索-9]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/Model/ExtensionSearchState.swift#L9-L36
[T系统-109]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/system.js#L109-L120
[T系统-159]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/system.js#L159-L168
[T系统-252]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/system.js#L252-L345
[T系统-51]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/system.js#L51-L68
[T系统-98]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/system.js#L98-L126
[T详情-68]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/UI/ExtensionDetailView.swift#L68-L131
[T选择-22]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Tinycast/Features/Extensions/UI/ExtensionSelectionForwarder.swift#L22-L35
[T异步-1]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/async-component.js#L1-L35
[T组件-291]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/components.js#L291-L316
[T组件-377]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/components.js#L377-L429
[T组件-453]: https://github.com/abue-ammar/tinycast/blob/v0.22.0/Scripts/raycast-runtime/src/api/components.js#L453-L465
[V标签页-13]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/api/ext-browser-extension-service.hpp#L13-L34
[V表单-111]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-form-model.cpp#L111-L128
[V表单-131]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-form-model.cpp#L131-L138
[V表单-151]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-form-model.cpp#L151-L201
[V表单-225]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-form-model.cpp#L225-L235
[V表单-78]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-form-model.cpp#L78-L105
[V别名-18]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/legacy.ts#L18-L47
[V菜单-7]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/extension-action-list-view.cpp#L7-L40
[V窗口-32]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/window-management.ts#L32-L78
[V存储-13]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/api/storage-service.hpp#L13-L36
[V导出-41]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/index.ts#L41-L45
[V导出-59]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/index.ts#L59-L64
[V导出-8]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/index.ts#L8-L64
[V导航-28]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/extension-manager/src/navigation-provider.tsx#L28-L69
[V调度-93]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/extension-interval-scheduler.cpp#L93-L132
[V动作-159]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/components/actions.tsx#L159-L198
[V动作-213]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/components/actions.tsx#L213-L250
[V动作-257]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/components/actions.tsx#L257-L284
[V动作-355]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/components/actions.tsx#L355-L378
[V动作-401]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/components/actions.tsx#L401-L413
[V分级-145]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/services/raycast/raycast-store.hpp#L145-L177
[V分级-145-159]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/services/raycast/raycast-store.hpp#L145-L159
[V分级-161]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/services/raycast/raycast-store.hpp#L161-L177
[V分页-10]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/components/pagination.ts#L10-L27
[V构建-15]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/extension-action-panel-builder.cpp#L15-L39
[V滚动-52]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/ui/qml/views/GenericListView.qml#L52-L74
[V滚屏-36]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/ui/qml/views/GenericGridView.qml#L36-L60
[V缓存-110]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/cache.ts#L110-L180
[V加载-100]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/extension-manager/src/patch-require.ts#L100-L117
[V加载-40]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/extension-manager/src/patch-require.ts#L40-L60
[V加载-6]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/extension-manager/src/patch-require.ts#L6-L35
[V加载-67]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/extension-manager/src/patch-require.ts#L67-L112
[V剪贴板-5]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/clipboard.ts#L5-L16
[V剪贴后端-13]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/api/clipboard-service.hpp#L13-L25
[V剪贴后端-23]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/api/clipboard-service.hpp#L23-L54
[V剪贴内容-12]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/clipboard.ts#L12-L48
[V剪贴内容-80]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/clipboard.ts#L80-L89
[V键盘-93]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/keyboard.ts#L93-L113
[V焦点-10]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/hooks/use-imperative-form-handle.ts#L10-L24
[V进程-169]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/extension-manager/src/index.ts#L169-L217
[V进程-173]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/extension-manager/src/index.ts#L173-L219
[V进程-189]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/extension-manager/src/index.ts#L189-L218
[V禁用-40]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/extension-command.cpp#L40-L48
[V禁用-45]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/extension-command.cpp#L45-L49
[V列表-100]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-list-model.cpp#L100-L119
[V列表-12]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-list-model.cpp#L12-L37
[V列表-258]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-list-model.cpp#L258-L273
[V列表-279]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-list-model.cpp#L279-L289
[V列表-85]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-list-model.cpp#L85-L97
[V令牌-19]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/api/oauth-service.hpp#L19-L78
[V浏览-6]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/browser.ts#L6-L12
[V命令-13]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/api/command-service.hpp#L13-L55
[V命令-58]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/api/command-service.hpp#L58-L66
[V命令-68]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/api/command-service.hpp#L68-L77
[V模型-1190]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/model/model-deser.cpp#L1190-L1199
[V模型-221]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/model/model-deser.cpp#L221-L246
[V模型-252]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/model/model-deser.cpp#L252-L273
[V模型-348]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/model/model-deser.cpp#L348-L353
[V模型-358]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/model/model-deser.cpp#L358-L413
[V模型-381]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/model/model-deser.cpp#L381-L414
[V模型-476]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/model/model-deser.cpp#L476-L512
[V模型-520]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/model/model-deser.cpp#L520-L538
[V模型-541]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/model/model-deser.cpp#L541-L578
[V启动-50]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/command.ts#L50-L75
[V启动-54]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/command.ts#L54-L73
[V清单-100]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/services/extension-registry/extension-manifest.cpp#L100-L116
[V清单-165]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/services/extension-registry/extension-manifest.cpp#L165-L189
[V清单-229]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/services/extension-registry/extension-manifest.cpp#L229-L246
[V清单-235]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/services/extension-registry/extension-manifest.cpp#L235-L254
[V确认-55]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/alert.ts#L55-L85
[V日期-12]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/components/form-values.ts#L12-L21
[V入口-12]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/root-search/extensions/extension-root-provider.cpp#L12-L33
[V商店-6]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/services/raycast/raycast-store.cpp#L6-L14
[V商店-66]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/services/raycast/raycast-store.cpp#L66-L87
[V授权-261]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/oauth.ts#L261-L301
[V输入-236]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-view-host.cpp#L236-L277
[V输入-306]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-view-host.cpp#L306-L338
[V通知-59]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/api/src/api/toast.ts#L59-L171
[V网格-208]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-grid-model.cpp#L208-L235
[V网格-242]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/views/extension-grid-model.cpp#L242-L262
[V系统-12]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/system.ts#L12-L39
[V系统-41]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/system.ts#L41-L45
[V系统-46]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/system.ts#L46-L51
[V页面-188]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/extension/api/ui-service.hpp#L188-L221
[V应用-10]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/preference.ts#L10-L36
[V占位-1]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/unsupported.ts#L1-L27
[V占位-30]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/typescript/raycast-api-compat/src/unsupported.ts#L30-L32
[V状态-13]: https://github.com/vicinaehq/vicinae/blob/fb4934cdb1c563474922fd84aa406a8da1ac27dc/src/server/src/builtins/raycast/raycast-store-model.cpp#L13-L25
[W安装-32]: install.go#L32-L125
[W安装-40]: install.go#L40-L46
[W安装-45]: install.go#L45-L50
[W安装-74]: install.go#L74-L121
[W备份-39]: ../payload.go#L39-L47
[W备份-76]: ../payload.go#L76-L90
[W表单-343]: ../../../../ui/launcher/form.go#L343-L364
[W表单-473]: ../../../../ui/launcher/form.go#L473-L502
[W测试-109]: runtime/tests/runtime.test.cjs#L109-L125
[W测试-154]: runtime/tests/runtime.test.cjs#L154-L174
[W测试-50]: runtime/tests/runtime.test.cjs#L50-L109
[W窗口-157]: ../../../query.go#L157-L171
[W存储-53]: ../../../../setting/plugin_setting.go#L53-L75
[W导入-110]: ../migration_extensions.go#L110-L113
[W导入-27]: ../migration_extensions.go#L27-L55
[W导入-60]: ../migration_extensions.go#L60-L90
[W导入-84]: ../migration_extensions.go#L84-L117
[W导入-84-111]: ../migration_extensions.go#L84-L111
[W调度-458]: ../../../alarm_scheduler.go#L458-L507
[W滚动-20]: ../../../../ui/launcher/scroll_controller.go#L20-L47
[W环境-360]: ../../../metadata.go#L360-L395
[W缓存-29]: runtime/src/cache.cjs#L29-L58
[W缓存-46]: runtime/src/cache.cjs#L46-L58
[W缓存-59]: runtime/src/cache.cjs#L59-L65
[W缓存-6]: runtime/src/cache.cjs#L6-L18
[W缓存-6-26]: runtime/src/cache.cjs#L6-L26
[W缓存-9]: runtime/src/cache.cjs#L9-L16
[W会话-114]: session.go#L114-L162
[W会话-142]: session.go#L142-L151
[W会话-143]: session.go#L143-L152
[W会话-166]: session.go#L166-L185
[W会话-205]: session.go#L205-L250
[W会话-205-252]: session.go#L205-L252
[W会话-231]: session.go#L231-L249
[W会话-262]: session.go#L262-L290
[W会话-60]: session.go#L60-L104
[W会话-60-94]: session.go#L60-L94
[W会话-94]: session.go#L94-L98
[W加载-125]: runtime/src/host.cjs#L125-L144
[W加载-17]: runtime/src/host.cjs#L17-L23
[W加载-25]: runtime/src/host.cjs#L25-L34
[W加载-36]: runtime/src/host.cjs#L36-L49
[W加载-40]: runtime/src/host.cjs#L40-L54
[W加载-57]: runtime/src/host.cjs#L57-L62
[W加载-69]: runtime/src/host.cjs#L69-L84
[W加载-69-78]: runtime/src/host.cjs#L69-L78
[W加载-69-81]: runtime/src/host.cjs#L69-L81
[W加载-70]: runtime/src/host.cjs#L70-L78
[W加载-79]: runtime/src/host.cjs#L79-L92
[W加载-83]: runtime/src/host.cjs#L83-L104
[W加载-83-85]: runtime/src/host.cjs#L83-L85
[W加载-83-90]: runtime/src/host.cjs#L83-L90
[W剪贴板-333]: ../../../../util/clipboard/clipboard.go#L333-L391
[W接口-101]: runtime/src/api.cjs#L101-L111
[W接口-102]: runtime/src/api.cjs#L102-L111
[W接口-103]: runtime/src/api.cjs#L103-L111
[W接口-24]: runtime/src/api.cjs#L24-L41
[W接口-24-27]: runtime/src/api.cjs#L24-L27
[W接口-27]: runtime/src/api.cjs#L27-L30
[W接口-31]: runtime/src/api.cjs#L31-L41
[W接口-32]: runtime/src/api.cjs#L32-L36
[W接口-32-35]: runtime/src/api.cjs#L32-L35
[W接口-34]: runtime/src/api.cjs#L34-L42
[W接口-37]: runtime/src/api.cjs#L37-L41
[W接口-43]: runtime/src/api.cjs#L43-L50
[W接口-43-49]: runtime/src/api.cjs#L43-L49
[W接口-50]: runtime/src/api.cjs#L50-L59
[W接口-59]: runtime/src/api.cjs#L59-L61
[W接口-61]: runtime/src/api.cjs#L61-L71
[W接口-9]: runtime/src/api.cjs#L9-L31
[W接口-91]: runtime/src/api.cjs#L91-L93
[W接口-97]: runtime/src/api.cjs#L97-L102
[W接口-97-111]: runtime/src/api.cjs#L97-L111
[W快捷-58]: ../map_shortcut.go#L58-L141
[W链接-2605]: ../../../manager.go#L2605-L2624
[W浏览器-534]: ../../../system/browser/browser.go#L534-L553
[W命令-100]: plugin.go#L100-L113
[W命令-112]: plugin.go#L112-L160
[W命令-135]: plugin.go#L135-L158
[W命令-150]: plugin.go#L150-L165
[W命令-165]: plugin.go#L165-L181
[W命令-189]: plugin.go#L189-L202
[W命令-204]: plugin.go#L204-L222
[W命令-225]: plugin.go#L225-L255
[W命令-251]: plugin.go#L251-L260
[W命令-264]: plugin.go#L264-L280
[W命令-264-274]: plugin.go#L264-L274
[W命令-267]: plugin.go#L267-L278
[W命令-289]: plugin.go#L289-L303
[W命令-299]: plugin.go#L299-L303
[W命令-306]: plugin.go#L306-L331
[W命令-357]: plugin.go#L357-L388
[W命令-370]: plugin.go#L370-L389
[W命令-391]: plugin.go#L391-L406
[W命令-438]: plugin.go#L438-L470
[W命令-450]: plugin.go#L450-L470
[W命令-87]: plugin.go#L87-L98
[W闹钟-10]: ../../../api_alarm.go#L10-L39
[W能力-1622]: ../../../api.go#L1622-L1627
[W能力-1636]: ../../../api.go#L1636-L1647
[W能力-796]: ../../../api.go#L796-L817
[W能力-909]: ../../../api.go#L909-L916
[W契约-27]: ../../../process_manifest.go#L27-L29
[W迁移]: ../../../../migration/README.md
[W桥接-37]: api.go#L37-L69
[W桥接-49]: api.go#L49-L57
[W桥接-49-54]: api.go#L49-L54
[W桥接-49-70]: api.go#L49-L70
[W桥接-50]: api.go#L50-L53
[W桥接-54]: api.go#L54-L57
[W桥接-58]: api.go#L58-L61
[W桥接-62]: api.go#L62-L63
[W桥接-64]: api.go#L64-L69
[W桥接-70]: api.go#L70-L102
[W清单-114]: manifest.go#L114-L124
[W清单-123]: manifest.go#L123-L157
[W清单-126]: manifest.go#L126-L157
[W清单-126-135]: manifest.go#L126-L135
[W清单-163]: manifest.go#L163-L171
[W清单-171]: manifest.go#L171-L184
[W清单-188]: manifest.go#L188-L202
[W清单-217]: manifest.go#L217-L255
[W清单-228]: manifest.go#L228-L235
[W清单-55]: manifest.go#L55-L65
[W权限-345]: ../../../permissions.go#L345-L353
[W确认-18]: confirmation.go#L18-L40
[W确认-18-38]: confirmation.go#L18-L38
[W设置-19]: preferences.go#L19-L58
[W设置-22]: preferences.go#L22-L51
[W设置-28]: preferences.go#L28-L55
[W设置-32]: preferences.go#L32-L42
[W设置-68]: preferences.go#L68-L95
[W视图-102]: runtime/src/mapping.cjs#L102-L119
[W视图-102-107]: runtime/src/mapping.cjs#L102-L107
[W视图-111]: runtime/src/mapping.cjs#L111-L119
[W视图-120]: runtime/src/mapping.cjs#L120-L129
[W视图-130]: runtime/src/mapping.cjs#L130-L138
[W视图-142]: runtime/src/mapping.cjs#L142-L152
[W视图-16]: runtime/src/mapping.cjs#L16-L30
[W视图-30]: runtime/src/mapping.cjs#L30-L34
[W视图-34]: runtime/src/mapping.cjs#L34-L45
[W视图-46]: runtime/src/mapping.cjs#L46-L73
[W视图-46-57]: runtime/src/mapping.cjs#L46-L57
[W视图-46-76]: runtime/src/mapping.cjs#L46-L76
[W视图-47]: runtime/src/mapping.cjs#L47-L75
[W视图-47-74]: runtime/src/mapping.cjs#L47-L74
[W视图-59]: runtime/src/mapping.cjs#L59-L80
[W视图-59-76]: runtime/src/mapping.cjs#L59-L76
[W视图-65]: runtime/src/mapping.cjs#L65-L74
[W视图-88]: runtime/src/mapping.cjs#L88-L93
[W视图-88-92]: runtime/src/mapping.cjs#L88-L92
[W视图-92]: runtime/src/mapping.cjs#L92-L118
[W视图-92-99]: runtime/src/mapping.cjs#L92-L99
[W视图-94]: runtime/src/mapping.cjs#L94-L101
[W搜索-109]: ../../../../util/fuzzymatch/fuzzy_match.go#L109-L125
[W宿主-27]: host.go#L27-L48
[W同步-297]: ../../../../setting/store.go#L297-L315
[W网址-30]: ../../../system/websearch/websearch_parameters.go#L30-L44
[W选区-25]: ../../../../util/selection/selection.go#L25-L71
[W选中-727]: ../../../plugin_presentation.go#L727-L749
[W渲染-17]: runtime/src/renderer.cjs#L17-L24
[W渲染-47]: runtime/src/renderer.cjs#L47-L52
[W映射-146]: ../map_rows.go#L146-L164
[W映射-202]: ../map_rows.go#L202-L250
[W粘贴-44]: ../../../api_paste.go#L44-L97
[W指引]: README.md
[W主界面-2759]: ../../../../ui/launcher/app.go#L2759-L2780
[W主界面-2820]: ../../../../ui/launcher/app.go#L2820-L2831
