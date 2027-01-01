package woxview

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"wox/common/animation"
)

type schemaObject map[string]any
type enumOwner interface{ enumValues() []string }

// JSONSchema describes the canonical JSON spelling of the versioned component catalog.
// Cross-node rules (identity, form ownership, field names) and byte/depth budgets
// remain enforced by Parse; JSON Schema cannot express those recursive constraints.
func JSONSchema() []byte {
	definitions := schemaObject{}
	for _, t := range []reflect.Type{reflect.TypeFor[LinearGradient](), reflect.TypeFor[RadialGradient](), reflect.TypeFor[GradientStop](), reflect.TypeFor[DrawingItem](), reflect.TypeFor[DrawingStroke](), reflect.TypeFor[Style](), reflect.TypeFor[StateStyle](), reflect.TypeFor[MarkdownInlineStyle](), reflect.TypeFor[MarkdownLinkStyle](), reflect.TypeFor[DropTarget](), reflect.TypeFor[DropRule](), reflect.TypeFor[Transition](), reflect.TypeFor[Animation](), reflect.TypeFor[animation.MotionPoint](), reflect.TypeFor[animation.MotionPath](), reflect.TypeFor[Timeline](), reflect.TypeFor[PresenceAnimation](), reflect.TypeFor[Color](), reflect.TypeFor[Edges](), reflect.TypeFor[Size](), reflect.TypeFor[Offset](), reflect.TypeFor[Handler]()} {
		definitions[t.Name()] = schemaFor(t)
	}
	// Morph and deformation paths share the geometry channel. Keep the ordinary
	// timeline unchanged for all other nodes and generated SDK callers.
	morphTimeline := schemaFor(reflect.TypeFor[Timeline]())
	frames := morphTimeline["properties"].(schemaObject)["keyframes"].(schemaObject)
	frames["items"].(schemaObject)["properties"].(schemaObject)["progress"] = schemaObject{"type": "number", "minimum": 0, "maximum": 1}
	definitions["MorphTimeline"] = morphTimeline
	definitions["EventData"] = schemaFor(reflect.TypeFor[Event]())
	types := make([]NodeType, 0, len(catalog))
	for kind := range catalog {
		types = append(types, kind)
	}
	slices.Sort(types)
	variants := []any{}
	for _, kind := range types {
		spec := catalog[kind]
		props := schemaFor(reflect.TypeOf(spec.newProps()).Elem())
		if kind == NodeSubmit {
			delete(props["properties"].(schemaObject), "onPress")
		}
		definitions[string(kind)+"Props"] = props
		children := schemaObject{"type": "array", "items": schemaObject{"$ref": "#/$defs/node"}}
		if kind == NodeWindowTitleBar {
			children["maxItems"] = 2
		}
		if !spec.children {
			children["maxItems"] = 0
		}
		if kind == NodeText {
			children["items"] = schemaObject{"$ref": "#/$defs/spanNode"}
		}
		if kind == NodeLazyList || kind == NodeMarkdown || kind == NodeMarkdownEditor {
			children["items"] = schemaObject{"allOf": []any{schemaObject{"$ref": "#/$defs/node"}, schemaObject{"required": []string{"key"}, "properties": schemaObject{"key": schemaObject{"type": "string", "minLength": 1}}}}}
		}
		node := schemaObject{
			"type": "object", "additionalProperties": false, "required": []string{"type"},
			"properties": schemaObject{
				"type":     schemaObject{"const": kind},
				"key":      schemaObject{"type": "string", "maxLength": 256},
				"props":    schemaObject{"anyOf": []any{schemaObject{"$ref": "#/$defs/" + string(kind) + "Props"}, schemaObject{"type": "null"}}},
				"children": children,
			},
		}
		if kind == NodeConfirmDialog || kind == NodeSprite || kind == NodeImage || kind == NodeLineChart || kind == NodeBarChart || kind == NodePieChart || kind == NodeScatterChart || kind == NodeDrawing || kind == NodePath || kind == NodeMorphPath || kind == NodePathDeform || kind == NodeIconButton || kind == NodeGrid || kind == NodeLazyList || kind == NodeTable || kind == NodeLink {
			node["required"] = []string{"type", "props"}
			node["properties"].(schemaObject)["props"] = schemaObject{"$ref": "#/$defs/" + string(kind) + "Props"}
		}
		if kind == NodeSpan {
			definitions["spanNode"] = node
		} else {
			variants = append(variants, node)
		}
	}
	definitions["node"] = schemaObject{"oneOf": variants}
	root := schemaObject{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"title":   "WoxView version 1", "type": "object", "additionalProperties": false,
		"required":   []string{"version", "root"},
		"properties": schemaObject{"version": schemaObject{"const": SchemaVersion}, "root": schemaObject{"$ref": "#/$defs/node"}},
		"$defs":      definitions,
	}
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		panic(err)
	} // All schema values above are JSON primitives.
	return append(data, '\n')
}

