package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"wox/network"
	"wox/util"
	"wox/util/diagnostic"
)

type CryptoModule struct {
	prices           *util.HashMap[string, float64]
	priceSyncMu      sync.Mutex
	snapshotMu       sync.RWMutex
	priceSyncStarted bool
	priceSyncCancel  context.CancelFunc
}

// cryptoCoinGeckoIDs maps each supported crypto code to its CoinGecko coin id.
var cryptoCoinGeckoIDs = map[string]string{
	"btc":  "bitcoin",
	"eth":  "ethereum",
	"usdt": "tether",
	"bnb":  "binancecoin",
	"xno":  "nano",
}

// CryptoCodes returns the crypto currency codes that have a CoinGecko price.
func CryptoCodes() []string {
	codes := make([]string, 0, len(cryptoCoinGeckoIDs))
	for code := range cryptoCoinGeckoIDs {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

func coinGeckoPriceURL() string {
	ids := make([]string, 0, len(cryptoCoinGeckoIDs))
	for _, code := range CryptoCodes() {
		ids = append(ids, cryptoCoinGeckoIDs[code])
	}
	return "https://api.coingecko.com/api/v3/simple/price?ids=" + strings.Join(ids, ",") + "&vs_currencies=usd"
}

// decodeCoinGeckoPrices reads a CoinGecko simple/price body into USD prices keyed by crypto code.
func decodeCoinGeckoPrices(body []byte) (map[string]float64, error) {
	var response map[string]struct {
		Usd float64 `json:"usd"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	prices := make(map[string]float64, len(cryptoCoinGeckoIDs))
	for code, id := range cryptoCoinGeckoIDs {
		prices[code] = response[id].Usd
	}
	return prices, nil
}

// NewCryptoModule initializes local prices; fetching requires the separate consent-gated start.
func NewCryptoModule() *CryptoModule {
	m := &CryptoModule{
		prices: util.NewHashMap[string, float64](),
	}

	m.prices.Store("btc", 80000.0) // Approximate BTC price in USD
	m.prices.Store("eth", 3000.0)  // Approximate ETH price in USD
	m.prices.Store("usdt", 1.0)    // USDT is pegged to USD
	m.prices.Store("bnb", 850.0)   // Approximate BNB price in USD

	return m
}

// StartPriceSyncSchedule starts the immediate and periodic price refresh at most once.
func (m *CryptoModule) StartPriceSyncSchedule(ctx context.Context, onInitialSyncFinished func()) bool {
	m.priceSyncMu.Lock()
	if m.priceSyncStarted {
		m.priceSyncMu.Unlock()
		return false
	}
	syncCtx, cancel := context.WithCancel(ctx)
	m.priceSyncStarted = true
	m.priceSyncCancel = cancel
	m.priceSyncMu.Unlock()

	util.Go(syncCtx, "crypto_price_sync", func() {
		prices, err := m.fetchCryptoPrices(syncCtx)
		if err == nil {
			m.applyPrices(prices)
		} else if syncCtx.Err() == nil && !network.IsOffline() {
			util.GetLogger().Error(syncCtx, fmt.Sprintf("Failed to fetch initial crypto prices: %s", diagnostic.ErrorKind(err)))
		}
		if syncCtx.Err() == nil && onInitialSyncFinished != nil {
			onInitialSyncFinished()
		}

		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-syncCtx.Done():
				return
			case <-ticker.C:
				if network.IsOffline() {
					continue
				}
				prices, err := m.fetchCryptoPrices(syncCtx)
				if err == nil {
					m.applyPrices(prices)
				} else if syncCtx.Err() == nil && !network.IsOffline() {
					util.GetLogger().Error(syncCtx, fmt.Sprintf("Failed to fetch crypto prices: %s", diagnostic.ErrorKind(err)))
				}
			}
		}
	})
	return true
}

// StopPriceSyncSchedule cancels the refresh loop and releases its ticker.
func (m *CryptoModule) StopPriceSyncSchedule() {
	m.priceSyncMu.Lock()
	defer m.priceSyncMu.Unlock()
	if m.priceSyncCancel != nil {
		m.priceSyncCancel()
		m.priceSyncCancel = nil
	}
}

func (m *CryptoModule) fetchCryptoPrices(ctx context.Context) (map[string]float64, error) {
	if network.IsOffline() {
		return nil, network.ErrOffline
	}
	body, err := util.HttpGet(ctx, coinGeckoPriceURL())
	if err != nil {
		return nil, fmt.Errorf("failed to fetch prices: %w", err)
	}
	return decodeCoinGeckoPrices(body)
}

// applyPrices publishes a complete refresh before any query can copy it.
func (m *CryptoModule) applyPrices(prices map[string]float64) {
	m.snapshotMu.Lock()
	defer m.snapshotMu.Unlock()
	for k, v := range prices {
		m.prices.Store(k, v)
	}
}

// Snapshot returns independent USD prices; parsing never needs this data.
func (m *CryptoModule) Snapshot() map[string]*big.Rat {
	m.snapshotMu.RLock()
	defer m.snapshotMu.RUnlock()
	prices := map[string]*big.Rat{}
	m.prices.Range(func(code string, price float64) bool {
		if price > 0 {
			r, ok := new(big.Rat).SetString(strconv.FormatFloat(price, 'f', -1, 64))
			if ok {
				prices[strings.ToUpper(code)] = r
			}
		}
		return true
	})
	return prices
}
