# Node.js Plugin Scaffold

Wox requires **Node.js 20 or later**. Store install and plugin load fail on older versions.

Best practice: clone the official template repo instead of hardcoding a scaffold.

```bash
git clone https://github.com/Wox-launcher/Wox.Plugin.Template.Nodejs my-plugin
```

Before editing a new project, run `make init` in the project root when initialization has not been done yet.

Then follow the template README, update `plugin.json` fields (ID, Name, Description, TriggerKeywords), and implement your plugin logic. Replace the placeholder with a [plugin-specific SVG](plugin_logo_design.md) at `images/app.svg`. Check that the manifest references `relative:images/app.svg` and the build copies it into `dist/images/`.

For an Action Panel integration, publish typed payloads in `query` or register a consumer in `init`. [SDK example](sdk_nodejs.md#cross-plugin-result-actions)

Build, install locally, and publish:

```bash
make package
python3 scripts/install_wox_plugin.py ./my-plugin.wox
# Or package a staged dist/ directory and install in one step (cross-platform):
python3 scripts/install_wox_plugin.py --dir ./dist --output ./my-plugin.wox
```
