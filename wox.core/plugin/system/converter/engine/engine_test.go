package engine

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"
)

func fixture() (*Catalog, Env) {
	c := NewCatalog()
	prices := map[string]*big.Rat{}
	for code, price := range map[string]string{
		"USD": "1", "EUR": "2", "GBP": "1.25", "JPY": "0.01", "CNY": "0.125", "INR": "0.0125", "HKD": "0.125",
		"BTC": "80000", "ETH": "3000", "USDT": "1", "BNB": "850", "RUB": "0.01", "AUD": "0.5", "DKK": "0.15",
		"NZD": "1", "CAD": "1", "SGD": "1", "TWD": "1", "BRL": "1", "KRW": "0.00075", "THB": "0.03",
		"MYR": "0.2", "IDR": "0.00008", "VND": "0.00004",
	} {
		c.AddCurrency(code, code == "BTC" || code == "ETH" || code == "USDT" || code == "BNB")
		prices[code] = rational(price)
	}
	return c, Env{Now: time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC), Local: time.UTC, DefaultCurrency: "USD", Prices: prices}
}

// TestDefaultCurrencyConversions tests default currencies, explicit targets, rates, and output formatting.
func TestDefaultCurrencyConversions(t *testing.T) {
	c, env := fixture()
	env.Prices["BRL"] = rational("0.2")
	check := func(t *testing.T, input, want, defaultCurrency string) {
		t.Helper()
		testEnv := env
		testEnv.DefaultCurrency = defaultCurrency
		q, err := c.Parse(input, ParseOptions{DecimalSeparator: "."})
		if err != nil {
			t.Fatalf("parse %q: %v", input, err)
		}
		r, err := c.Evaluate(context.Background(), q, testEnv)
		if err != nil {
			t.Fatalf("evaluate %q: %v", input, err)
		}
		if p := c.Format(r, FormatOptions{}); p.Raw != want {
			t.Fatalf("%s, default %q: raw %q, want %q", input, defaultCurrency, p.Raw, want)
		}
	}
	for _, tc := range []struct{ input, raw string }{
		{"1 usd", "5 BRL"}, {"1usd", "5 BRL"}, {"1 eur", "10 BRL"},
		{"5 usd", "25 BRL"}, {"25 eur", "250 BRL"}, {"0.002 btc", "800 BRL"},
		{"0 usd", "0 BRL"}, {"-5 usd", "-25 BRL"}, {"-0.002 btc", "-800 BRL"},
		{"(5 usd)", "25 BRL"}, {"$5", "25 BRL"}, {"USD5", "25 BRL"},
		{"USD1K", "5000 BRL"}, {"$20 + 30", "250 BRL"},
		{"12% of (100 USD + 50 USD)", "90 BRL"},
		{"15% tip on 42 usd", "31.5 BRL"}, {"20% off 80 eur", "640 BRL"},
		{"5.005 usd to 2 dp", "25.03 BRL"},
		{"21 usd rounded up to nearest 5", "105 BRL"}, {"5 usd as number", "25"},
		{"21 usd to eur to nearest 5", "10 EUR"}, {"1.01 usd to eur to 2 dp", "0.51 EUR"},
		{"1 btc", "400000 BRL"}, {"1 eth", "15000 BRL"}, {"1 usdt", "5 BRL"}, {"1 bnb", "4250 BRL"},
		{"1 brl", "1 BRL"}, {"1 usd to eur", "0.5 EUR"}, {"1 btc to eur", "40000 EUR"},
		{"1 usd + 1 eur", "15 BRL"}, {"1 btc + 1", "800000 BRL"},
		{"1 + 1 btc", "800000 BRL"}, {"1 btc - 1", "0 BRL"},
		{"1 btc + 1 eth", "415000 BRL"}, {"1 usd + 0.001 btc", "405 BRL"},
		{"2 eur - 1 usd", "15 BRL"}, {"5 usd * 2", "50 BRL"}, {"5 usd / 2", "12.5 BRL"},
		{"10% of 20 eur", "20 BRL"}, {"(1 usd + 1 eur) * 2", "30 BRL"},
		{"1 usd + 1 eur to gbp", "2.4 GBP"}, {"1 btc + 1 to btc", "2 BTC"},
		{"8 usd/hour", "40 BRL/h"}, {"1 usd / 1 eur", "0.5"},
		{"-8 usd/hour", "-40 BRL/h"}, {"0 usd/hour", "0 BRL/h"},
		{"0.001 btc/hour", "400 BRL/h"},
		{"8 usd/hour + 2 eur/hour", "60 BRL/h"},
		{"8 usd/hour * 30 minutes", "20 BRL"},
		{"60 usd/hour to /minute", "5 BRL/min"},
		{"8 usd/hour to eur", "4 EUR/h"},
		{"60 usd/hour to eur/minute", "0.5 EUR/min"},
		{"2 usd/meter", "10 BRL/m"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			check(t, tc.input, tc.raw, "BRL")
		})
	}
	for _, tc := range []struct{ input, currency, raw string }{
		{"5 usd", "EUR", "2.5 EUR"}, {"5 usd", "USD", "5 USD"}, {"5 usd", "", "5 USD"},
		{"1 usd + 1 eur", "EUR", "1.5 EUR"}, {"1 usd + 1 eur", "USD", "3 USD"}, {"1 usd + 1 eur", "", "3 USD"},
		{"8 usd/hour", "EUR", "4 EUR/h"}, {"8 usd/hour", "USD", "8 USD/h"}, {"8 usd/hour", "", "8 USD/h"},
	} {
		check(t, tc.input, tc.raw, tc.currency)
	}
}

// TestCurrencyWeekMonthConversions tests currency and period conversions without intermediate rounding.
func TestCurrencyWeekMonthConversions(t *testing.T) {
	c, env := fixture()
	c.AddCurrency("CHF", false)
	env.Prices["CHF"] = rational("3")
	env.Prices["BRL"] = rational("0.2")
	env.DefaultCurrency = "BRL"
	for _, tc := range []struct{ input, number, currency, period string }{
		{"8 usd/week to eur/month", "52/3", "EUR", "mo"},
		{"8 usd/month to eur/week", "12/13", "EUR", "w"},
		{"8 usd/week to usd/month", "104/3", "USD", "mo"},
		{"8 usd/month to usd/week", "24/13", "USD", "w"},
		{"8 usd/week to /month", "520/3", "BRL", "mo"},
		{"8 usd/month to /week", "120/13", "BRL", "w"},
		{"-8 usd/week to eur/month", "-52/3", "EUR", "mo"},
		{"0 usd/month to eur/week", "0", "EUR", "w"},
		{"1.5 usd/week to eur/month", "13/4", "EUR", "mo"},
		{"0.001 btc/week to eur/month", "520/3", "EUR", "mo"},
		{"8 chf/week to usd/month", "104", "USD", "mo"},
		{"8 usd/week to chf/month", "104/9", "CHF", "mo"},
		{"8 chf/month to usd/week", "72/13", "USD", "w"},
		{"8 usd/month to chf/week", "8/13", "CHF", "w"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatalf("parse %q: %v", tc.input, err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatalf("evaluate %q: %v", tc.input, err)
			}
			if r.Value.Number.Cmp(rational(tc.number)) != 0 || !sameUnit(r.Value.Unit, Unit{tc.currency: 1, tc.period: -1}) {
				t.Fatalf("got %s %v, want %s %s/%s", r.Value.Number, r.Value.Unit, tc.number, tc.currency, tc.period)
			}
		})
	}
}

