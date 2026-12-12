# AI 命令

AI 命令把一段保存好的 prompt 变成可重复使用的 Wox 命令。适合经常把同一类文本发给模型：改写选中文本、总结 diff、翻译一段话，或解释报错。

先完成 [AI 设置](./settings.md)。

![Wox AI 命令](/images/guide/plugin_aicommand.jpg)

## 创建命令

1. 打开 **设置 -> 插件 -> AI 命令**。
2. 打开命令列表。
3. 添加命令，填写名称、查询关键字、模型和 prompt。
4. 在 prompt 里用 `{wox:input_text}` 表示 Wox 要插入的输入。已有的 `%s` 写法仍然支持。

如果命令需要读取当前选区，可以在快捷键查询中使用 `ai translate {wox:selected_text}`；命令通过 `{wox:input_text}` 接收这段文本。

## 模型参数

同一个模型可以在不同命令中使用不同的参数。服务商提供独立思考开关时，命令中会显示「思考模式」。关闭思考会清除此命令的推理强度。

如果服务商或[缓存的模型资料](../plugins/system/chat.md#模型资料)提供了当前接口可用的推理档位，Wox 会按原顺序显示「推理强度」选项。选择「Provider 默认」时，命令不指定推理强度，沿用服务商设置。如果模型列表没有提供档位，API 模型仍可通过「高级设置 → 附加请求参数（JSON）」指定参数。

可以留空，也可以填写一个 JSON 对象。如果接口同时支持下面两个字段，可以这样填写。

```json
{
  "reasoning_effort": "high",
  "thinking": { "type": "enabled" }
}
```

Wox 会保留各字段的 JSON 类型。使用 [Responses API](settings.md#openai-和兼容服务) 时，Wox 将 `reasoning_effort` 转为 `reasoning.effort`，将 `max_tokens` 或 `max_completion_tokens` 转为 `max_output_tokens`。同一参数只需写一种形式。`input`、`instructions`、`store` 和会话状态由 Wox 管理。更换模型后，请核对新接口支持的参数。本机 CLI 不使用此设置。

附加参数不能覆盖 Wox 已设置的字段，包括手动选择的思考模式和推理强度。如果要在 JSON 中设置这些字段，先将对应选项改回「Provider 默认」。使用 Responses 时，可以在 `reasoning` 中填写所选强度以外的字段。Wox 始终保留 `model`、`messages`、`stream`、`tools`、`tool_choice`、`functions` 和 `function_call`。如果服务商拒绝某个参数，运行命令时会显示错误。

## 示例：根据 diff 写提交说明

命令设置：

| 字段 | 值 |
| --- | --- |
| 名称 | `git commit msg` |
| 查询 | `commit` |
| Vision | `No` |

Prompt：

```text
Write a Git commit message for this diff.

Rules:
- First line: imperative mood, 50 characters or fewer.
- Then a blank line.
- Then 2-3 bullet points explaining the concrete changes.
- Output only the commit message.

Diff:
{wox:input_text}
```

再加一个 macOS shell 辅助函数：

```bash
commit() {
  local input
  input="$(cat)"
  python3 -c 'import sys, urllib.parse; print("wox://query?q=ai%20commit%20" + urllib.parse.quote(sys.stdin.read()))' <<< "$input" | xargs open
}
```

在 Git 仓库里这样用：

```bash
git diff | commit
```

运行后，Wox 会把 diff 填入查询框。按 `Enter` 执行命令。

## 静默命令

先把 AI 命令的 **默认动作** 设为 **运行并显示**，让回答显示在浮层中。然后创建[快捷键查询](../usage/hotkeys.md#快捷键查询)，选择 **静默执行** 预设，并指定输入来源。

- 已选中 diff 时，用 `ai commit {wox:selected_text}`。
- 已复制 diff 时，用 `ai commit {wox:clipboard_text}`。

只填 `ai commit` 会提示输入内容。翻译命令也可以用同样的方式传入选区，例如 `ai translate {wox:selected_text}`。

## 怎样写更好的 prompt

- 说清楚输出应该是什么。
- 说清楚不要包含什么。
- 把可复用规则写在保存的 prompt 里，运行时只传入会变化的输入。
- 不要把私密内容发给在线 provider，除非这符合你的工作流。
