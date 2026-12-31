package converter

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/network"
	"wox/plugin"
	"wox/plugin/system/converter/engine"
	"wox/plugin/system/converter/modules"
	"wox/setting/definition"
	"wox/util"
	"wox/util/calc"
	"wox/util/clipboard"
	"wox/util/locale"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"
)

const (
	defaultCurrencySettingKey        = "defaultCurrency"
	defaultUnitSystemSettingKey      = "defaultUnitSystem"
	cryptoPriceSyncConsentSettingKey = "cryptoPriceSyncConsent"
	cryptoConsentResultID            = "converter_crypto_price_sync_consent"
	cryptoConsentActionID            = "converter_crypto_price_sync_consent_allow"
)

type defaultUnitSystemSetting string

const (
	defaultUnitSystemAuto     defaultUnitSystemSetting = "auto"
	defaultUnitSystemMetric   defaultUnitSystemSetting = "metric"
	defaultUnitSystemImperial defaultUnitSystemSetting = "imperial"
)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &Converter{})
}

type Converter struct {
	api            plugin.API
	lifecycleCtx   context.Context
	catalog        *engine.Catalog
	currencyModule *modules.CurrencyModule
	cryptoModule   *modules.CryptoModule
}

func (c *Converter) GetMetadata() plugin.Metadata {
	currencyOptions := []definition.PluginSettingValueSelectOption{{Label: "i18n:plugin_converter_default_currency_auto", Value: "auto"}}
	for _, code := range modules.CurrencyCodes() {
		code = strings.ToUpper(code)
		currencyOptions = append(currencyOptions, definition.PluginSettingValueSelectOption{Label: code, Value: code})
	}
	return plugin.Metadata{
		Id:            common.ConverterPluginID,
		Name:          "i18n:plugin_converter_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/converter.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_converter_plugin_description",
		Icon:          icons.Get(icons.PluginConverter).String(),
		Entry:         "",
		TriggerKeywords: []string{
			"*",
		},
		Commands: []plugin.MetadataCommand{},
		Widgets:  converterWidgets(),
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
		SettingDefinitions: definition.PluginSettingDefinitions{
			{
				Type: definition.PluginSettingDefinitionTypeSelect,
				Value: &definition.PluginSettingValueSelect{
					Key:          defaultCurrencySettingKey,
					Label:        "i18n:plugin_converter_default_currency",
					DefaultValue: "auto",
					Filterable:   true,
					Options:      currencyOptions,
					Tooltip:      "i18n:plugin_converter_default_currency_description",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeSelect,
				Value: &definition.PluginSettingValueSelect{
					Key:          defaultUnitSystemSettingKey,
					Label:        "i18n:plugin_converter_default_unit_system",
					DefaultValue: string(defaultUnitSystemAuto),
					Options: []definition.PluginSettingValueSelectOption{
						{Label: "i18n:plugin_converter_default_unit_system_auto", Value: string(defaultUnitSystemAuto)},
						{Label: "i18n:plugin_converter_default_unit_system_metric", Value: string(defaultUnitSystemMetric)},
						{Label: "i18n:plugin_converter_default_unit_system_imperial", Value: string(defaultUnitSystemImperial)},
					},
					Tooltip: "i18n:plugin_converter_default_unit_system_description",
				},
			},
		},
	}
}

func (c *Converter) Init(ctx context.Context, initParams plugin.InitParams) {
	c.api = initParams.API
	c.lifecycleCtx = ctx

	c.catalog = newCatalog()
	c.currencyModule = modules.NewCurrencyModule()
	c.currencyModule.StartExchangeRateSyncSchedule(ctx)
	cryptoModule := modules.NewCryptoModule()
	c.cryptoModule = cryptoModule

	if c.api.GetSetting(ctx, cryptoPriceSyncConsentSettingKey) == "true" {
		cryptoModule.StartPriceSyncSchedule(ctx, nil)
	}
	c.api.OnUnload(ctx, func(ctx context.Context) {
		cryptoModule.StopPriceSyncSchedule()
	})
}

// Match the existing OS locale cache lifetime and validate the catalog only once.
var cachedDefaultCurrency = sync.OnceValue(func() string {
	code := currencyForRegion(locale.GetCurrencyRegion())
	if slices.Contains(modules.CurrencyCodes(), strings.ToLower(code)) {
		return code
	}
	return "USD"
})

// GetUserDefaultCurrency selects a supported fiat currency from the OS locale's region.
func GetUserDefaultCurrency() string {
	return cachedDefaultCurrency()
}

// defaultCurrency reads the current display setting; only the Auto locale lookup is cached.
func (c *Converter) defaultCurrency(ctx context.Context) string {
	code := strings.ToUpper(strings.TrimSpace(c.api.GetSetting(ctx, defaultCurrencySettingKey)))
	if unit, ok := c.catalog.Units[code]; ok && unit.Dimension == "money" && !c.catalog.Crypto[code] {
		return code
	}
	return GetUserDefaultCurrency()
}

var cachedDefaultUnitSystem = sync.OnceValue(func() engine.UnitSystem {
	return unitSystemForRegion(locale.GetMeasurementRegion())
})

// GetUserDefaultUnitSystem selects Imperial or Metric from the OS locale's region.
func GetUserDefaultUnitSystem() engine.UnitSystem {
	return cachedDefaultUnitSystem()
}

// unitSystemForRegion uses Imperial for US, Liberia, and Myanmar and Metric elsewhere.
func unitSystemForRegion(region string) engine.UnitSystem {
	switch strings.ToUpper(strings.TrimSpace(region)) {
	case "US", "LR", "MM":
		return engine.UnitSystemImperial
	default:
		return engine.UnitSystemMetric
	}
}

// defaultUnitSystem reads the current setting; only the Auto locale lookup is cached.
func (c *Converter) defaultUnitSystem(ctx context.Context) engine.UnitSystem {
	switch defaultUnitSystemSetting(strings.ToLower(strings.TrimSpace(c.api.GetSetting(ctx, defaultUnitSystemSettingKey)))) {
	case defaultUnitSystemMetric:
		return engine.UnitSystemMetric
	case defaultUnitSystemImperial:
		return engine.UnitSystemImperial
	default:
		return GetUserDefaultUnitSystem()
	}
}

// currencyForRegion uses the existing dependency's regional data with a USD fallback.
func currencyForRegion(region string) string {
	region = strings.ToUpper(region)
	if len(region) != 2 {
		return "USD"
	}
	r, err := language.ParseRegion(region)
	if err != nil {
		return "USD"
	}
	if unit, ok := currency.FromRegion(r.Canonicalize()); ok {
		return unit.String()
	}
	return "USD"
}

// newCatalog binds static vocabulary without creating any data services.
func newCatalog() *engine.Catalog {
	c := engine.NewCatalog()
	for _, code := range modules.CurrencyCodes() {
		c.AddCurrency(code, false)
	}
	for _, code := range []string{"BTC", "ETH", "USDT", "BNB"} {
		c.AddCurrency(code, true)
	}
	return c
}

// numberOptions shares Calculator's effective persisted settings without rewriting them.
func numberOptions() engine.ParseOptions {
	decimalMode := calc.DecimalSeparatorSystem
	thousandsMode := calc.ThousandsSeparatorSystem
	if instance := plugin.GetPluginManager().GetPluginInstanceById(common.CalculatorPluginID); instance != nil && instance.Setting != nil {
		if value, ok := instance.Setting.Get("DecimalSeparator"); ok && value != "" {
			decimalMode = calc.DecimalSeparator(value)
		}
		if value, ok := instance.Setting.Get("ThousandsSeparator"); ok && value != "" {
			thousandsMode = calc.ThousandsSeparator(value)
		}
	}
	decimal := calc.GetDecimalSeparator(decimalMode)
	thousands := calc.GetThousandsSeparator(thousandsMode, decimal)
	if thousands == decimal {
		thousands = ""
	}
	return engine.ParseOptions{DecimalSeparator: decimal, ThousandsSeparator: thousands}
}

func (c *Converter) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	if strings.TrimSpace(query.Search) == "" {
		return plugin.QueryResponse{}
	}
	options := numberOptions()
	parsed, err := c.catalog.Parse(query.Search, options)
	if err != nil || !parsed.Domain {
		return plugin.QueryResponse{}
	}
	if parsed.Crypto && c.api.GetSetting(ctx, cryptoPriceSyncConsentSettingKey) != "true" {
		return plugin.NewQueryResponse([]plugin.QueryResult{c.buildCryptoConsentResult()})
	}
	prices := map[string]*big.Rat{}
	var updated int64
	if parsed.Money && c.currencyModule != nil {
		prices, updated = c.currencyModule.Snapshot()
	}
	if parsed.Crypto && c.cryptoModule != nil {
		for code, price := range c.cryptoModule.Snapshot() {
			prices[code] = price
		}
	}
	defaultCurrency := ""
	if parsed.Money {
		defaultCurrency = c.defaultCurrency(ctx)
	}
	evaluation, err := c.catalog.Evaluate(ctx, parsed, engine.Env{
		Now:               time.Now(),
		Local:             time.Local,
		DefaultCurrency:   defaultCurrency,
		DefaultUnitSystem: c.defaultUnitSystem(ctx),
		Prices:            prices,
		RateUpdatedAt:     updated,
	})
	if err != nil {
		return plugin.QueryResponse{}
	}
	presentation := c.catalog.Format(evaluation, engine.FormatOptions{DecimalSeparator: options.DecimalSeparator, ThousandsSeparator: options.ThousandsSeparator, Translate: func(key string) string { return c.api.GetTranslation(ctx, key) }})
	actions := []plugin.QueryResultAction{}
	for _, item := range []struct{ key, text, icon string }{
		{"plugin_converter_copy_result", presentation.Formatted, icons.ActionCopy},
		{"plugin_converter_copy_raw", presentation.Raw, icons.ActionCopyOriginal},
		{"plugin_converter_copy_question_answer", presentation.Expression + " = " + presentation.Formatted, icons.ActionCopyExpression},
	} {
		text := item.text
		actions = append(actions, plugin.QueryResultAction{Name: "i18n:" + item.key, Icon: icons.Get(item.icon), Action: func(context.Context, plugin.ActionContext) { clipboard.WriteText(text) }})
	}
	return plugin.QueryResponse{AutoRecordQueryHistory: true, Results: []plugin.QueryResult{{
		Title:       presentation.Formatted,
		Payloads:    []plugin.QueryResultPayload{{Type: plugin.ResultPayloadText, Text: presentation.Formatted}},
		SubTitle:    presentation.SubTitle,
		IdentityKey: query.Search,
		Icon:        icons.Get(icons.PluginConverter),
		Tails:       c.buildResultTails(ctx, presentation),
		Actions:     actions,
		Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"query": query.Search}},
	}}}
}