// TestCurrencyWeekMonthMissingPrices tests errors for missing, zero, and negative prices.
func TestCurrencyWeekMonthMissingPrices(t *testing.T) {
	for _, input := range []string{"8 usd/week to eur/month", "8 usd/month to eur/week"} {
		for _, code := range []string{"USD", "EUR"} {
			for _, price := range []*big.Rat{nil, rational("0"), rational("-1")} {
				c, env := fixture()
				env.Prices[code] = price
				q, err := c.Parse(input, ParseOptions{DecimalSeparator: "."})
				if err != nil {
					t.Fatalf("parse %q: %v", input, err)
				}
				_, err = c.Evaluate(context.Background(), q, env)
				if e, ok := err.(*Error); !ok || e.Kind != Unavailable {
					t.Fatalf("%s, %s price %v: got %v, want unavailable", input, code, price, err)
				}
			}
		}
	}
}

// TestCurrencySpecialRateFactors keeps currency prices in compound period conversions.
func TestCurrencySpecialRateFactors(t *testing.T) {
	c, env := fixture()
	c.AddCurrency("CHF", false)
	env.Prices["CHF"] = rational("3")
	env.Prices["BRL"] = rational("0.2")
	env.DefaultCurrency = "BRL"
	for _, tc := range []struct {
		input, number string
		unit          Unit
	}{
		{"8 usd*week/workday", "40", Unit{"BRL": 1, "w": 1, "workday": -1}},
		{"8 usd*week/workday to chf", "8/3", Unit{"CHF": 1, "w": 1, "workday": -1}},
		{"8 chf*mo/week to usd", "24", Unit{"USD": 1, "mo": 1, "w": -1}},
	} {
		q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
		if err != nil {
			t.Fatalf("parse %q: %v", tc.input, err)
		}
		want := rational(tc.number)
		r, err := c.Evaluate(context.Background(), q, env)
		if err != nil {
			t.Fatalf("evaluate %q: %v", tc.input, err)
		}
		if r.Value.Number.Cmp(want) != 0 || !sameUnit(r.Value.Unit, tc.unit) {
			t.Fatalf("%s: got %s %v, want %s %v", tc.input, r.Value.Number, r.Value.Unit, want, tc.unit)
		}
	}
	for _, period := range []Unit{{"w": 1, "workday": -1}, {"mo": 1, "w": -1}} {
		for _, code := range []string{"USD", "CHF"} {
			period[code] = 1
			for _, price := range []*big.Rat{nil, rational("0"), rational("-1")} {
				env.Prices[code] = price
				_, err := c.factor(period, env)
				if e, ok := err.(*Error); !ok || e.Kind != Unavailable {
					t.Fatalf("%s price %v in %v: got %v, want unavailable", code, price, period, err)
				}
			}
			delete(period, code)
		}
	}
}

// TestZeroExponentCurrencyFactor tests that a zero exponent needs no currency price.
func TestZeroExponentCurrencyFactor(t *testing.T) {
	c, env := fixture()
	delete(env.Prices, "EUR")
	for _, tc := range []struct {
		unit Unit
		want int64
	}{{Unit{"EUR": 0}, 1}, {Unit{"USD": 1, "EUR": 0}, 1}, {Unit{"w": 1, "workday": -1, "EUR": 0}, 5}} {
		got, err := c.factor(tc.unit, env)
		if err != nil || got.Cmp(big.NewRat(tc.want, 1)) != 0 {
			t.Fatalf("%v: got %v, error %v, want %d", tc.unit, got, err, tc.want)
		}
	}
}

