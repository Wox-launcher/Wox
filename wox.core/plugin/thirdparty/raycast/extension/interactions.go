package extension

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"wox/plugin"
	"wox/util/fuzzymatch"
)

// pageControls travels beside the Wox snapshot, never in the public plugin protocol.
type pageControls struct {
	Page, Generation             int
	List, Back, Listen           bool
	Selected, More, Menu, Search string
	Refinements                  map[string]string
	Form                         *formControls
	Filter                       *searchFilter
}

type formControls struct {
	Focus          string
	FocusRequest   uint64
	Version        uint64
	Values, Errors map[string]string
	Submission     *plugin.QueryFormSubmission
}

type searchFilter struct {
	Search    string
	KeepOrder bool
	Text      map[string]string
	Empty     *plugin.QueryResult
}

// filterResults shares Wox matching (including pinyin) and leaves server-filtered rows alone.
func (f *searchFilter) filterResults(response *plugin.QueryResponse) {
	rows := response.Results[:0]
	var more *plugin.QueryResult
	for _, row := range response.Results {
		if row.Id == "pagination:more" {
			more = &row
			continue
		}
		match := fuzzymatch.FuzzyMatch(f.Text[row.Id], f.Search, true)
		if !match.IsMatch {
			continue
		}
		row.Score = match.Score
		if !f.KeepOrder {
			row.GroupScore = 0
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].GroupScore != rows[j].GroupScore {
			return rows[i].GroupScore > rows[j].GroupScore
		}
		return rows[i].Score > rows[j].Score
	})
	if len(rows) == 0 && f.Empty != nil {
		rows = append(rows, *f.Empty)
	}
	if more != nil {
		rows = append(rows, *more)
	}
	response.Results = rows
}

type eventKind string

const (
	eventSelection eventKind = "selection"
	eventMore      eventKind = "more"
	eventBack      eventKind = "back"
	eventMenu      eventKind = "menu"
	eventForm      eventKind = "form"
	eventSubmit    eventKind = "submit"
)

type pageEvent struct {
	Kind       eventKind         `json:"kind"`
	ID         string            `json:"id"`
	Page       int               `json:"page"`
	Generation int               `json:"generation"`
	Value      string            `json:"value,omitempty"`
	Version    uint64            `json:"version,omitempty"`
	Values     map[string]string `json:"values,omitempty"`
	Focus      string            `json:"focus,omitempty"`
	Blur       string            `json:"blur,omitempty"`
}

// interactions binds callbacks to the originating query, window, command and page.
func (s *commandSession) interactions() *plugin.QueryInteractions {
	s.mu.Lock()
	c, queryID := s.controls, s.query.Id
	s.mu.Unlock()
	if c.Page == 0 {
		return nil
	}
	send := func(e pageEvent) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed || s.detached || s.query.Id != queryID || s.controls.Page != c.Page || s.controls.Generation != c.Generation {
			return
		}
		e.Page, e.Generation = c.Page, c.Generation
		if e.Kind == eventSelection {
			if e.ID != "" && !strings.HasPrefix(e.ID, s.prefix) {
				return
			}
			e.ID = strings.TrimPrefix(e.ID, s.prefix)
			if e.ID == s.lastSelection && c.Page == s.lastPage {
				return
			}
			s.lastSelection, s.lastPage = e.ID, c.Page
			if s.selections != nil && e.ID != "" && e.ID != "pagination:more" {
				s.selections.Store(c.Page, e.ID)
			}
			if !c.Listen {
				return
			}
		}
		// Coalesce edits while an asynchronous listener is busy, never across focus or submit.
		n := len(s.events)
		if n > 0 && (e.Kind == eventMenu || e.Kind == eventForm) && s.events[n-1].Kind == e.Kind && s.events[n-1].Focus == "" && s.events[n-1].Blur == "" && e.Focus == "" && e.Blur == "" {
			s.events[n-1] = e
		} else {
			s.events = append(s.events, e)
		}
		if !s.sending {
			s.sending = true
			go s.drainEvents()
		}
	}
	hooks := &plugin.QueryInteractions{PageID: fmt.Sprintf("%s%d", s.prefix, c.Page)}
	if c.List {
		hooks.Select = func(id string) { send(pageEvent{Kind: eventSelection, ID: id}) }
		if s.selections != nil && c.Selected == "" {
			c.Selected, _ = s.selections.Load(c.Page)
		}
		if s.offsets != nil {
			hooks.ScrollOffset, _ = s.offsets.Load(c.Page)
			hooks.OnScroll = func(offset float32) { s.offsets.Store(c.Page, offset) }
		}
		if c.Selected != "" {
			hooks.SelectedResultID = s.prefix + c.Selected
		}
	}
	if c.Back {
		hooks.Back = func() { send(pageEvent{Kind: eventBack}) }
	}
	if c.More != "" {
		hooks.NearEnd = sync.OnceFunc(func() { send(pageEvent{Kind: eventMore, ID: c.More}) })
	}
	if c.Menu != "" {
		hooks.RemoteOptionsID = c.Menu
		hooks.SearchOptions = func(id, text string) {
			if id == c.Menu {
				send(pageEvent{Kind: eventMenu, ID: id, Value: text})
			}
		}
	}
	if f := c.Form; f != nil {
		hooks.Form = &plugin.QueryFormInteractions{Focus: f.Focus, FocusRequest: f.FocusRequest, Version: f.Version, Values: f.Values, Errors: f.Errors, Submission: f.Submission,
			Change: func(edit plugin.QueryFormEdit) {
				send(pageEvent{Kind: eventForm, Version: edit.Version, Values: edit.Values, Focus: edit.Focus, Blur: edit.Blur})
			},
			Submit: func(edit plugin.QueryFormEdit) {
				send(pageEvent{Kind: eventSubmit, ID: edit.ActionID, Version: edit.Version, Values: edit.Values})
			},
		}
	}
	return hooks
}

// drainEvents serializes UI callbacks off the UI thread and rechecks ownership after every await.
func (s *commandSession) drainEvents() {
	for {
		s.mu.Lock()
		if s.closed || len(s.events) == 0 {
			s.sending = false
			s.events = nil
			s.mu.Unlock()
			return
		}
		e, ctx := s.events[0], s.ctx
		s.events = s.events[1:]
		stale := s.detached || e.Page != s.controls.Page || e.Generation != s.controls.Generation
		if !stale && e.Kind == eventSubmit {
			s.actionResultID = s.prefix + "content"
		}
		s.mu.Unlock()
		if stale {
			continue
		}
		_, err := s.call(ctx, "event", e)
		if e.Kind == eventSubmit {
			s.owner.finishAction(s)
		}
		if err != nil {
			s.owner.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: err.Error()})
		}
	}
}
