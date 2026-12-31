## Schema 3 for the development launcher

Use v3 for new work when the target build includes the v3 parser. Schema 2 is frozen at the Wox v2.5.4 release. Only v3 supports dynamic theme layers, motion, effects, selected icon tint and result tail fill, padding and radius. For a v2 target use static image layers and the published flat keys. Keep v1/v2 edits in their original format unless explicitly asked to migrate. Never infer support from a v2 release number. For a new identity use a fresh UUID. Identity and three Base colors are required. All other style sections are optional. Wox classifies themes with `Surfaces.<region>.WoxView` layers or `Motion.Clips` as dynamic themes, including static drawings. The catalog records this as `DynamicTheme`. This is a complete document.

```json
{"SchemaVersion":3,"ThemeId":"703ac1d7-9733-46ec-81b6-f0c6c3a45b58","ThemeName":"i18n:name","Description":"i18n:description","I18n":{"en_US":{"name":"Vellum","description":"Quiet ink on paper."},"zh_CN":{"name":"素笺","description":"淡墨落纸。"}},"Vars":{"Ink":"#212223","Weight":2},"Base":{"BackgroundColor":"#efefe9","TextColor":"$vars.Ink","AccentColor":"$vars.Ink"},"Effects":{"Default":{"Saturation":0}},"Components":{"WidgetCharts":{"LineWidth":"$vars.Weight","States":{"Negative":{"LineStyle":"Dashed"},"Positive":{"LineStyle":"Solid"}}}}}
```

Vars holds literal colors and numbers only. Names match [A-Za-z][A-Za-z0-9_]*. Use an exact string such as "$vars.Ink" in a color or numeric property, including WoxView. No interpolation, chained variables, custom scripts, CSS or layout templates. Keep built-in WoxView color tokens as authored. Preserve metadata, I18n, unknown fields and sparse platform branches. A child platform, variants.<name> and its backgroundBlur layer override individual fields in that order. Null deletes an inherited declaration. Replace whole surface regions and arrays. Keep explicit zero.

