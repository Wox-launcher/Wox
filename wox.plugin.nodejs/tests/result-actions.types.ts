import type { Context, PublicAPI, Result } from "../types/index.js"

export const documentPayloads: Result["Payloads"] = [
  { Type: "file", Path: "/example/readme.md" },
  { Type: "custom", CustomType: "example.issue", Data: { id: 7 } }
]

export async function register(api: PublicAPI, ctx: Context) {
  const result = await api.RegisterResultAction(ctx, {
    Action: { Id: "review", Name: "Review", Matcher: { Types: ["file"], FileExtensions: [".md"] } },
    Handler: async (_ctx, { Payload, Source }) => {
      const path: string | undefined = Payload.Path
      const producer: string = Source.PluginId
      void [path, producer]
      // @ts-expect-error A consumer receives no source result ID.
      void Source.ResultId
    }
  })
  if (result.Success) await api.UnregisterResultAction(ctx, { Id: "review" })
}
