package launcher

import (
	"context"

	"wox/common/icons"
	woxplugin "wox/plugin"
)

func settingNavIconSource(id string) woxImage {
	return fromCoreImage(icons.Get("settings." + id))
}

func settingControlIconSource(id string) woxImage {
	return fromCoreImage(icons.Get("control." + id))
}

func usageIconSource(id string) woxImage {
	return fromCoreImage(icons.Get("usage." + id))
}

func runtimeIconSource(runtime string) woxImage {
	if icon, ok := woxplugin.HostRuntimeIcon(context.Background(), runtime); ok {
		return fromCoreImage(icon)
	}
	name := icons.RuntimeScript
	switch woxplugin.ConvertToRuntime(runtime) {
	case woxplugin.PLUGIN_RUNTIME_PYTHON:
		name = icons.RuntimePython
	case woxplugin.PLUGIN_RUNTIME_NODEJS:
		name = icons.RuntimeNodejs
	case woxplugin.PLUGIN_RUNTIME_WASM:
		name = icons.RuntimeWasm
	}
	return fromCoreImage(icons.Get(name))
}

func pluginMetadataIconSource(kind string) woxImage {
	if icon, ok := woxplugin.HostRuntimeIcon(context.Background(), kind); ok {
		return fromCoreImage(icon)
	}
	if kind == "go" {
		return fromCoreImage(icons.Get(icons.ControlCode))
	}
	if kind == "nodejs" || kind == "python" || kind == "wasm" {
		return runtimeIconSource(kind)
	}
	return fromCoreImage(icons.Get("plugin." + kind))
}