// TestCompatibilityCorpus is executable documentation; rates and time never depend on network or wall time.
func TestCompatibilityCorpus(t *testing.T) {
	c, env := fixture()
	for _, tc := range []struct{ input, raw string }{
		{"10ft in m", "3.048 m"}, {"100 usd in gbp", "80 GBP"}, {"52% of 900", "468"},
		{"square root of 625", "25"}, {"cube root of 27", "3"}, {"2 power 10", "1024"}, {"4 power 6", "4096"}, {"60 + 74", "134"},
		{"workhours in 2023", "2080 h"}, {"55h in workdays", "6.875 workday"}, {"2 inches in px at 72 ppi", "144 px"},
		{"20% off 80", "64"}, {"15% tip on 42", "6.3"}, {"ratio of 3 to 5", "0.6"}, {"USD1K", "1000 USD"}, {"10K", "10000"},
		{"10 usd in gbp", "8 GBP"}, {"45 jpy to inr", "36 INR"}, {"5 btc in gbp", "320000 GBP"},
		{"10k yen to eur", "50 EUR"}, {"10 cad to yuan", "80 CNY"},
		{"10 YEN to RMB", "0.8 CNY"}, {"1 renminbi to 日圓", "12.5 JPY"},
		{"100 人民币 to 日元", "1250 JPY"}, {"100 円 to 人民幣", "8 CNY"},
		{"10 sterling to 美元", "12.5 USD"}, {"10 加元 to 歐元", "5 EUR"}, {"100 港币 to 澳元", "25 AUD"},
		{"10 新台幣 to 新加坡元", "10 SGD"}, {"80 印度盧比 to USD", "1 USD"}, {"100 rubles to usd", "1 USD"},
		{"1000 won to baht", "25 THB"}, {"10 ringgit to 美金", "2 USD"}, {"10000 rupiah to đồng", "20000 VND"},
		{"1 pound to g", "453.59237 g"},
		{"23C to F", "73.4 °F"}, {"29 inches to cm", "73.66 cm"}, {"4 feet to cm", "121.92 cm"},
		{"3 teaspoon in ml", "14.78676478125 ml"}, {"32% of 5", "1.6"}, {"8 dollars/hour in gbp", "6.4 GBP/h"}, {"19m + 47%", "27.93 min"},
		{"(100 USD + 50 EUR) * 2 to CNY", "3200 CNY"}, {"(1h + 30min) / 2 to minutes", "45 min"},
		{"(2 inches + 1 inch) in px at 72 ppi", "216 px"}, {"8 dollars/hour * 5 hours in gbp", "32 GBP"},
		{"8 dollars/hour * 30 minutes in gbp", "3.2 GBP"}, {"12% of $321 in jpy", "3852 JPY"}, {"12% of (100 USD + 50 USD)", "18 USD"},
		{"1 USD + 2 USD * 3", "7 USD"}, {"-(1 USD + 2 USD)", "-3 USD"},
		{"1km / 500m", "2"}, {"2 meters * 3 meters", "6 m²"}, {"50 EUR = ? USD", "100 USD"},
		{"0xff to dec", "255"}, {"255 dec to hex", "FF"}, {"17 oct to dec", "15"}, {"FF hex to dec", "255"},
		{"32 bytes to gb", "0.000000032 GB"}, {"32bytes =? gb", "0.000000032 GB"}, {"1 GB to MiB", "953.67431640625 MiB"},
		{"1 gigabyte to gibibyte", "0.9313225746154785 GiB"}, {"32 b to bytes", "32 B"},
		{"5 m/s - 36 km/h", "-18 km/h"}, {"36 km/h - 5 m/s", "18 km/h"},
		{"5 m/s + 36 km/h", "54 km/h"}, {"2 GB/s - 60 GB/min", "60 GB/min"},
		{"500 Mbps in MBps", "62.5 MB/s"}, {"62.5 MBps in Mbps", "500 Mbit/s"},
		{"500 Mbps in MB/s", "62.5 MB/s"}, {"62.5 MB/s in Mbps", "500 Mbit/s"},
		{"500 mbps in MBps", "62.5 MB/s"}, {"500 Mbps", "500 Mbit/s"},
		{"1 MBps + 8 Mbps in MBps", "2 MB/s"}, {"8 Mbps * 2 s in MB", "2 MB"},
		{"1 MBps / 8 Mbps", "1"}, {"time to download 8 MB at 8 MBps", "1 s"},
		{"time to download 8 MB at 8 Mbps", "8 s"},
		{"32f to c", "0 °C"}, {"1h", "60 min"}, {"1 week", "7 d"}, {"10 days", "1.4285714285714286 w"},
		{"1/3 to 2 dp", "0.33"}, {"π to 5 digits", "3.14159"}, {"pi to 5 digits", "3.14159"},
		{"2/3 to 2 dp", "0.67"}, {"1 to 2 dp", "1.00"}, {"2/3 to 0 dp", "1"},
		{"21 rounded up to nearest 5", "25"}, {"17 rounded down to nearest 3", "15"},
		{"20 rounded up to nearest 5", "20"}, {"37 to nearest 10", "40"},
		{"meters in 10 km", "10000 m"}, {"days in 3 weeks", "21 d"}, {"seconds in a day", "86400 s"},
		{"300 + 20 km", "320 km"}, {"$20 + 30", "50 USD"}, {"20 km + 300", "320 km"}, {"30 + $20", "50 USD"},
		{"cmFpbDE2Mw==", "rail163"}, {"aGVsbG8=", "hello"}, {"cmFpbDE2Mw", "rail163"},
		{"base64 decode aGVsbG8=", "hello"}, {"aGVsbG8= to text", "hello"}, {"hello to base64", "aGVsbG8="},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, e := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if e != nil {
				t.Fatal(e)
			}
			r, e := c.Evaluate(context.Background(), q, env)
			if e != nil {
				t.Fatal(e)
			}
			p := c.Format(r, FormatOptions{})
			if p.Raw != tc.raw {
				t.Fatalf("raw %q, want %q (display %q)", p.Raw, tc.raw, p.Formatted)
			}
		})
	}
}

// TestUnixDateTime covers the local result, copy values, and the offset at each instant.
func TestUnixDateTime(t *testing.T) {
	c, env := fixture()
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input, formatted, raw, offset string
		location                      *time.Location
	}{
		{"1793425414 to datetime", "2026-10-31 13:43:34", "2026-10-31T13:43:34+08:00", "UTC+08:00", shanghai},
		{"1793425414000 as datetime", "2026-10-31 13:43:34", "2026-10-31T13:43:34+08:00", "UTC+08:00", shanghai},
		{"1793425414 to dt", "2026-10-31 13:43:34", "2026-10-31T13:43:34+08:00", "UTC+08:00", shanghai},
		{"1793425414000 as dt", "2026-10-31 13:43:34", "2026-10-31T13:43:34+08:00", "UTC+08:00", shanghai},
		{"1730611800 to datetime", "2024-11-03 01:30:00", "2024-11-03T01:30:00-04:00", "UTC-04:00", newYork},
		{"1730615400 to datetime", "2024-11-03 01:30:00", "2024-11-03T01:30:00-05:00", "UTC-05:00", newYork},
		{"-1 to datetime", "1970-01-01 07:59:59", "1970-01-01T07:59:59+08:00", "UTC+08:00", shanghai},
	} {
		t.Run(tc.input, func(t *testing.T) {
			env.Local = tc.location
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil || !q.Domain {
				t.Fatalf("parse: %v, query: %+v", err, q)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			p := c.Format(r, FormatOptions{})
			if p.Formatted != tc.formatted || p.Raw != tc.raw || p.SubTitle != "" || p.TimeZone != "" || p.UTCOffset != tc.offset {
				t.Fatalf("unexpected presentation: %+v", p)
			}
		})
	}
	for _, input := range []string{"1 km to datetime", "999999999999999999999999 to datetime", "1 km to dt", "999999999999999999999999 as dt"} {
		q, err := c.Parse(input, ParseOptions{DecimalSeparator: "."})
		if err == nil {
			_, err = c.Evaluate(context.Background(), q, env)
		}
		if err == nil {
			t.Errorf("accepted invalid datetime input %q", input)
		}
	}
}