// buildCryptoConsentResult gates the first network access behind an explicit action.
func (c *Converter) buildCryptoConsentResult() plugin.QueryResult {
	return plugin.QueryResult{
		Id:       cryptoConsentResultID,
		Title:    "i18n:plugin_converter_crypto_consent_title",
		SubTitle: "i18n:plugin_converter_crypto_consent_subtitle",
		Icon:     icons.Get(icons.PluginConverter),
		Actions: []plugin.QueryResultAction{
			{
				Id:                     cryptoConsentActionID,
				Name:                   "i18n:plugin_converter_crypto_consent_allow",
				Icon:                   icons.Get(icons.ActionCorrect),
				IsDefault:              true,
				PreventHideAfterAction: true,
				Action: func(actionCtx context.Context, actionContext plugin.ActionContext) {
					saveResult := c.api.SetSetting(actionCtx, plugin.SetSettingOption{
						Key:     cryptoPriceSyncConsentSettingKey,
						Value:   "true",
						IsLocal: true,
					})
					if !saveResult.Success {
						c.api.ShowToastMsg(actionCtx, plugin.ShowToastMsgOption{Message: saveResult.ErrMsg})
						return
					}

					if updatable := c.api.GetUpdatableResult(actionCtx, actionContext.ResultId); updatable != nil {
						loadingTitle := c.api.GetTranslation(actionCtx, "plugin_converter_crypto_loading")
						emptyActions := []plugin.QueryResultAction{}
						updatable.Title = &loadingTitle
						updatable.Actions = &emptyActions
						c.api.UpdateResult(actionCtx, *updatable)
					}

					c.cryptoModule.StartPriceSyncSchedule(c.lifecycleCtx, func() {
						if c.api.GetUpdatableResult(c.lifecycleCtx, actionContext.ResultId) != nil {
							c.api.RefreshQuery(c.lifecycleCtx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
						}
					})
				},
			},
		},
	}
}

// buildResultTails shows auxiliary time information or the age of the price snapshot.
func (c *Converter) buildResultTails(ctx context.Context, result engine.Presentation) []plugin.QueryResultTail {
	if result.Weekday != "" {
		tails := []plugin.QueryResultTail{plugin.NewQueryResultTailText(result.Weekday)}
		if result.UTCOffset != "" {
			tails = append(tails, plugin.NewQueryResultTailText(result.UTCOffset))
		}
		return tails
	}
	if result.TimeZone != "" {
		return []plugin.QueryResultTail{plugin.NewQueryResultTailText(result.TimeZone)}
	}
	if !result.Currency {
		return nil
	}
	if network.IsOffline() && result.RateUpdatedAt != 0 {
		return []plugin.QueryResultTail{plugin.NewQueryResultTailText(c.api.GetTranslation(ctx, "ui_offline_title")), plugin.NewQueryResultTailText(fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_converter_rates_updated"), c.formatCurrencyRateUpdatedAgo(ctx, result.RateUpdatedAt)))}
	}
	if result.RateUpdatedAt == 0 {
		key := "plugin_converter_rates_fallback"
		if network.IsOffline() {
			key = "plugin_converter_rates_offline_fallback"
		}
		return []plugin.QueryResultTail{plugin.NewQueryResultTailText(c.api.GetTranslation(ctx, key))}
	}
	return []plugin.QueryResultTail{plugin.NewQueryResultTailText(fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_converter_rates_updated"), c.formatCurrencyRateUpdatedAgo(ctx, result.RateUpdatedAt)))}
}

func (c *Converter) formatCurrencyRateUpdatedAgo(ctx context.Context, updatedAt int64) string {
	// Keep this formatter local to converter currency tails. Reusing or changing
	// the global timestamp formatter would accidentally alter unrelated event
	// dates in history, screenshots, backups, and other plugins.
	elapsedSeconds := (util.GetSystemTimestamp() - updatedAt) / 1000
	if elapsedSeconds < 0 {
		elapsedSeconds = 0
	}

	if elapsedSeconds < 60 {
		return fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_converter_rates_updated_seconds_ago"), elapsedSeconds)
	}

	elapsedMinutes := elapsedSeconds / 60
	if elapsedMinutes < 60 {
		return fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_converter_rates_updated_minutes_ago"), elapsedMinutes)
	}

	elapsedHours := elapsedMinutes / 60
	return fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_converter_rates_updated_hours_ago"), elapsedHours)
}

// RestoreQueryResult re-evaluates the stored conversion expression.
func (c *Converter) RestoreQueryResult(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	query := strings.TrimSpace(request.Data["query"])
	if query == "" {
		query = strings.TrimSpace(request.IdentityKey)
	}
	if query == "" {
		return nil, fmt.Errorf("empty converter query in restore data")
	}

	// Query now returns a QueryResponse so query-scoped metadata can travel with
	// results. Restore only needs the first restored row, so unwrap Results
	// here instead of treating the response object like the old result slice.
	response := c.Query(ctx, plugin.Query{
		Type:     plugin.QueryTypeInput,
		RawQuery: query,
		Search:   query,
	})
	results := response.Results
	if len(results) == 0 {
		return nil, fmt.Errorf("no result for query: %s", query)
	}

	restored := results[0]
	if restored.Id == cryptoConsentResultID {
		return &restored, nil
	}
	restored.Title = fmt.Sprintf("%s: %s", query, restored.Title)
	return &restored, nil
}