For shared paths, timelines and routes see [WoxView definitions](woxview.md#reusable-drawing-and-animation-data). Reuse the drawing with a local reference and share randomized timing separately with Playback.Group.

Use these object paths under Components. Expand the dots into nested JSON objects. The [legacy examples](schema-v2.md) describe appearance only. Never paste their flat properties into v3. Color suffixes take Wox color strings. Use numbers for dimensions. Rely on the three-color derived defaults for omitted fields.

- App → BorderColor, BorderWidth, BorderRadius, BackgroundColor, ContentInset, ContentBackgroundColor, ContentBorderRadius, PaddingLeft, PaddingTop, PaddingRight, PaddingBottom
- Overlay → BackgroundColor, FontColor
- QueryBox → FontColor, BackgroundColor, BorderRadius, CursorColor, PaddingLeft, TextSelectionBackgroundColor, TextSelectionColor
- QuerySeparator → Color, Thickness, PaddingLeft, PaddingRight
- Scrollbar → ThumbColor, Width, BorderRadius
- Scrollbar.States.Hover → ThumbColor, Width
- Scrollbar.States.Active → ThumbColor
- RefinementButton → FontColor, IconColor, BackgroundColor, BorderColor
- RefinementButton.States.Hover → BackgroundColor
- RefinementButton.States.Active → FontColor, IconColor, BackgroundColor, BorderColor
- RefinementButton.States.ActiveHover → BackgroundColor
- Refinement → BackgroundColor, BorderColor, TitleColor, DividerColor, HotkeyColor
- RefinementItem → FontColor, BackgroundColor
- RefinementItem.States.Hover → BackgroundColor
- RefinementItem.States.Active → FontColor, BackgroundColor
- RefinementItem.States.ActiveHover → BackgroundColor
- Glance → FontColor, IconColor, BackgroundColor
- Glance.States.Hover → BackgroundColor
- Widget → BackgroundColor, BorderColor
- Attention → FontColor, IconColor, BackgroundColor, BorderColor
- Attention.States.Hover → BackgroundColor, BorderColor
- ResultContainer → PaddingLeft, PaddingTop, PaddingRight, PaddingBottom
- ResultItem → BorderRadius, PaddingLeft, PaddingTop, PaddingRight, PaddingBottom, TitleColor, SubTitleColor, TailBorderRadius, TailPaddingHorizontal, TailPaddingVertical, TailBackgroundColor, TailTextColor, BorderLeftWidth
- ResultItem.States.Active → IconColor, TailBackgroundColor, BackgroundColor, TitleColor, SubTitleColor, IndicatorWidth, IndicatorInsetLeft, IndicatorInsetTop, IndicatorInsetBottom, IndicatorBorderRadius, IndicatorColor, TailTextColor
- ResultItem.States.Hover → BackgroundColor, TitleColor, SubTitleColor
- ResultItem.States.ActiveHover → BackgroundColor, TitleColor, SubTitleColor
- ActionContainer → DividerColor, BackgroundColor, BorderColor, BorderWidth, HeaderFontColor, BorderRadius, PaddingLeft, PaddingTop, PaddingRight, PaddingBottom
- ActionItem → BorderRadius, FontColor, HotkeyFontColor, HotkeyBackgroundColor, HotkeyBorderColor
- ActionItem.States.Active → BackgroundColor, FontColor, HotkeyFontColor, HotkeyBackgroundColor, HotkeyBorderColor
- ActionQueryBox → FontColor, BackgroundColor, BorderRadius
- Preview → BackgroundColor, BorderColor, BorderRadius, TagBorderRadius, TagFontColor, TagBackgroundColor, TagBorderColor, FontColor, SplitLineColor, PropertyTitleColor, PropertyContentColor, TextSelectionColor
- Toolbar → PrimaryFontColor, PrimaryHotkeyFontColor, PrimaryHotkeyBackgroundColor, PrimaryHotkeyBorderColor, HotkeyFontColor, HotkeyBackgroundColor, HotkeyBorderColor, FontColor, BackgroundColor, BlurSigma, BlurBrightness, BlurSaturation, BorderColor, BorderWidth, PaddingLeft, PaddingRight

For cards, apply Widget then the template group (WidgetCharts, WidgetGauges, WidgetTimer, WidgetList, WidgetStats, WidgetStatus, WidgetMedia). Color fields include BackgroundColor, BorderColor, TextColor, SubTitleColor, AccentColor, SuccessColor and ErrorColor. Use PageDotColor, ActivePageDotColor and FocusRingColor for cards, ValueColor and LabelColor for metrics, ChangeColor for semantic values, TrackColor and ProgressColor for meters and timers, and CoverRadius (0..512), ButtonColor, ButtonBackgroundColor and ButtonHoverBackgroundColor for media. FillColor also overrides bar, scatter and pie fills. Chart series support LineColor, FillColor, LineWidth in (0,64], LineStyle Solid/Dashed/Dotted and States.Positive/Negative when semantic series colors are available. Use Components.Plugins.<exact plugin ID>.<group> or Components.Plugins.<exact plugin ID>.Widgets.<exact widget ID>.<group> for increasingly specific overrides. Use exact catalog IDs as single keys, even when they contain dots. Never guess IDs. A result can override ResultItem TitleColor, SubTitleColor and BackgroundColor by plugin. Preserve the host's layout, actions, data and ordering.

Effects operate on launcher drawing commands. Set Default, Roles.<role>, Regions.<region>.Default and Regions.<region>.Roles.<role> in increasing precedence, per property. Saturation, Brightness, Contrast take 0..4 (neutral 1), HueRotate takes degrees, Sepia and Invert take 0..1, Posterize takes 0 or integer 2..256, Palette takes [] or 2..256 opaque colors, Dither takes 0..1 for quantization. Preserve alpha. Regions include App, Homepage, Results, QueryBox, Preview, Actions, Refinement, Toolbar. Roles include Icon, TailImage, Image, Text, Background, Border, Caret, Chart and Decoration. Chart targets plotted marks. Axis labels retain Text. Decoration covers both Surfaces WoxView drawings and Motion clips. Palette belongs under Effects only. To keep preview images in color under global grayscale, add {"Regions":{"Preview":{"Roles":{"Image":{"Saturation":1}}}}} to Effects only when requested. Native views outside the launcher drawing list may retain color.

### Localized name and description

Both v2 and v3 support optional inline `I18n`, using the same locale-to-key map as
plugin.json. Set `ThemeName` and `Description` to `i18n:` keys:

```json
{
  "ThemeName": "i18n:theme_name",
  "Description": "i18n:theme_description",
  "I18n": {
    "en_US": {"theme_name": "Ming", "theme_description": "An imperial red and gold theme."},
    "zh_CN": {"theme_name": "明", "theme_description": "朱红与金黄的皇家主题。"}
  }
}
```

Provide `en_US` as fallback, plus the intended languages (`zh_CN`, `ru_RU`,
`pt_BR`, `ko_KR`, `ja_JP`). Missing translations fall back to English, then
Wox's built-in translations, then the original key. Literal text stays literal.
Translations are resolved for display and search; saved JSON retains the keys
and translation map. `I18n` belongs at the root, not in platform overrides.
This extension first shipped with schema 2 in Wox 2.4.4. Theme translations currently
use inline `I18n`; separate `lang/` files are not loaded.

## Source of truth

Paths below are relative to the Wox repository root. When working in the repository, check the relevant implementation before choosing fields. Do not invent theme tokens or copy resolved runtime values into a new theme.

- `wox.core/common/theme_schema_v3.go`, `theme_v3_fields.go`, `theme_v3_motion.go` and `theme_v3_effects.go` define v3. See `wox.core/resource/themes/dark.json` for a complete example with variants.
- `wox.core/common/theme_schema_v2.go`: complete v2 document, accepted fields, color/geometry defaults, validation, and platform resolution.
- `wox.core/resource/themes/`: built-in themes as working examples.
- `wox.core/common/theme_surfaces.go` and `theme_package.go`: image surface declarations, resource validation, and package parsing.
- `wox.core/common/theme_view.go`: allowed WoxView decoration nodes, properties, states, triggers and limits.
- `wox.core/common/theme_schema_v1.go`: legacy wire format and behavior, needed when converting an old theme.
- `wox.core/common/theme_runtime.go` and `theme.go`: independent runtime representation, schema dispatch, and Wox version checks. These are not the authored JSON schema.

Each schema owns its complete document and parser. Missing `SchemaVersion` or historical zero means v1. Loading must not rewrite old files. Changing v2 default semantics would change sparse themes; a new format belongs in a separately registered schema, not a retrofit of v1 or v2.