// TestUnixDatePresentation shows the timestamp's local offset without changing date-only results.
func TestUnixDatePresentation(t *testing.T) {
	c, env := fixture()
	for _, tc := range []struct {
		input, location, formatted, raw, offset, weekday string
	}{
		{"1793471400 as date", "Asia/Shanghai", "2026-11-01", "2026-11-01", "UTC+08:00", "Sun"},
		{"1793471400000 to date", "Asia/Shanghai", "2026-11-01", "2026-11-01", "UTC+08:00", "Sun"},
		{"1730611800 to date", "America/New_York", "2024-11-03", "2024-11-03", "UTC-04:00", "Sun"},
		{"1730615400 to date", "America/New_York", "2024-11-03", "2024-11-03", "UTC-05:00", "Sun"},
		{"2026-11-01", "Asia/Shanghai", "2026-11-01", "2026-11-01", "", "Sun"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			var err error
			env.Local, err = time.LoadLocation(tc.location)
			if err != nil {
				t.Fatal(err)
			}
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			p := c.Format(r, FormatOptions{})
			if p.Formatted != tc.formatted || p.Raw != tc.raw || p.SubTitle != "" || p.TimeZone != "" || p.UTCOffset != tc.offset || p.Weekday != tc.weekday {
				t.Fatalf("unexpected presentation: %+v", p)
			}
		})
	}
	q, err := c.Parse("1793471400 as date", ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	env.Local, err = time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Evaluate(context.Background(), q, env)
	if err != nil {
		t.Fatal(err)
	}
	p := c.Format(r, FormatOptions{Translate: func(key string) string {
		if key == "ui_weekday_sun" {
			return "周日"
		}
		return key
	}})
	if p.Weekday != "周日" || p.Formatted != "2026-11-01" {
		t.Fatalf("unexpected localized presentation: %+v", p)
	}
}

// TestWeekdayPresentation keeps weekday hints separate across date and time results.
func TestWeekdayPresentation(t *testing.T) {
	c, env := fixture()
	for _, tc := range []struct{ input, formatted, weekday string }{
		{"today", "2026-09-08", "Tue"},
		{"today + 3 weeks", "2026-09-29", "Tue"},
		{"date in Vancouver", "2026-09-08", "Tue"},
		{"2019-04-01T15:30:00 to date", "2019-04-01", "Mon"},
		{"time in Tokyo", "21:00", "Tue"},
		{"3pm GMT+8 to Paris", "09:00 (2026-09-08)", "Tue"},
		{"1793425414 to datetime", "2026-10-31 05:43:34", "Sat"},
		{"March 12, 2023 as EEEE, MMM d, yyyy", "Sunday, Mar 12, 2023", ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			p := c.Format(r, FormatOptions{})
			if p.Formatted != tc.formatted || p.Weekday != tc.weekday {
				t.Fatalf("unexpected presentation: %+v", p)
			}
		})
	}
}

func TestTimeCorpus(t *testing.T) {
	c, env := fixture()
	for _, tc := range []struct{ input, raw string }{
		{"5pm ldn in sf", "2026-09-08T09:00:00-07:00"}, {"time in tokyo", "2026-09-08T21:00:00+09:00"},
		{"now in sf", "2026-09-08T05:00:00-07:00"}, {"NOW in America/Los_Angeles", "2026-09-08T05:00:00-07:00"},
		{"monday in 3 weeks", "2026-10-05"}, {"Monday in 3 days", "2026-09-14"}, {"days until 31 Mar", "204 d"},
		{"time diff Paris", "2 h"}, {"diff Paris", "2 h"}, {"time in 4 hours", "2026-09-08T16:00:00Z"},
		{"time in 4 hours in San Francisco", "2026-09-08T09:00:00-07:00"},
		{"2024-03-15T14:30:00Z", "2024-03-15T14:30:00Z"}, {"August 5 + 5", "2026-08-10"}, {"3:45pm + 5", "20:45"},
		{"time in São Paulo", "2026-09-08T09:00:00-03:00"}, {"time in JFK", "2026-09-08T08:00:00-04:00"},
		{"Time in Dubai", "2026-09-08T16:00:00+04:00"}, {"Days until 25 Dec", "108 d"}, {"35 days ago", "2026-08-04"},
		{"2026-09-08 2 am ist to cet", "2026-09-07T22:30:00+02:00"}, {"2 am ist to cet", "2026-09-07T22:30:00+02:00"},
		{"3:30 pm in tokyo", "2026-09-08T06:30:00Z"}, {"2 am in ist to cet", "2026-09-07T22:30:00+02:00"}, {"3pm in Tokyo", "2026-09-08T06:00:00Z"}, {"2026-01-08 2 am ist to cet", "2026-01-07T21:30:00+01:00"},
		{"3pm GMT+8 to Paris", "2026-09-08T09:00:00+02:00"},
		{"7:30am LAX to Japan", "2026-09-08T23:30:00+09:00"},
		{"Tokyo time", "2026-09-08T21:00:00+09:00"},
		{"time difference between Seattle and Moscow", "10 h"},
		{"difference between PDT & AEST", "17 h"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, e := c.Parse(tc.input, ParseOptions{})
			if e != nil {
				t.Fatal(e)
			}
			r, e := c.Evaluate(context.Background(), q, env)
			if e != nil {
				t.Fatal(e)
			}
			if got := c.Format(r, FormatOptions{}).Raw; got != tc.raw {
				t.Fatalf("got %q, want %q", got, tc.raw)
			}
		})
	}
}

func TestBase64Text(t *testing.T) {
	c, env := fixture()
	for _, tc := range []struct{ input, raw, target string }{
		{"cmFpbDE2Mw==", "rail163", "text"},
		{"cmFpbDE2Mw", "rail163", "text"},
		{"aGVsbG8=", "hello", "text"},
		{"5L2g5aW9", "你好", "text"},
		{"SGVsbG8gV29ybGQ=", "Hello World", "text"},
		{"base64 aGVsbG8=", "hello", "text"},
		{"base64 decode YQ==", "a", "text"},
		{"YQ== to text", "a", "text"},
		{"hello to base64", "aGVsbG8=", "base64"},
		{"hello world as base64", "aGVsbG8gd29ybGQ=", "base64"},
		{"base64 encode 你好", "5L2g5aW9", "base64"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if !q.Domain {
				t.Fatal("expected domain query")
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			p := c.Format(r, FormatOptions{})
			if p.Raw != tc.raw || p.Formatted != tc.raw {
				t.Fatalf("got %q, want %q", p.Raw, tc.raw)
			}
			if r.Target != tc.target {
				t.Fatalf("target %q, want %q", r.Target, tc.target)
			}
		})
	}
	for _, input := range []string{"hello", "Password", "YWJj", "YQ==", "AAAAAA==", "100+100=", "1+1", "test"} {
		t.Run("reject "+input, func(t *testing.T) {
			q, err := c.Parse(input, ParseOptions{})
			if err == nil && q != nil && q.root != nil && q.root.value.Kind == Text {
				t.Fatalf("auto-detected %q as %q", input, q.root.value.Text)
			}
		})
	}
}

