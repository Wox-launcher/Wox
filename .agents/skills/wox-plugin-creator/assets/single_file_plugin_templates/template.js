// {
//   "Id": "{{.PluginID}}",
//   "Name": "{{.Name}}",
//   "Author": "{{.Author}}",
//   "Version": "{{.Version}}",
//   "MinWoxVersion": "{{.MinWoxVersion}}",
//   "Runtime": "{{.Runtime}}",
//   "Description": "{{.Description}}",
//   "Icon": "svg:<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 48 48'><rect width='48' height='48' rx='11' fill='#3165DC'/><path fill='#FFFFFF' d='M12 13h6v-1a4 4 0 0 1 8 0v1h6q3 0 3 3v6h1a4 4 0 0 1 0 8h-1v6q0 3-3 3h-6v-1a4 4 0 0 0-8 0v1h-6q-3 0-3-3v-6h1a4 4 0 0 0 0-8H9v-6q0-3 3-3Z'/></svg>",
//   "TriggerKeywords": {{.TriggerKeywordsJSON}},
//   "SupportedOS": ["Windows", "Linux", "Macos"]
// }

/**
 * Wox Node.js Single-file SDK Plugin Template
 *
 * This file is loaded by the shared Node.js runtime host as CommonJS.
 * Query and action calls reuse that host process; they do not start a
 * new Node process.
 *
 * The host injects @wox-launcher/wox-plugin for CommonJS require()
 * (for example, const { createWoxView } = require("@wox-launcher/wox-plugin")),
 * alongside params.API for the full Public API.
 *
 * First version does not support ESM, TypeScript, npm dependencies, or
 * relative image paths. Use a packaged .wox SDK plugin for those.
 *
 * Register OnUnload if you create timers, watchers, or sockets so reload
 * can clean them up.
 */

class MyPlugin {
  async init(ctx, params) {
    this.api = params.API
  }

  async query(ctx, query) {
    return {
      Results: [{
        Title: "{{.Name}}",
        SubTitle: query.Search || "Single-file Node.js SDK plugin",
        Icon: {
          ImageType: "svg",
          ImageData: "<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 48 48'><rect width='48' height='48' rx='11' fill='#3165DC'/><path fill='#FFFFFF' d='M12 13h6v-1a4 4 0 0 1 8 0v1h6q3 0 3 3v6h1a4 4 0 0 1 0 8h-1v6q0 3-3 3h-6v-1a4 4 0 0 0-8 0v1h-6q-3 0-3-3v-6h1a4 4 0 0 0 0-8H9v-6q0-3 3-3Z'/></svg>"
        },
        Actions: []
      }]
    }
  }
}

module.exports.plugin = new MyPlugin()
