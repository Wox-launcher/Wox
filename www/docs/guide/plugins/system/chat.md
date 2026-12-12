# Chat Plugin

Chat opens an AI conversation inside Wox. Configure an AI provider before using it.

![The Chat plugin](/images/guide/plugin_chat.jpg)

## Quick Start

```text
chat How do I use Wox?
```

You can continue from chat history, switch models, attach selected text, files, or images, and use configured MCP tools. Type `/` in the chat input to select a model or skill.

A conversation can be popped into a dedicated window. The unsent draft stays there after the launcher hides.

## Models and reasoning

Click the model name below the composer or type `/` to search. The icons indicate reasoning, image input, and tool use. The number on the right is the context window. Hover over each icon for its meaning or over the context size for the exact token count. Attaching an image or mentioning a plugin brings compatible choices to the top. Models with missing metadata remain available.

Click the thinking button beside the model name to see the controls that model supports.

- **Thinking Mode** controls whether the model reasons. **Auto** leaves both mode and effort to the provider. **Off** clears and hides effort.
- **Reasoning Effort** controls how much work the model puts into reasoning. If both controls are available, choose **On** and then a level. Choosing a level such as **Low** from **Auto** also turns thinking on.
- **Provider Default (High)** under effort means the provider reports **High** as its default level. Choosing this option keeps thinking on if you enabled it and leaves the effort to the provider.

Sending a message saves the choice in this conversation. Changes during a reply apply to the next turn. Switching models resets the choice.

Wox keeps your draft if the selected model cannot process an image or a required tool. Models without tool support can still handle ordinary text conversations.

## Context

When the model window is known, a ring next to Send shows estimated usage. Hover over it or click it to see the percentage and token counts. With at least two active turns, choose **Compact history now** to have the current model summarize earlier turns. This may incur a provider charge. The original messages stay in the conversation history.

Wox automatically summarizes older turns as the request approaches its input budget. Estimates account for system prompts, tool definitions, images and text. Billing totals can differ.

## Model information

Wox requests public model catalogs from [Models.dev](https://models.dev/) for supported cloud providers configured with their official endpoints. Wox caches each catalog locally and checks for updates every 24 hours. Requests reveal the provider ID and exclude your credentials, model selection and chat content. Offline mode uses existing cached data. Custom gateways, local models and CLIs retain their own capability information.

## Mention a Plugin

Type `@` in the chat input and select a plugin to make its tools available to the AI. Then describe what you want it to do. Only enabled plugins that provide tools appear in the list. The selected plugin's tools remain available in later turns of the conversation.

For example, mention the Unsplash plugin and ask it to change your desktop wallpaper:

![Using @Unsplash in a chat](/images/guide/ai-chat-at-plugin.png)

## Settings

| Setting | Use |
| --- | --- |
| Fallback Search | Offer an AI Chat result when no non-debounced plugin has returned a result yet. Results from debounced plugins may still appear later. |
| Default Model | Provider and model used for a new conversation. Sending a chat also remembers its model for the next new conversation. |
| Max tool-call rounds | Wox allows 100 rounds of tool calls per message by default. Enter a positive integer or `-1` to remove the Wox limit. Send another message to continue after reaching the limit. |

Configure providers, MCP servers, and skills in **Settings -> AI**, separately from the AI Chat plugin settings. See [AI Settings](../../ai/settings.md) for provider setup. The plugin's trigger keywords can also be changed on its settings page.

## Privacy

Chat messages are sent to the selected model provider. Do not paste secrets, private documents, or selected text into online models unless that is acceptable for your workflow.