func TestInvalidAndResourceLimits(t *testing.T) {
	c, env := fixture()
	for _, input := range []string{"(1 USD + 2 USD", "1 USD +", "1 USD / 0", "1 USD + 2 meters", "1km/h in m", "2 meters^2 in ft", "2^100000", "(2^4096)^4096", "sqrt(-1)", "sin(1;2)", "2026-03-29 02:30 Europe/Berlin to UTC", "2026-10-25 02:30 Europe/Berlin to UTC", "2026-02-30 2 am ist to cet", "time in nowhere-invalid", "1/3 to 65 dp", "now to 2 dp", "21 rounded up to nearest 0", "now rounded up to nearest 5", "meters in 10 kg", "difference between Seattle", "time difference between nowhere and Paris", strings.Repeat("(", 65) + "1" + strings.Repeat(")", 65), strings.Repeat("9", 4097)} {
		t.Run(input[:min(len(input), 80)], func(t *testing.T) {
			q, e := c.Parse(input, ParseOptions{})
			if e == nil {
				_, e = c.Evaluate(context.Background(), q, env)
			}
			if e == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestLocaleAndPresentation(t *testing.T) {
	c, env := fixture()
	q, e := c.Parse("1.000,50 EUR in USD", ParseOptions{ThousandsSeparator: ".", DecimalSeparator: ","})
	if e != nil {
		t.Fatal(e)
	}
	r, e := c.Evaluate(context.Background(), q, env)
	if e != nil {
		t.Fatal(e)
	}
	p := c.Format(r, FormatOptions{ThousandsSeparator: ".", DecimalSeparator: ","})
	if p.Raw != "2001 USD" || p.Formatted != "$2.001" {
		t.Fatalf("%+v", p)
	}
	q, e = c.Parse("145 mins to timespan", ParseOptions{})
	if e != nil {
		t.Fatal(e)
	}
	r, e = c.Evaluate(context.Background(), q, env)
	if e != nil {
		t.Fatal(e)
	}
	if got := c.Format(r, FormatOptions{}).Formatted; got != "2 hours 25 minutes" {
		t.Fatal(got)
	}
	for _, input := range []string{"cot(1)", "csc(1)", "sinh(1)", "acos(0)"} {
		q, e = c.Parse(input, ParseOptions{})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = c.Evaluate(context.Background(), q, env); e != nil {
			t.Fatal(e)
		}
	}
}

func FuzzParseEvaluate(f *testing.F) {
	for _, s := range []string{"(1h + 30min) / 2", "2 am ist to cet", "12% of $321 in jpy", "1.000,50 EUR"} {
		f.Add(s)
	}
	c, env := fixture()
	f.Fuzz(func(t *testing.T, s string) {
		q, err := c.Parse(s, ParseOptions{})
		if err == nil {
			r, err := c.Evaluate(context.Background(), q, env)
			if err == nil {
				c.Format(r, FormatOptions{})
			}
		}
	})
}

// TestTypeMatrix exercises allowed temporal operations and explicit dimensional rejection.
func TestTypeMatrix(t *testing.T) {
	c, env := fixture()
	for _, tc := range []struct{ input, raw string }{
		{"August 5 - August 1", "4 d"},
		{"2026-09-08T12:00:00Z - 2026-09-08T11:59:59Z", "1 s"},
		{"2026-09-08T12:00:00Z + 1h", "2026-09-08T13:00:00Z"},
		{"01:00 - 23:00", "-22 h"}, {"(11pm + 2h)", "01:00 (+1 d)"},
		{"(August 5 + 2 months)", "2026-10-05"}, {"(2 months + 3 months) * 2", "10 months 0 days"},
		{"2026-09-08T12:00:00Z + 2 months", "2026-11-08T12:00:00Z"},
		{"2026-09-08T12:00:00.123Z + 2 months", "2026-11-08T12:00:00.123Z"},
		{"32f - 0c", "0 deltaF"}, {"32f + 5c", "41 °F"}, {"5 deltaC to deltaF", "9 deltaF"},
		{"10% + 20%", "0.3"}, {"10% * 20%", "0.02"}, {"100 USD / 50 EUR", "1"},
		{"1km/h in m/s", "0.2777777777777778 m/s"}, {"10 in to cm", "25.4 cm"},
		{"sqrt(4 meters^2)", "2 m"}, {"cube root of 8 meters^3", "2 m"}, {"0.1 USD + 0.2 USD", "0.3 USD"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, e := c.Parse(tc.input, ParseOptions{})
			if e != nil {
				t.Fatal(e)
			}
			r, e := c.Evaluate(context.Background(), q, env)
			if e != nil {
				t.Fatal(e)
			}
			if p := c.Format(r, FormatOptions{}); p.Raw != tc.raw {
				t.Fatalf("got %q want %q", p.Raw, tc.raw)
			}
		})
	}
	for _, input := range []string{"2026-09-08T12:00:00Z + 2", "August 5 * 2", "August 5 + August 1", "32f * 2", "32f + 10%", "2 months / 2", "-(August 5)", "1h + 1km + 1m"} {
		q, e := c.Parse(input, ParseOptions{})
		if e == nil {
			_, e = c.Evaluate(context.Background(), q, env)
		}
		if e == nil {
			t.Errorf("expected rejection: %s", input)
		}
	}
}

func TestFractionalTimespanAndErrorKinds(t *testing.T) {
	c, env := fixture()
	q, err := c.Parse("500ms to timespan", ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Evaluate(context.Background(), q, env)
	if err != nil {
		t.Fatal(err)
	}
	if p := c.Format(r, FormatOptions{}); p.Formatted != "0.5 s" || p.Raw != "0.5 s" {
		t.Fatalf("fractional duration lost: %+v", p)
	}
	q, err = c.Parse("sqrt(-1)", ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Evaluate(context.Background(), q, env)
	if e, ok := err.(*Error); !ok || e.Kind != Invalid {
		t.Fatalf("untyped domain error: %v", err)
	}
}

// TestInstantExpressions fixes the clock and zone to verify elapsed arithmetic.
func TestInstantExpressions(t *testing.T) {
	c, env := fixture()
	env.Local = time.FixedZone("test", 8*3600)
	env.Now = time.Date(2026, 6, 10, 16, 0, 0, 0, env.Local)
	for _, tc := range []struct{ input, raw string }{
		{"now + 4d17h", "2026-06-15T09:00:00+08:00"},
		{"2026-06-14 16:00 - now", "345600 s"},
		{"now - 4d17h", "2026-06-05T23:00:00+08:00"},
		{"NOW - now", "0 s"},
		{"now + (4d17h * 2)", "2026-06-20T02:00:00+08:00"},
		{"(2026-06-14 16:00 - now) to hours", "96 h"},
		{"now + 1h30m15s", "2026-06-10T17:30:15+08:00"},
		{"now + 4d 17h", "2026-06-15T09:00:00+08:00"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Format(r, FormatOptions{}).Raw; got != tc.raw {
				t.Fatalf("got %q, want %q", got, tc.raw)
			}
		})
	}
	env.Local, _ = time.LoadLocation("Europe/Berlin")
	for _, input := range []string{"now + 4d17kg", "now + 4d17", "2026-02-30 16:00 - now", "2026-03-29 02:30 - now", "2026-10-25 02:30 - now"} {
		q, err := c.Parse(input, ParseOptions{DecimalSeparator: "."})
		if err == nil {
			_, err = c.Evaluate(context.Background(), q, env)
		}
		if err == nil {
			t.Errorf("accepted invalid expression %q", input)
		}
	}
}

// TestInstantMonthOffsetsClampToMonthEnd checks that month offsets on an instant keep the day inside
// the target month, the same way they do on a date.
func TestInstantMonthOffsetsClampToMonthEnd(t *testing.T) {
	c, env := fixture()
	env.Local = time.FixedZone("test", 8*3600)
	env.Now = time.Date(2026, 1, 31, 16, 0, 0, 0, env.Local)
	for _, tc := range []struct{ input, raw string }{
		{"now + 1 month", "2026-02-28T16:00:00+08:00"},
		{"now + 3 months", "2026-04-30T16:00:00+08:00"},
		{"now - 2 months", "2025-11-30T16:00:00+08:00"},
		{"now + 1 month 1 day", "2026-03-01T16:00:00+08:00"},
		{"2026-03-31 09:00 - 1 month", "2026-02-28T09:00:00+08:00"},
		{"2028-01-31 09:00 + 1 month", "2028-02-29T09:00:00+08:00"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Format(r, FormatOptions{}).Raw; got != tc.raw {
				t.Fatalf("got %q, want %q", got, tc.raw)
			}
		})
	}

	// Month arithmetic must keep the wall-clock time independent of DST transitions.
	// Europe/Berlin falls back on 2026-10-25 at 01:00 UTC (03:00 CEST -> 02:00 CET).
	var berlinErr error
	env.Local, berlinErr = time.LoadLocation("Europe/Berlin")
	if berlinErr != nil {
		t.Fatal(berlinErr)
	}
	for _, tc := range []struct {
		nowUTC string
		input  string
		raw    string
	}{
		// Before fall-back (02:30 CEST = 00:30 UTC): +1 month lands in CET.
		{"2026-10-25T00:30:00Z", "now + 1 month", "2026-11-25T02:30:00+01:00"},
		// After fall-back (02:30 CET = 01:30 UTC): same local clock, same result.
		{"2026-10-25T01:30:00Z", "now + 1 month", "2026-11-25T02:30:00+01:00"},
		// -1 month from CEST side lands in CEST (September is still CEST).
		{"2026-10-25T00:30:00Z", "now - 1 month", "2026-09-25T02:30:00+02:00"},
		// -1 month from CET side: same local clock, same result.
		{"2026-10-25T01:30:00Z", "now - 1 month", "2026-09-25T02:30:00+02:00"},
	} {
		nowUTC, _ := time.Parse(time.RFC3339, tc.nowUTC)
		env.Now = nowUTC
		t.Run(tc.nowUTC+"/"+tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Format(r, FormatOptions{}).Raw; got != tc.raw {
				t.Fatalf("got %q, want %q", got, tc.raw)
			}
		})
	}

	// Atlantic/Azores has a DST gap at midnight on March 31; + 2 months from Jan 31 must still land there.
	azoresLoc, azoresErr := time.LoadLocation("Atlantic/Azores")
	if azoresErr != nil {
		t.Fatal(azoresErr)
	}
	env.Local = azoresLoc
	t.Run("Azores/2024-01-31+2months", func(t *testing.T) {
		q, err := c.Parse("2024-01-31 12:00 + 2 months", ParseOptions{DecimalSeparator: "."})
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.Evaluate(context.Background(), q, env)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Format(r, FormatOptions{}).Raw; got != "2024-03-31T12:00:00Z" {
			t.Fatalf("got %q, want %q", got, "2024-03-31T12:00:00Z")
		}
	})

	// America/Santiago: the intermediate step (Sep 8 at 00:30) falls in the spring-forward gap,
	// but the final result (Sep 9 at 00:30) is valid.
	santiagoLoc, santiagoErr := time.LoadLocation("America/Santiago")
	if santiagoErr != nil {
		t.Fatal(santiagoErr)
	}
	env.Local = santiagoLoc
	t.Run("Santiago/2024-08-08+1month1day", func(t *testing.T) {
		q, err := c.Parse("2024-08-08 00:30 + 1 month 1 day", ParseOptions{DecimalSeparator: "."})
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.Evaluate(context.Background(), q, env)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Format(r, FormatOptions{}).Raw; got != "2024-09-09T00:30:00-03:00" {
			t.Fatalf("got %q, want %q", got, "2024-09-09T00:30:00-03:00")
		}
	})
}

// TestInstantYearOffsetsKeepClockTime checks that whole years on an instant are calendar years.
func TestInstantYearOffsetsKeepClockTime(t *testing.T) {
	c, env := fixture()
	env.Local = time.FixedZone("test", 8*3600)
	env.Now = time.Date(2028, 2, 29, 12, 0, 0, 0, env.Local)
	for _, tc := range []struct{ input, raw string }{
		{"now + 1 year", "2029-02-28T12:00:00+08:00"},
		{"now - 1 year", "2027-02-28T12:00:00+08:00"},
		{"now + 4 years", "2032-02-29T12:00:00+08:00"},
		{"2026-06-10 16:00 + 2 years", "2028-06-10T16:00:00+08:00"},
		{"now + 1 year 2 months", "2029-04-29T12:00:00+08:00"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Format(r, FormatOptions{}).Raw; got != tc.raw {
				t.Fatalf("got %q, want %q", got, tc.raw)
			}
		})
	}

	// Year arithmetic must keep the wall-clock time independent of DST transitions, and
	// adding zero years must return the original instant unchanged (even at an ambiguous time).
	// Europe/Berlin falls back on 2026-10-25 at 01:00 UTC (03:00 CEST -> 02:00 CET).
	var berlinErr error
	env.Local, berlinErr = time.LoadLocation("Europe/Berlin")
	if berlinErr != nil {
		t.Fatal(berlinErr)
	}
	for _, tc := range []struct {
		nowUTC string
		input  string
		raw    string
	}{
		// +0 years must return the original instant, even at the ambiguous fall-back hour.
		{"2026-10-25T00:30:00Z", "now + 0 years", "2026-10-25T02:30:00+02:00"},
		{"2026-10-25T01:30:00Z", "now + 0 years", "2026-10-25T02:30:00+01:00"},
		// -0 years likewise.
		{"2026-10-25T00:30:00Z", "now - 0 years", "2026-10-25T02:30:00+02:00"},
		// +1 year from the CEST side keeps the clock time.
		{"2026-10-25T00:30:00Z", "now + 1 year", "2027-10-25T02:30:00+02:00"},
		// +1 year from the CET side: same local clock, same result.
		{"2026-10-25T01:30:00Z", "now + 1 year", "2027-10-25T02:30:00+02:00"},
		// -1 year from CEST side.
		{"2026-10-25T00:30:00Z", "now - 1 year", "2025-10-25T02:30:00+02:00"},
	} {
		nowUTC, _ := time.Parse(time.RFC3339, tc.nowUTC)
		env.Now = nowUTC
		t.Run(tc.nowUTC+"/"+tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Format(r, FormatOptions{}).Raw; got != tc.raw {
				t.Fatalf("got %q, want %q", got, tc.raw)
			}
		})
	}

	// Guatemala covers a DST transition on the target date: 2006-04-30 falls in CDT (UTC-5).
	// 12:00 is not in a gap, so evaluation must succeed.
	var guatemalaErr error
	env.Local, guatemalaErr = time.LoadLocation("America/Guatemala")
	if guatemalaErr != nil {
		t.Fatal(guatemalaErr)
	}
	t.Run("Guatemala/2005-04-30 12:00 + 1 year", func(t *testing.T) {
		q, err := c.Parse("2005-04-30 12:00 + 1 year", ParseOptions{DecimalSeparator: "."})
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.Evaluate(context.Background(), q, env)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Format(r, FormatOptions{}).Raw; got != "2006-04-30T12:00:00-05:00" {
			t.Fatalf("got %q, want %q", got, "2006-04-30T12:00:00-05:00")
		}
	})

	// Santiago covers a DST transition that creates a gap on the target date: clocks in
	// America/Santiago spring forward past midnight on 2026-09-06.
	// 00:30 on that date does not exist, so localInstant must return an error.
	var santiagoErr error
	env.Local, santiagoErr = time.LoadLocation("America/Santiago")
	if santiagoErr != nil {
		t.Fatal(santiagoErr)
	}
	t.Run("Santiago/2025-09-06 00:30 + 1 year", func(t *testing.T) {
		q, err := c.Parse("2025-09-06 00:30 + 1 year", ParseOptions{DecimalSeparator: "."})
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Evaluate(context.Background(), q, env)
		if err == nil {
			t.Fatal("want error for nonexistent local time 2026-09-06 00:30 in America/Santiago, got nil")
		}
	})
}