// schemaType references shared definitions to keep the generated contract compact.
func schemaType(t reflect.Type) schemaObject {
	switch t {
	case reflect.TypeFor[LinearGradient](), reflect.TypeFor[RadialGradient](), reflect.TypeFor[GradientStop](), reflect.TypeFor[DrawingItem](), reflect.TypeFor[DrawingStroke](), reflect.TypeFor[Style](), reflect.TypeFor[StateStyle](), reflect.TypeFor[MarkdownInlineStyle](), reflect.TypeFor[MarkdownLinkStyle](), reflect.TypeFor[DropTarget](), reflect.TypeFor[DropRule](), reflect.TypeFor[Transition](), reflect.TypeFor[Animation](), reflect.TypeFor[animation.MotionPoint](), reflect.TypeFor[animation.MotionPath](), reflect.TypeFor[Timeline](), reflect.TypeFor[PresenceAnimation](), reflect.TypeFor[Color](), reflect.TypeFor[Edges](), reflect.TypeFor[Size](), reflect.TypeFor[Offset](), reflect.TypeFor[Handler]():
		return schemaObject{"$ref": "#/$defs/" + t.Name()}
	default:
		return schemaFor(t)
	}
}

// schemaFor flattens embedded props and honors JSON tags, including private derived data.
func schemaFor(t reflect.Type) schemaObject {
	if t.Kind() == reflect.Pointer {
		return schemaObject{"anyOf": []any{schemaType(t.Elem()), schemaObject{"type": "null"}}}
	}
	if e, ok := reflect.Zero(t).Interface().(enumOwner); ok {
		return schemaObject{"type": "string", "enum": e.enumValues()}
	}
	switch t {
	case reflect.TypeFor[PresenceAnimation]():
		preset := schemaFor(reflect.TypeFor[PresencePreset]())
		return schemaObject{"anyOf": []any{preset, schemaObject{
			"type": "object", "additionalProperties": false, "required": []string{"type"},
			"properties": schemaObject{"type": preset, "duration": schemaObject{"anyOf": []any{schemaObject{"type": "integer", "minimum": 0, "maximum": 60000}, schemaObject{"type": "null"}}}},
		}}}
	case reflect.TypeFor[Offset]():
		return schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": -16384, "maximum": 16384}, schemaObject{"type": "string", "enum": SizeToken("").enumValues()}, schemaObject{"type": "null"}}}
	case reflect.TypeFor[Size]():
		return schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": 0, "maximum": 16384}, schemaObject{"type": "string", "enum": SizeToken("").enumValues()}, schemaObject{"type": "null"}}}
	case reflect.TypeFor[Color]():
		value := schemaObject{"type": "string", "pattern": `^(|#[0-9a-fA-F]{3}|#[0-9a-fA-F]{6}|#[0-9a-fA-F]{8}|\$(text|textSecondary|accent|accentText|background|surface|border|success|warning|error|hover|selected|selectedText|focus|disabled|link|overlay|warningText))$`}
		branch := schemaObject{"allOf": []any{value, schemaObject{"minLength": 1}}}
		return schemaObject{"anyOf": []any{value, schemaObject{"type": "null"}, schemaObject{
			"type": "object", "additionalProperties": false, "required": []string{"light", "dark"},
			"properties": schemaObject{"light": branch, "dark": branch},
		}}}
	case reflect.TypeFor[Handler]():
		return schemaObject{"type": "object", "additionalProperties": false, "required": []string{"$handler"}, "properties": schemaObject{"$handler": schemaObject{"type": "string", "minLength": 1, "maxLength": 128}}}
	case reflect.TypeFor[Edges]():
		props := schemaObject{}
		for _, side := range []string{"top", "right", "bottom", "left", "horizontal", "vertical"} {
			props[side] = schemaType(reflect.TypeFor[Size]())
		}
		return schemaObject{"anyOf": []any{schemaType(reflect.TypeFor[Size]()), schemaObject{"type": "object", "additionalProperties": false, "properties": props}}}
	}
	switch t.Kind() {
	case reflect.String:
		return schemaObject{"type": "string"}
	case reflect.Bool:
		return schemaObject{"type": "boolean"}
	case reflect.Int, reflect.Int64:
		return schemaObject{"type": "integer"}
	case reflect.Uint32, reflect.Uint64:
		return schemaObject{"type": "integer", "minimum": 0, "maximum": uint64(1<<64 - 1)}
	case reflect.Float32, reflect.Float64:
		return schemaObject{"type": "number"}
	case reflect.Slice:
		return schemaObject{"type": "array", "items": schemaType(t.Elem())}
	case reflect.Struct:
		props := schemaObject{}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			if !field.IsExported() {
				continue
			}
			if field.Anonymous {
				for name, s := range schemaFor(field.Type)["properties"].(schemaObject) {
					props[name] = s
				}
				continue
			}
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			if t == reflect.TypeFor[Event]() && field.Name == "Args" {
				// Event arguments are encoded as a JSON array, not a byte array.
				props[name] = schemaObject{"type": "array", "items": schemaObject{}}
				continue
			}
			props[name] = schemaType(field.Type)
		}
		result := schemaObject{"type": "object", "additionalProperties": false, "properties": props}
		if t == reflect.TypeFor[ConfirmDialogProps]() {
			result["required"] = []string{"title", "cancelLabel", "confirmLabel", "onCancel", "onConfirm"}
			for _, name := range []string{"title", "cancelLabel", "confirmLabel"} {
				props[name] = schemaObject{"type": "string", "pattern": `\S`}
			}
			props["onCancel"], props["onConfirm"] = schemaType(reflect.TypeFor[Handler]()), schemaType(reflect.TypeFor[Handler]())
		}
		if t == reflect.TypeFor[DropTarget]() {
			result["required"] = []string{"accept", "onDrop"}
			props["onDrop"] = schemaType(reflect.TypeFor[Handler]())
			props["accept"].(schemaObject)["minItems"] = 1
			props["accept"].(schemaObject)["maxItems"] = 128
		}
		if t == reflect.TypeFor[DropRule]() {
			result["required"] = []string{"type"}
			props["type"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 128}
			props["positions"].(schemaObject)["uniqueItems"] = true
		}
		if t == reflect.TypeFor[Event]() {
			result["required"] = []string{"Handler", "Args", "Key"}
		}
		if t == reflect.TypeFor[Animation]() {
			result["required"] = []string{"type"}
			props["duration"] = schemaObject{"anyOf": []any{schemaObject{"type": "integer", "minimum": 1, "maximum": 60000}, schemaObject{"type": "null"}}}
		}
		if t == reflect.TypeFor[ParticlesProps]() {
			for name, limit := range map[string]float64{"thickness": 32, "length": 128} {
				props[name] = schemaObject{"type": "number", "exclusiveMinimum": 0, "maximum": limit}
			}
			props["density"] = schemaObject{"type": "number", "minimum": 0, "maximum": 64}
			props["variation"] = schemaObject{"type": "number", "minimum": 0, "maximum": 1}
			props["maxCount"] = schemaObject{"type": "integer", "minimum": 1, "maximum": 256}
			props["seed"] = schemaObject{"type": "integer", "minimum": 0, "maximum": 4294967295}
		}
		if t == reflect.TypeFor[ParticleVelocity]() {
			for _, name := range []string{"x", "y"} {
				props[name] = schemaObject{"type": "number", "minimum": -2048, "maximum": 2048}
			}
		}
		if t == reflect.TypeFor[SpriteProps]() {
			result["required"] = []string{"source", "columns", "rows"}
			props["source"] = schemaType(reflect.TypeFor[ImageSource]())
			for _, name := range []string{"columns", "rows"} {
				props[name] = schemaObject{"type": "integer", "minimum": 1, "maximum": 64}
			}
			props["frame"] = schemaObject{"type": "integer", "minimum": 0, "maximum": 4095}
			props["clips"].(schemaObject)["maxItems"] = 64
		}
		if t == reflect.TypeFor[SpriteClip]() {
			result["required"] = []string{"name", "frames", "fps"}
			props["name"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 128}
			props["fps"] = schemaObject{"type": "number", "minimum": 1, "maximum": 60}
			props["frames"] = schemaObject{"type": "array", "minItems": 1, "maxItems": 256, "items": schemaObject{"type": "integer", "minimum": 0, "maximum": 4095}}
		}
		if t == reflect.TypeFor[animation.MotionPoint]() {
			for _, name := range []string{"x", "y", "xPercent", "yPercent"} {
				props[name] = schemaObject{"type": "number", "minimum": -16384, "maximum": 16384}
			}
		}
		if t == reflect.TypeFor[animation.MotionPath]() {
			result["required"] = []string{"points"}
			props["points"].(schemaObject)["minItems"] = 2
			props["points"].(schemaObject)["maxItems"] = 64
			result["if"] = schemaObject{"required": []string{"closed"}, "properties": schemaObject{"closed": schemaObject{"const": true}}}
			result["then"] = schemaObject{"properties": schemaObject{"points": schemaObject{"minItems": 3}}}
		}
		if t == reflect.TypeFor[Timeline]() {
			result["required"] = []string{"duration", "keyframes"}
			props["duration"] = schemaObject{"type": "integer", "minimum": 1, "maximum": 600000}
			props["keyframes"].(schemaObject)["minItems"] = 2
			props["keyframes"].(schemaObject)["maxItems"] = 256
			// Only a non-null path can consume pathProgress. Keep the ordinary
			// timeline and morph timeline schemas consistent with Timeline.Validate.
			pathKeys := schemaObject{"contains": schemaObject{"required": []string{"pathProgress"}}}
			result["if"] = schemaObject{"required": []string{"motionPath"}, "properties": schemaObject{"motionPath": schemaObject{"type": "object"}}}
			result["then"] = schemaObject{"properties": schemaObject{"keyframes": pathKeys}}
			result["else"] = schemaObject{"properties": schemaObject{"keyframes": schemaObject{"not": pathKeys}}}
		}
		if t == reflect.TypeFor[TimelineKeyframe]() {
			result["required"] = []string{"at"}
			props["curve"] = schemaObject{"type": "string", "enum": animation.Curves()}
			props["at"] = schemaObject{"type": "integer", "minimum": 0, "maximum": 600000}
			for _, name := range []string{"translateX", "translateY", "translateXPercent", "translateYPercent", "rotate", "scale", "scaleX", "scaleY", "opacity"} {
				low, high := -16384, 16384
				if name == "scale" || name == "scaleX" || name == "scaleY" {
					low, high = 0, 100
				}
				if name == "opacity" {
					low, high = 0, 1
				}
				props[name] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": low, "maximum": high}, schemaObject{"type": "null"}}}
			}
		}
		if t == reflect.TypeFor[SpriteProps]() || t == reflect.TypeFor[Timeline]() || t == reflect.TypeFor[TimerProps]() {
			props["elapsed"] = schemaObject{"type": "integer", "minimum": 0, "maximum": 86400000}
			props["playbackId"] = schemaObject{"type": "string", "maxLength": 256}
		}
		if t == reflect.TypeFor[TimerProps]() {
			props["elapsed"] = schemaObject{"type": "integer", "minimum": 0, "maximum": maxTimerMilliseconds}
			props["duration"] = schemaObject{"anyOf": []any{schemaObject{"type": "integer", "minimum": 0, "maximum": maxTimerMilliseconds}, schemaObject{"type": "null"}}}
			result["if"] = schemaObject{"anyOf": []any{
				schemaObject{"required": []string{"direction"}, "properties": schemaObject{"direction": schemaObject{"const": TimerDown}}},
				schemaObject{"required": []string{"onComplete"}, "properties": schemaObject{"onComplete": schemaObject{"type": "object"}}},
			}}
			result["then"] = schemaObject{"required": []string{"duration"}, "properties": schemaObject{"duration": schemaObject{"type": "integer"}}}
		}
		if t == reflect.TypeFor[LineChartProps]() || t == reflect.TypeFor[BarChartProps]() || t == reflect.TypeFor[PieChartProps]() {
			result["required"] = []string{"values"}
			limit := 4096
			minValue := -1e100
			if t == reflect.TypeFor[PieChartProps]() {
				limit, minValue = 128, 0
			}
			props["values"].(schemaObject)["maxItems"] = limit
			props["pointLabels"].(schemaObject)["maxItems"] = limit
			props["pointLabels"].(schemaObject)["items"] = schemaObject{"type": "string", "maxLength": 128}
			props["values"].(schemaObject)["items"] = schemaObject{"type": "number", "minimum": minValue, "maximum": 1e100}
		}
		if t == reflect.TypeFor[ScatterChartProps]() {
			result["required"] = []string{"points"}
			props["points"].(schemaObject)["maxItems"] = 4096
			props["pointRadii"] = schemaObject{"type": "array", "maxItems": 4096, "items": schemaObject{"type": "number", "minimum": 0, "maximum": 16}}
		}
		if t == reflect.TypeFor[ScatterPoint]() {
			result["required"] = []string{"x", "y"}
			for _, name := range []string{"x", "y"} {
				props[name] = schemaObject{"type": "number", "minimum": -1e100, "maximum": 1e100}
			}
			props["label"].(schemaObject)["maxLength"] = 128
		}
		if t == reflect.TypeFor[LineChartOptions]() || t == reflect.TypeFor[CartesianChartOptions]() {
			for _, name := range []string{"gridLines", "xTicks"} {
				props[name] = schemaObject{"type": "integer", "anyOf": []any{schemaObject{"const": 0}, schemaObject{"type": "integer", "minimum": 2, "maximum": 12}}}
			}
			for name, limits := range map[string]schemaObject{
				"plotPadding":   {"type": "number", "minimum": 0, "maximum": 128},
				"yAxisWidth":    {"type": "number", "minimum": 0, "maximum": 512},
				"valueDecimals": {"type": "integer", "minimum": 0, "maximum": 6},
			} {
				props[name] = schemaObject{"anyOf": []any{limits, schemaObject{"type": "null"}}}
			}
			props["valuePrefix"].(schemaObject)["maxLength"] = 32
			props["valueSuffix"].(schemaObject)["maxLength"] = 32
		}
		if t == reflect.TypeFor[LineChartOptions]() {
			props["lineWidth"] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "exclusiveMinimum": 0, "maximum": 16}, schemaObject{"type": "null"}}}
		}
		if t == reflect.TypeFor[BarChartOptions]() || t == reflect.TypeFor[ScatterChartOptions]() || t == reflect.TypeFor[PieChartOptions]() {
			limit := 4096
			if t == reflect.TypeFor[PieChartOptions]() {
				limit = 128
			}
			props["colors"].(schemaObject)["maxItems"] = limit
		}
		if t == reflect.TypeFor[BarChartOptions]() {
			props["barWidth"] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "exclusiveMinimum": 0, "maximum": 1}, schemaObject{"type": "null"}}}
		}
		if t == reflect.TypeFor[PieChartOptions]() {
			props["innerRadius"] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": 0, "maximum": 0.9}, schemaObject{"type": "null"}}}
			props["valueDecimals"] = schemaObject{"anyOf": []any{schemaObject{"type": "integer", "minimum": 0, "maximum": 6}, schemaObject{"type": "null"}}}
			props["valuePrefix"].(schemaObject)["maxLength"] = 32
			props["valueSuffix"].(schemaObject)["maxLength"] = 32
		}
		if t == reflect.TypeFor[ScatterChartOptions]() {
			props["pointRadius"] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": 1, "maximum": 16}, schemaObject{"type": "null"}}}
			props["xValueDecimals"] = schemaObject{"anyOf": []any{schemaObject{"type": "integer", "minimum": 0, "maximum": 6}, schemaObject{"type": "null"}}}
			props["xValuePrefix"].(schemaObject)["maxLength"] = 32
			props["xValueSuffix"].(schemaObject)["maxLength"] = 32
		}
		if t == reflect.TypeFor[DrawingProps]() || t == reflect.TypeFor[DrawingSymbol]() {
			result["required"] = []string{"width", "height", "items"}
			for _, k := range []string{"width", "height"} {
				props[k] = schemaObject{"type": "integer", "minimum": 1, "maximum": maxDrawingSide}
			}
			items := props["items"].(schemaObject)
			items["minItems"], items["maxItems"] = 1, maxDrawingItems
			clip := props["clipPath"].(schemaObject)
			clip["minItems"], clip["maxItems"] = 1, maxDrawingCommands
			if t == reflect.TypeFor[DrawingSymbol]() {
				result["required"] = []string{"name", "width", "height", "items"}
				props["name"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 128, "pattern": `\S`}
				items["items"] = drawingItemSchema(false)
			} else {
				props["symbols"].(schemaObject)["maxItems"] = maxDrawingSymbols
			}
		}
		if t == reflect.TypeFor[GradientStop]() {
			result["required"] = []string{"color"}
			props["offset"] = schemaObject{"type": "number", "minimum": 0, "maximum": 1}
		}
		if t == reflect.TypeFor[LinearGradient]() || t == reflect.TypeFor[RadialGradient]() {
			result["required"] = []string{"stops"}
			for name := range props {
				switch name {
				case "stops":
					props[name] = schemaObject{"type": "array", "minItems": 2, "maxItems": 16, "items": schemaType(reflect.TypeFor[GradientStop]())}
				case "radius":
					result["required"] = []string{"radius", "stops"}
					props[name] = schemaObject{"type": "number", "minimum": .001, "maximum": 4096}
				default:
					props[name] = schemaObject{"type": "number", "minimum": -4096, "maximum": 4096}
				}
			}
		}
		if t == reflect.TypeFor[DrawingItem]() {
			return drawingItemSchema(true)
		}
		if t == reflect.TypeFor[Grain]() {
			result["required"] = []string{"count", "width"}
			props["count"] = schemaObject{"type": "integer", "minimum": 1, "maximum": maxGrains}
			props["seed"] = schemaObject{"type": "integer", "minimum": 0, "maximum": 4294967295}
			props["width"] = schemaObject{"type": "number", "exclusiveMinimum": 0, "maximum": 16}
			props["length"] = schemaObject{"type": "number", "minimum": 0, "maximum": 32}
			props["angle"] = schemaObject{"type": "number", "minimum": -360, "maximum": 360}
			props["spread"] = schemaObject{"type": "number", "minimum": 0, "maximum": 180}
		}
		if t == reflect.TypeFor[DrawingStroke]() {
			result["required"] = []string{"width"}
			props["width"] = schemaObject{"type": "number", "exclusiveMinimum": 0, "maximum": 256}
		}
		if t == reflect.TypeFor[PathProps]() {
			result["required"] = []string{"path"}
			props["path"].(schemaObject)["minItems"] = 1
			props["path"].(schemaObject)["maxItems"] = 128
		}
		if t == reflect.TypeFor[TimelineKeyframe]() {
			delete(props, "progress")
			props["pathProgress"] = schemaObject{"type": "number", "minimum": 0, "maximum": 1}
		}
		if t == reflect.TypeFor[MorphPathProps]() || t == reflect.TypeFor[PathDeformProps]() {
			props["timeline"] = schemaObject{"anyOf": []any{schemaObject{"$ref": "#/$defs/MorphTimeline"}, schemaObject{"type": "null"}}}
			result["required"] = []string{"keyframes"}
			props["progress"] = schemaObject{"type": "number", "minimum": 0, "maximum": 1}
			props["keyframes"].(schemaObject)["minItems"] = 2
			props["keyframes"].(schemaObject)["maxItems"] = 18
		}
		if t == reflect.TypeFor[PathDeformProps]() {
			result["required"] = []string{"layers", "keyframes"}
			props["layers"].(schemaObject)["minItems"] = 1
			props["layers"].(schemaObject)["maxItems"] = maxDeformLayers
		}
		if t == reflect.TypeFor[DeformLayer]() {
			result["required"] = []string{"path"}
			props["path"].(schemaObject)["minItems"] = 1
			props["path"].(schemaObject)["maxItems"] = 128
		}
		if t == reflect.TypeFor[SpineKeyframe]() {
			result["required"] = []string{"at", "points"}
			props["at"] = schemaObject{"type": "number", "minimum": 0, "maximum": 1}
			props["points"].(schemaObject)["minItems"] = 2
			props["points"].(schemaObject)["maxItems"] = maxSpinePoints
		}
		if t == reflect.TypeFor[SpinePoint]() {
			for _, name := range []string{"x", "y"} {
				props[name] = schemaObject{"type": "number", "minimum": -4, "maximum": 4}
			}
		}
		if t == reflect.TypeFor[MorphPathProps]() {
			props["duration"] = schemaObject{"anyOf": []any{schemaObject{"type": "integer", "minimum": 0, "maximum": 60000}, schemaObject{"type": "null"}}}
		}
		if t == reflect.TypeFor[MorphPathKeyframe]() {
			result["required"] = []string{"at", "path"}
			props["at"] = schemaObject{"type": "number", "minimum": 0, "maximum": 1}
			props["path"].(schemaObject)["minItems"] = 1
			props["path"].(schemaObject)["maxItems"] = 128
		}
		if t == reflect.TypeFor[PathCommand]() {
			result["required"] = []string{"op"}
			props["values"].(schemaObject)["maxItems"] = 6
		}
		if t == reflect.TypeFor[Transition]() {
			result["required"] = []string{"properties"}
			properties := props["properties"].(schemaObject)
			properties["minItems"], properties["maxItems"], properties["uniqueItems"] = 1, 7, true
			props["duration"] = schemaObject{"anyOf": []any{schemaObject{"type": "integer", "minimum": 0, "maximum": 60000}, schemaObject{"type": "null"}}}
		}
		if t == reflect.TypeFor[SpanProps]() {
			props["timeline"] = schemaObject{"type": "null"}
			props["transition"] = schemaObject{"anyOf": []any{schemaObject{"type": "null"}, schemaObject{"allOf": []any{
				schemaType(reflect.TypeFor[Transition]()),
				schemaObject{"properties": schemaObject{"properties": schemaObject{"items": schemaObject{"enum": []string{"opacity", "backgroundColor"}}}}},
			}}}}
		}
		if menu, ok := props["contextMenu"].(schemaObject); ok {
			menu["maxItems"] = 500
		}
		if shortcuts, ok := props["shortcuts"].(schemaObject); ok {
			shortcuts["maxItems"] = 128
		}
		if t == reflect.TypeFor[Shortcut]() {
			result["required"] = []string{"key", "onPress"}
			props["key"].(schemaObject)["minLength"] = 1
			props["onPress"] = schemaType(reflect.TypeFor[Handler]())
		}
		if t == reflect.TypeFor[ContextMenuItem]() {
			result["required"] = []string{"label", "onPress"}
			props["label"].(schemaObject)["minLength"] = 1
			props["onPress"] = schemaType(reflect.TypeFor[Handler]())
		}
		// Bounds mirror prepare; relationships such as min < max still need Core validation.
		if t == reflect.TypeFor[StateStyle]() {
			props["opacity"] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": 0, "maximum": 1}, schemaObject{"type": "null"}}}
		}
		if t == reflect.TypeFor[Style]() {
			for _, name := range []string{"transformOriginX", "transformOriginY"} {
				props[name] = schemaObject{"type": "number", "minimum": 0, "maximum": 1}
			}
			for _, name := range []string{"scaleX", "scaleY"} {
				props[name] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": 0, "maximum": 100}, schemaObject{"type": "null"}}}
			}
			props["opacity"] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": 0, "maximum": 1}, schemaObject{"type": "null"}}}
			for _, name := range []string{"scale", "rotate"} {
				props[name] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": -16384, "maximum": 16384}, schemaObject{"type": "null"}}}
			}
			for name, raw := range props {
				s := raw.(schemaObject)
				if s["type"] == "number" && name != "transformOriginX" && name != "transformOriginY" {
					s["minimum"], s["maximum"] = 0, 16384
				}
				if name == "translateXPercent" || name == "translateYPercent" {
					s["minimum"] = -16384
				}
				if name == "top" || name == "left" || name == "right" || name == "bottom" {
					s["minimum"], s["maximum"] = 0, 16384
				}
				if name == "aspectRatio" || name == "borderTopWidth" || name == "borderRightWidth" || name == "borderBottomWidth" || name == "borderLeftWidth" {
					bounds := s["anyOf"].([]any)[0].(schemaObject)
					bounds["maximum"] = 16384
					if name == "aspectRatio" {
						bounds["exclusiveMinimum"] = 0
					} else {
						bounds["minimum"] = 0
					}
				}
				if name == "maxLines" {
					s["minimum"], s["maximum"] = 0, 10000
				}
			}
		}
		if t == reflect.TypeFor[GridProps]() {
			result["required"] = []string{"columns"}
			props["columns"] = schemaObject{"type": "integer", "minimum": 1, "maximum": MaxNodes}
			props["gap"] = schemaType(reflect.TypeFor[Size]())
		}
		if t == reflect.TypeFor[MarkdownProps]() {
			props["customLinkSchemes"] = schemaObject{
				"type":     "array",
				"maxItems": maxMarkdownEditorCustomLinkSchemes,
				"items":    schemaObject{"type": "string", "minLength": 1, "maxLength": 32},
			}
			props["linkStyles"].(schemaObject)["maxItems"] = maxMarkdownLinkStyles
		}
		if t == reflect.TypeFor[MarkdownLinkStyle]() {
			result["required"] = []string{"scheme"}
			props["scheme"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 32}
		}
		if t == reflect.TypeFor[MarkdownEditorProps]() {
			props["zoom"] = schemaObject{"anyOf": []any{schemaObject{"type": "number", "minimum": 0.75, "maximum": 2}, schemaObject{"type": "null"}}}
			props["changeDebounce"] = schemaObject{"type": "integer", "minimum": 0, "maximum": 60000}
			props["customLinkSchemes"] = schemaObject{
				"type":     "array",
				"maxItems": maxMarkdownEditorCustomLinkSchemes,
				"items":    schemaObject{"type": "string", "minLength": 1, "maxLength": 32},
			}
			props["linkStyles"].(schemaObject)["maxItems"] = maxMarkdownLinkStyles
			props["triggers"].(schemaObject)["maxItems"] = maxMarkdownEditorTriggers
			props["completions"].(schemaObject)["maxItems"] = maxMarkdownEditorCompletions
		}
		if t == reflect.TypeFor[MarkdownEditorTrigger]() {
			result["required"] = []string{"id", "prefix"}
			props["id"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 64}
			props["prefix"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 8}
		}
		if t == reflect.TypeFor[MarkdownEditorCompletion]() {
			result["required"] = []string{"id", "label"}
			props["id"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 128}
			props["label"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 256}
		}
		if t == reflect.TypeFor[MarkdownEditorCompletionLink]() {
			result["required"] = []string{"text", "url"}
			props["text"] = schemaObject{"type": "string", "minLength": 1}
			props["url"] = schemaObject{"type": "string", "minLength": 1}
		}
		if t == reflect.TypeFor[ScrollProps]() {
			props["initialOffset"] = schemaObject{"type": "number", "minimum": 0}
			props["endThreshold"] = schemaType(reflect.TypeFor[Size]())
		}
		if t == reflect.TypeFor[LazyListProps]() {
			result["required"] = []string{"itemHeight"}
			props["itemHeight"] = schemaObject{"allOf": []any{schemaType(reflect.TypeFor[Size]()), schemaObject{"not": schemaObject{"enum": []any{0, nil}}}}}
		}
		if t == reflect.TypeFor[TextFieldProps]() {
			props["maxLines"] = schemaObject{"type": "integer", "minimum": 0, "maximum": 100}
			props["changeDebounce"] = schemaObject{"type": "integer", "minimum": 0, "maximum": 60000}
		}
		if t == reflect.TypeFor[SpacerProps]() {
			props["size"] = schemaType(reflect.TypeFor[Size]())
		}
		if t == reflect.TypeFor[SliderProps]() {
			props["step"] = schemaObject{"type": "number", "minimum": 0}
		}
		if t == reflect.TypeFor[NumberFieldProps]() {
			props["step"] = schemaObject{"type": "number", "minimum": 0}
		}
		if t == reflect.TypeFor[TableProps]() {
			result["required"] = []string{"columns"}
			props["columns"].(schemaObject)["minItems"] = 1
			props["columns"].(schemaObject)["maxItems"] = 64
			props["rows"].(schemaObject)["maxItems"] = 1000
		}
		if t == reflect.TypeFor[TableColumn]() || t == reflect.TypeFor[TableRow]() || t == reflect.TypeFor[TableAction]() {
			result["required"] = []string{"key"}
			props["key"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 256}
		}
		if t == reflect.TypeFor[TableColumn]() {
			props["width"] = schemaType(reflect.TypeFor[Size]())
		}
		if t == reflect.TypeFor[TableRow]() {
			result["required"] = []string{"key", "cells"}
			props["cells"].(schemaObject)["maxItems"] = 64
			props["actions"].(schemaObject)["maxItems"] = 32
		}
		if t == reflect.TypeFor[TableAction]() {
			result["required"] = []string{"key", "label", "onPress"}
			props["label"].(schemaObject)["minLength"] = 1
			props["onPress"] = schemaType(reflect.TypeFor[Handler]())
		}
		if t == reflect.TypeFor[LinkProps]() {
			result["required"] = []string{"url"}
			props["url"] = schemaObject{"type": "string", "pattern": `^(https?://[^/?#\s]+|mailto:[^\s]+)`}
		}
		if t == reflect.TypeFor[ChoiceProps]() || t == reflect.TypeFor[MultiSelectProps]() {
			props["options"].(schemaObject)["maxItems"] = 500
		}
		if t == reflect.TypeFor[MultiSelectProps]() {
			props["value"] = schemaObject{"type": "array", "maxItems": 500, "uniqueItems": true, "items": schemaObject{"type": "string", "minLength": 1}}
		}
		if t == reflect.TypeFor[TabsProps]() {
			props["items"].(schemaObject)["maxItems"] = 500
		}
		if t == reflect.TypeFor[ChoiceOption]() {
			result["required"] = []string{"value"}
			props["value"].(schemaObject)["minLength"] = 1
		}
		if t == reflect.TypeFor[IconButtonProps]() {
			result["required"] = []string{"icon"}
			props["icon"].(schemaObject)["minLength"] = 1
			result["if"] = schemaObject{"required": []string{"confirmLabel"}, "properties": schemaObject{"confirmLabel": schemaObject{"minLength": 1}}}
			result["then"] = schemaObject{"required": []string{"label", "onPress"}, "properties": schemaObject{
				"label": schemaObject{"minLength": 1}, "onPress": schemaType(reflect.TypeFor[Handler]()), "menuOnPress": schemaObject{"const": false},
			}}
		}
		if t == reflect.TypeFor[ImageProps]() {
			result["oneOf"] = []any{
				schemaObject{"required": []string{"icon"}, "properties": schemaObject{"icon": schemaObject{"type": "string", "minLength": 1}, "source": schemaObject{"type": "null"}}},
				schemaObject{"required": []string{"source"}, "properties": schemaObject{"source": schemaObject{"type": "object"}, "icon": schemaObject{"const": ""}, "iconColorMode": schemaObject{"const": ""}}},
			}
		}
		if t == reflect.TypeFor[ImageSource]() {
			result["required"] = []string{"imageType", "imageData"}
			props["imageType"] = schemaObject{"enum": []string{"base64", "svg", "absolute"}}
			props["imageData"].(schemaObject)["minLength"] = 1
		}
		return result
	default:
		panic("unsupported schema type: " + t.String())
	}
}

