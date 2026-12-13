package modules

import (
	"os"
	"strings"
	"testing"
	"wox/util"

	"github.com/stretchr/testify/assert"
)

func TestFetchCryptoPrices(t *testing.T) {
	if os.Getenv("WOX_TEST_ENABLE_NETWORK") == "false" {
		t.Skip("external price service disabled by WOX_TEST_ENABLE_NETWORK")
	}
	ctx := util.NewTraceContext()
	err := util.GetLocation().Init()
	if err != nil {
		panic(err)
	}

	module := &CryptoModule{}
	prices, err := module.fetchCryptoPrices(ctx)
	assert.NoError(t, err)
	assert.NotEmpty(t, prices)
}

// TestDecodeCoinGeckoPrices checks that every listed coin, including Nano (XNO), is read from one response.
func TestDecodeCoinGeckoPrices(t *testing.T) {
	body := []byte(`{"bitcoin":{"usd":90000},"ethereum":{"usd":3100},"tether":{"usd":1},"binancecoin":{"usd":900},"nano":{"usd":0.85}}`)
	prices, err := decodeCoinGeckoPrices(body)
	assert.NoError(t, err)
	assert.Equal(t, map[string]float64{"btc": 90000, "eth": 3100, "usdt": 1, "bnb": 900, "xno": 0.85}, prices)

	_, err = decodeCoinGeckoPrices([]byte("not json"))
	assert.Error(t, err)
}

// TestCoinGeckoPriceURLCoversCryptoCodes keeps the request and the catalog codes in step.
func TestCoinGeckoPriceURLCoversCryptoCodes(t *testing.T) {
	assert.Contains(t, CryptoCodes(), "xno")
	url := coinGeckoPriceURL()
	ids := strings.Split(strings.TrimSuffix(strings.TrimPrefix(url, "https://api.coingecko.com/api/v3/simple/price?ids="), "&vs_currencies=usd"), ",")
	assert.ElementsMatch(t, []string{"binancecoin", "bitcoin", "ethereum", "nano", "tether"}, ids)
	assert.Len(t, ids, len(CryptoCodes()))
}