// TestTemporalQueriesUseLocalZoneAliases uses a reference instant whose local date differs from UTC.
func TestTemporalQueriesUseLocalZoneAliases(t *testing.T) {
	c, env := fixture()
	var err error
	env.Local, err = time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	env.Now = time.Date(2026, 9, 8, 4, 30, 0, 0, time.UTC)
	for _, tc := range []struct{ input, raw string }{
		{"time in local", "2026-09-07T21:30:00-07:00"},
		{"date in here", "2026-09-07"},
		{"2026-09-08 09:00 HERE to UTC", "2026-09-08T16:00:00Z"},
		{"2026-09-08 09:00 UTC to local", "2026-09-08T02:00:00-07:00"},
		{"time difference between here and UTC", "7 h"},
		{"time in local 30 minutes from now", "2026-09-07T22:00:00-07:00"},
		{"time in UTC", "2026-09-08T04:30:00Z"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Format(r, FormatOptions{}).Raw; got != tc.raw {
				t.Fatalf("got %q, want %q", got, tc.raw)
			}
		})
	}
	t.Run("TimeInZone local time", func(t *testing.T) {
		instant := env.Now.In(env.Local)
		got, err := c.TimeInZone(instant, "local time")
		if err != nil || !got.Equal(instant) || got.Location() != env.Local {
			t.Fatalf("got %v, want %v in %v: %v", got, instant, env.Local, err)
		}
	})
}

