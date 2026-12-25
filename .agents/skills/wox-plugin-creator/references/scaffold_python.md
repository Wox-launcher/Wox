# Python Plugin Scaffold

Wox requires **Python 3.10 or later**. Store install and plugin load fail on older versions.

Best practice: clone the official template repo instead of hardcoding a scaffold.

```bash
git clone https://github.com/Wox-launcher/Wox.Plugin.Template.Python my-plugin
```

Before editing a new project, run `make init` in the project root when initialization has not been done yet.

Then follow the template README, update `plugin.json` fields (ID, Name, Description, TriggerKeywords), and implement your plugin logic. Replace the placeholder with a [plugin-specific SVG](plugin_logo_design.md) at `images/app.svg`. Check that the manifest references `relative:images/app.svg` and the build copies it into `dist/images/`.

The Python sample may also point an action at `images/app.svg`. Give the action its own [monochrome verb](icons.md#use-the-assets-offline) before shipping.

For an Action Panel integration, publish typed payloads in `query` or register a consumer in `init`. [SDK example](sdk_python.md#cross-plugin-result-actions)

Build, install locally, and publish:

```bash
make package
python3 scripts/install_wox_plugin.py ./my-plugin.wox
# Or package a staged dist/ directory and install in one step (cross-platform):
python3 scripts/install_wox_plugin.py --dir ./dist --output ./my-plugin.wox
```