// Discriminated variants keep the SDKs from suggesting path coordinates for
// instances or allowing recursive references inside a symbol definition.
func drawingItemSchema(references bool) schemaObject {
	var variants []any
	for _, kind := range []DrawingKind{DrawingPath, DrawingCircle, DrawingEllipse, DrawingArc, DrawingUse, DrawingGrain, DrawingRects} {
		if kind == DrawingUse && !references {
			continue
		}
		required := []string{"kind"}
		fields := schemaObject{"kind": schemaObject{"const": kind}}
		if kind != DrawingUse {
			fields["fill"] = schemaType(reflect.TypeFor[Color]())
		}
		if kind != DrawingUse && kind != DrawingGrain && kind != DrawingRects {
			fields["linearGradient"] = schemaType(reflect.TypeFor[LinearGradient]())
			fields["radialGradient"] = schemaType(reflect.TypeFor[RadialGradient]())
			fields["stroke"] = schemaType(reflect.TypeFor[DrawingStroke]())
			if references {
				fields["pattern"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 128}
			}
		}
		if kind != DrawingPath && kind != DrawingGrain && kind != DrawingRects {
			fields["x"] = schemaObject{"type": "number", "minimum": -4096, "maximum": 4096}
			fields["y"] = fields["x"]
		}
		radius := schemaObject{"type": "number", "exclusiveMinimum": 0, "maximum": 2048}
		angle := schemaObject{"type": "number", "minimum": -36000, "maximum": 36000}
		switch kind {
		case DrawingRects:
			required = append(required, "rects")
			fields["rects"] = schemaObject{"type": "array", "minItems": 4, "maxItems": 4 * maxDrawingRects, "items": schemaObject{"type": "number", "minimum": -4096, "maximum": 4096}}
		case DrawingGrain:
			required = append(required, "grain")
			fields["grain"] = schemaType(reflect.TypeFor[Grain]())
		case DrawingPath:
			required = append(required, "path")
			fields["path"] = schemaObject{"type": "array", "minItems": 1, "maxItems": maxDrawingCommands, "items": schemaType(reflect.TypeFor[PathCommand]())}
		case DrawingCircle, DrawingArc:
			required = append(required, "radius")
			fields["radius"] = radius
			if kind == DrawingArc {
				required = append(required, "sweep")
				fields["start"] = angle
				fields["sweep"] = schemaObject{"type": "number", "minimum": -360, "maximum": 360, "not": schemaObject{"const": 0}}
			}
		case DrawingEllipse:
			required = append(required, "radiusX", "radiusY")
			fields["radiusX"], fields["radiusY"] = radius, radius
		case DrawingUse:
			required = append(required, "symbol")
			fields["symbol"] = schemaObject{"type": "string", "minLength": 1, "maxLength": 128}
			fields["scale"] = schemaObject{"anyOf": []any{schemaObject{"const": 0}, schemaObject{"type": "number", "minimum": 1.0 / 64, "maximum": 16}}}
			fields["rotate"] = angle
			fields["tint"] = schemaType(reflect.TypeFor[Color]())
		}
		variant := schemaObject{"type": "object", "properties": fields, "required": required, "additionalProperties": false}
		if fields["linearGradient"] != nil {
			conflicts := []any{schemaObject{"required": []string{"linearGradient", "radialGradient"}}}
			for _, gradient := range []string{"linearGradient", "radialGradient"} {
				for _, paint := range []string{"fill", "pattern"} {
					if fields[paint] != nil {
						conflicts = append(conflicts, schemaObject{"required": []string{gradient, paint}})
					}
				}
			}
			variant["not"] = schemaObject{"anyOf": conflicts}
		}
		variants = append(variants, variant)
	}
	return schemaObject{"oneOf": variants}
}