func TestTimespanLaptimeAndSpeed(t *testing.T) {
	c, env := fixture()
	for _, tc := range []struct{ input, formatted string }{
		{"5.5 minutes as timespan", "5 min 30 s"},
		{"4.54 hours as timespan", "4 hours 32 minutes 24 seconds"},
		{"72 days as timespan", "10 weeks 2 days"},
		{"5.5 minutes as laptime", "00:05:30"},
		{"03:04:05 + 01:02:03", "04:06:08"},
		{"00:12:05 - 00:04:09", "00:07:56"},
		{"00:12:05 − 00:04:09", "00:07:56"},
		{"03:04:05 as timespan", "3 hours 4 minutes 5 seconds"},
		{"3 hours 4 minutes 5 seconds as laptime", "03:04:05"},
		{"12.5 minutes in minutes and seconds", "12 min 30 s"},
		{"1.4 weeks in hours and minutes", "235 hours 12 min"},
		{"4.5 weeks in days and hours", "31 days 12 hours"},
		{"1 hour 30 minutes at 1.5x", "1 hour"},
		{"time saved 5 min at 1.5x", "1 min 40 s"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Format(r, FormatOptions{}).Formatted; got != tc.formatted {
				t.Fatalf("got %q, want %q", got, tc.formatted)
			}
		})
	}
}

// TestSmallQuantitiesKeepDigits tests that a non-zero result below the default rounding step is not displayed as 0.
func TestSmallQuantitiesKeepDigits(t *testing.T) {
	c, env := fixture()
	for _, tc := range []struct{ input, formatted string }{
		{"100 usd to btc", "0.00125 BTC"},
		{"1 usd to btc", "0.0000125 BTC"},
		{"1 usd to eth", "0.0003333 ETH"},
		{"-1 usd to eth", "-0.0003333 ETH"},
		{"2 usd to eth", "0.0006667 ETH"},
		{"1 g to kg", "0.001 kilograms"},
		{"-1 g to kg", "-0.001 kilograms"},
		{"250 mg to kg", "0.00025 kilograms"},
		{"5 ml to l", "0.005 liters"},
		{"1 inch to km", "0.0000254 kilometers"},
		{"0.5 mm to m", "0.0005 meters"},
		{"0.001 c", "0.001 celsius"},
		{"0.004 ha", "0.004 hectares"},
		{"0.004 mph", "0.004 mph"},
		{"0.0099996 kg", "0.01 kilograms"},
		// Currencies with a symbol keep 4 decimals as long as that is not 0.
		{"1 vnd to usd", "$0.00004"},
		{"-1 vnd to usd", "$-0.00004"},
		{"3 vnd to usd", "$0.0001"},
		{"0 vnd to usd", "$0"},
		// Values at or above the rounding step keep the existing precision.
		{"10 g to kg", "0.01 kilograms"},
		{"15 g to kg", "0.02 kilograms"},
		{"1 mm to m", "0.001 meters"},
		{"1 cup to gal", "0.06 gallons"},
		{"0 g to kg", "0 kilograms"},
		{"32 f to c", "0 celsius"},
		// Explicitly requested decimals are still honored.
		{"1 g to kg to 2 dp", "0.00 kilograms"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := c.Parse(tc.input, ParseOptions{DecimalSeparator: "."})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.Evaluate(context.Background(), q, env)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Format(r, FormatOptions{}).Formatted; got != tc.formatted {
				t.Fatalf("got %q, want %q", got, tc.formatted)
			}
		})
	}
}

