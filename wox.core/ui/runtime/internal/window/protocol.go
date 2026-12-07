package window

import "sync"

var protocolURLDispatcher struct {
	sync.Mutex
	handler func(string)
	pending []string
}

// TakePendingProtocolURLs removes native launch URLs so startup can forward them across processes.
func TakePendingProtocolURLs() []string {
	protocolURLDispatcher.Lock()
	defer protocolURLDispatcher.Unlock()
	pending := protocolURLDispatcher.pending
	protocolURLDispatcher.pending = nil
	return pending
}

// SetProtocolURLHandler installs the application-level handler and drains URLs received before startup finished.
func SetProtocolURLHandler(handler func(string)) {
	protocolURLDispatcher.Lock()
	protocolURLDispatcher.handler = handler
	if handler == nil {
		protocolURLDispatcher.Unlock()
		return
	}
	pending := protocolURLDispatcher.pending
	protocolURLDispatcher.pending = nil
	protocolURLDispatcher.Unlock()

	for _, rawURL := range pending {
		handler(rawURL)
	}
}

// dispatchProtocolURL forwards one native protocol event or retains it until the app installs its handler.
func dispatchProtocolURL(rawURL string) {
	if rawURL == "" {
		return
	}

	protocolURLDispatcher.Lock()
	handler := protocolURLDispatcher.handler
	if handler == nil {
		protocolURLDispatcher.pending = append(protocolURLDispatcher.pending, rawURL)
	}
	protocolURLDispatcher.Unlock()

	if handler != nil {
		handler(rawURL)
	}
}
