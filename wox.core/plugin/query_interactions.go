package plugin

// QueryInteractions attaches optional in-process callbacks to one result snapshot.
// Calls from the launcher must return immediately. Owners discard stale events.
type QueryInteractions struct {
	PageID           string
	SelectedResultID string
	Select           func(string)
	NearEnd          func()
	// Scroll offsets are logical units, scoped to the page that produced the rows.
	ScrollOffset    float32
	OnScroll        func(offset float32)
	RemoteOptionsID string
	Back            func()
	SearchOptions   func(id, text string)
	Form            *QueryFormInteractions
}

// QueryFormInteractions lets a dynamic form acknowledge edits and validate before dismissal.
type QueryFormInteractions struct {
	// The same request may be present in multiple snapshots. Apply each only once per page.
	Focus        string
	FocusRequest uint64
	Version      uint64
	Values       map[string]string
	Errors       map[string]string
	Submission   *QueryFormSubmission
	Change       func(QueryFormEdit)
	Submit       func(QueryFormEdit)
}

type QueryFormSubmission struct {
	Version uint64
	OK      bool
	Error   string
}

type QueryFormEdit struct {
	Version  uint64
	ActionID string
	Values   map[string]string
	Focus    string
	Blur     string
}
