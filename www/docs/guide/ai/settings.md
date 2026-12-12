# AI Settings

AI features are optional. Configure a provider only if you want AI Chat, AI Commands, AI-assisted emoji search, or AI theme generation.

![AI provider settings](/images/guide/ai_provider.jpg)

## Add a Provider

1. Open **Settings -> AI**.
2. Click **Add**.
3. Choose an **API** provider or an **Installed CLI** provider.
4. Enter the provider name, credential or CLI details, model, and a custom host if needed.
5. Save the provider and select it in the feature that should use it.

The provider list is grouped into **API** and **Installed CLI**. API providers use a key and optional host. CLI providers use a local binary that is already installed, such as a desktop coding agent, and show a brand icon when Wox recognizes them. The list is searchable.

## What the Settings Mean

| Field | Use |
| --- | --- |
| Provider name | A label you recognize in Wox settings. |
| API key | The credential Wox sends to an API provider. |
| Host | Optional API endpoint for compatible services, proxies, or local servers. |
| Model | The model used by chat, commands, or generation features. |
| CLI | The installed local command for an Installed CLI provider. |

## OpenAI and compatible hosts

When you choose **openai**, **API format** applies to AI Chat and AI Commands that use this provider configuration.

- **Auto** prefers the Responses API on OpenAI’s official host. Models listed only for Chat Completions use that endpoint. Custom hosts start with Chat Completions.
- **Responses API** or **Chat Completions** pins the endpoint for all models on this connection. Wox never resends a failed conversation through a different endpoint.

Leave **Test model** blank to check the model list. To check an endpoint, enter the exact model ID and click **Test connection**. Auto sends one short request per format and prefers Responses when both work. A pinned format sends one request. These checks may incur charges. A successful check verifies a basic model request. Tool calling and streaming can have additional requirements.

Wox remembers the Auto preference for this host, alias, credential and model in memory for up to 24 hours. Restarting Wox clears it. The test model is never saved. To keep a choice across restarts, select the format explicitly.

## MCP OAuth callback

Check your Wox version before configuring the callback URL with your provider.

- **Wox v2.5.1 and v2.5.2-beta.2** use the fixed URL `http://127.0.0.1:19788/mcp/oauth/callback`.
- **Development builds** request a temporary port from the OS for each authorization. The provider must accept a dynamic port in `http://127.0.0.1:<port>/mcp/oauth/callback`.

In development builds, Wox closes the listener when it receives the callback, the request is canceled, or the five-minute wait expires. This flow uses PKCE and works with the local HTTP API switched off.

## Security Notes

- Treat API keys like passwords.
- Paid providers may bill each request, including AI Commands and theme generation.
- Custom hosts should be trusted; Wox sends your prompt content to that endpoint.
- Avoid sending sensitive clipboard text, selected text, or private files to online models unless you understand the provider policy.

## Related Features

- [AI Chat](../plugins/system/chat.md)
- [AI Commands](./commands.md)
- [Theme generation](./theme.md)

## Troubleshooting

If an AI feature does not return anything, check these first:

1. The provider is enabled and selected by the feature.
2. The API key is valid, or the CLI binary is on your PATH.
3. The model name is accepted by the provider.
4. The custom host URL is reachable.
5. Network access is available for API providers.