// TestDefaultUnitSystemConversions tests Metric/Imperial implicit conversions, explicit target preservation, and speed bridging.
func TestDefaultUnitSystemConversions(t *testing.T) {
	c, env := fixture()
	check := func(t *testing.T, input string, system UnitSystem, wantFormatted, wantRaw string) {
		t.Helper()
		testEnv := env
		testEnv.DefaultUnitSystem = system
		q, err := c.Parse(input, ParseOptions{DecimalSeparator: "."})
		if err != nil {
			t.Fatalf("parse %q: %v", input, err)
		}
		r, err := c.Evaluate(context.Background(), q, testEnv)
		if err != nil {
			t.Fatalf("evaluate %q: %v", input, err)
		}
		p := c.Format(r, FormatOptions{})
		if wantFormatted != "" && p.Formatted != wantFormatted {
			t.Fatalf("%s (%s): formatted %q, want %q (raw %q)", input, system, p.Formatted, wantFormatted, p.Raw)
		}
		if wantRaw != "" && p.Raw != wantRaw {
			t.Fatalf("%s (%s): raw %q, want %q", input, system, p.Raw, wantRaw)
		}
	}

	// Issue #4826 examples & Imperial -> Metric conversions
	for _, tc := range []struct{ input, formatted, raw string }{
		{"54f", "12.22 celsius", "12.2222222222222222 °C"},
		{"12 miles", "19.312 kilometers", "19.312128 km"},
		{"6in", "15.24 centimeters", "15.24 cm"},
		{"210 lbs", "95.25 kilograms", "95.2543977 kg"},
		{"-40f", "-40 celsius", "-40 °C"},
		{"100f - 50f", "27.78 temperature difference", "27.7777777777777778 deltaC"},
		{"5' 10\"", "1.778 meters", "1.778 m"},
		{"5 feet and 3 inches", "1.6 meters", ""},
		{"6ft", "1.829 meters", "1.8288 m"},
		{"10 yd", "9.144 meters", "9.144 m"},
		{"8oz", "226.8 grams", "226.796185 g"},
		{"1 st", "6.35 kilograms", "6.35029318 kg"},
		{"1 tsp", "4.93 milliliters", ""},
		{"1 tbsp", "14.79 milliliters", ""},
		{"1 floz", "29.57 milliliters", ""},
		{"2 cups", "473.18 milliliters", ""},
		{"1 pt", "473.18 milliliters", ""},
		{"1 ipt", "568.26 milliliters", ""},
		{"10 gal", "37.85 liters", "37.85411784 l"},
		{"5 acres", "2.02 hectares", ""},
		{"60 mph", "96.56064 km/h", "96.56064 km/h"},
		{"60 mi/h", "96.56064 km/h", "96.56064 km/h"},
		{"100 square feet", "9.290304 m²", "9.290304 m²"},
		{"10 cubic feet", "0.28316846592 m³", "0.28316846592 m³"},
		{"10 miles + 5 miles", "24.14 kilometers", "24.14016 km"},
		{"20% off 100 lbs", "36.29 kilograms", "36.2873896 kg"},
		{"54f to 1 dp", "12.2 celsius", ""},
		{"12 miles rounded to nearest 5", "20 kilometers", "20 km"},
		// Same-system and neutral units remain unchanged under Metric
		{"10 km", "10 kilometers", "10 km"},
		{"20c", "20 celsius", "20 °C"},
		{"1 K", "1 kelvin", "1 K"},
		{"5 nanometers", "5 nanometers", "5 nm"},
		{"500 mg", "500 milligrams", "500 mg"},
		{"1 t", "1 ton", "1 t"},
		{"100 Pa", "100 pascals", "100 Pa"},
		{"10 psi", "10 psi", "10 psi"},
		{"10 m", "10 minutes", "10 min"},
		{"1 GB", "1 GB", "1 GB"},
		{"2 usd/meter", "$2/m", "2 USD/m"},
		// Explicit target and format overrides
		{"12 miles to ft", "63360 feet", "63360 ft"},
		{"54f to k", "285.37 kelvin", ""},
		{"50 km as number", "50", "50"},
		{"5 km in 25 min", "05:00/km", "05:00/km"},
	} {
		t.Run("metric/"+tc.input, func(t *testing.T) {
			check(t, tc.input, UnitSystemMetric, tc.formatted, tc.raw)
		})
	}

	// Metric -> Imperial conversions
	for _, tc := range []struct{ input, formatted, raw string }{
		{"20c", "68 fahrenheit", "68 °F"},
		{"30c - 20c", "18 temperature difference", "18 deltaF"},
		{"25.4mm", "1 inch", "1 in"},
		{"15.24cm", "6 inches", "6 in"},
		{"10 meters", "32.808 feet", ""},
		{"10 km", "6.214 miles", ""},
		{"100g", "3.53 ounces", ""},
		{"70kg", "154.32 pounds", ""},
		{"500ml", "16.91 fluid ounces", ""},
		{"10l", "2.64 gallons", ""},
		{"1 hectare", "2.47 acres", ""},
		{"100 km/h", "62.14 mph", ""},
		{"100 square meters", "1076.3910416709722308 ft²", ""},
		// Same-system & ftin preserved under Imperial
		{"5' 10\"", "5 feet 10 inches", ""},
		{"12 miles", "12 miles", "12 mi"},
		{"54f", "54 fahrenheit", "54 °F"},
		// Explicit target preserved under Imperial
		{"10 km to m", "10000 meters", "10000 m"},
		{"50 km as number", "50", "50"},
	} {
		t.Run("imperial/"+tc.input, func(t *testing.T) {
			check(t, tc.input, UnitSystemImperial, tc.formatted, tc.raw)
		})
	}

	// Explicit speed bridging and UnitSystemNone no-op
	check(t, "60 mph to km/h", UnitSystemNone, "96.56064 km/h", "96.56064 km/h")
	check(t, "100 km/h to mph", UnitSystemNone, "62.14 mph", "")
	check(t, "54f", UnitSystemNone, "54 fahrenheit", "54 °F")
	check(t, "20c", UnitSystemNone, "20 celsius", "20 °C")
}
