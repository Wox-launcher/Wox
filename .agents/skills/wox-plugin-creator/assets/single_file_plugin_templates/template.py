# {
#   "Id": "{{.PluginID}}",
#   "Name": "{{.Name}}",
#   "Author": "{{.Author}}",
#   "Version": "{{.Version}}",
#   "MinWoxVersion": "{{.MinWoxVersion}}",
#   "Runtime": "{{.Runtime}}",
#   "Description": "{{.Description}}",
#   "Icon": "svg:<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 48 48'><rect width='48' height='48' rx='11' fill='#3165DC'/><path fill='#FFFFFF' d='M12 13h6v-1a4 4 0 0 1 8 0v1h6q3 0 3 3v6h1a4 4 0 0 1 0 8h-1v6q0 3-3 3h-6v-1a4 4 0 0 0-8 0v1h-6q-3 0-3-3v-6h1a4 4 0 0 0 0-8H9v-6q0-3 3-3Z'/></svg>",
#   "TriggerKeywords": {{.TriggerKeywordsJSON}},
#   "SupportedOS": ["Windows", "Linux", "Macos"]
# }

"""
Wox Python Single-file SDK Plugin Template

This file is loaded by the shared Python runtime host. Query and action
calls reuse that host process; they do not start a new interpreter.

Python can import wox_plugin directly. Register OnUnload if you create
timers, watchers, or sockets so reload can clean them up.

Single-file plugins cannot ship extra files, pip dependencies, or
relative image paths. Use a packaged .wox SDK plugin for those.
"""

from wox_plugin import Context, PluginInitParams, Query, QueryResponse, Result, WoxImage

RESULT_ICON = WoxImage.new_svg(
    "<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 48 48'><rect width='48' height='48' rx='11' fill='#3165DC'/><path fill='#FFFFFF' d='M12 13h6v-1a4 4 0 0 1 8 0v1h6q3 0 3 3v6h1a4 4 0 0 1 0 8h-1v6q0 3-3 3h-6v-1a4 4 0 0 0-8 0v1h-6q-3 0-3-3v-6h1a4 4 0 0 0 0-8H9v-6q0-3 3-3Z'/></svg>"
)


class MyPlugin:
    async def init(self, ctx: Context, params: PluginInitParams) -> None:
        self.api = params.api

    async def query(self, ctx: Context, query: Query) -> QueryResponse:
        return QueryResponse(
            results=[
                Result(
                    title="{{.Name}}",
                    sub_title=query.search or "Single-file Python SDK plugin",
                    icon=RESULT_ICON,
                )
            ]
        )


plugin = MyPlugin()
