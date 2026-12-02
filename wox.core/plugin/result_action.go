package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"wox/common"
	"wox/setting/definition"
)

type ResultPayloadType string

const (
	ResultPayloadText      ResultPayloadType = "text"
	ResultPayloadURL       ResultPayloadType = "url"
	ResultPayloadFile      ResultPayloadType = "file"
	ResultPayloadDirectory ResultPayloadType = "directory"
	ResultPayloadFiles     ResultPayloadType = "files"
	ResultPayloadImage     ResultPayloadType = "image"
	ResultPayloadCustom    ResultPayloadType = "custom"
)

// QueryResultPayload is an explicitly published subject for a result action.
type QueryResultPayload struct {
	Type       ResultPayloadType
	CustomType string         `json:",omitempty"`
	Text       string         `json:",omitempty"`
	URL        string         `json:",omitempty"`
	Path       string         `json:",omitempty"`
	Paths      []string       `json:",omitempty"`
	Title      string         `json:",omitempty"`
	Data       map[string]any `json:",omitempty"`
}

// clone detaches mutable JSON data and path lists across the producer/consumer boundary.
func (p QueryResultPayload) clone() QueryResultPayload {
	p.Paths = slices.Clone(p.Paths)
	if p.Data != nil {
		raw, err := json.Marshal(p.Data)
		p.Data = nil
		if err == nil {
			_ = json.Unmarshal(raw, &p.Data)
		}
	}
	return p
}

func cloneResultPayloads(payloads []QueryResultPayload) []QueryResultPayload {
	cloned := slices.Clone(payloads)
	for i := range cloned {
		cloned[i] = cloned[i].clone()
	}
	return cloned
}

// With only SourcePluginIds, the action receives the source title and an empty custom payload.
type ResultActionMatcher struct {
	Types           []ResultPayloadType
	CustomTypes     []string
	FileExtensions  []string
	URLSchemes      []string
	SourcePluginIds []string
}

type ResultActionDescriptor struct {
	Id                     string
	Type                   QueryResultActionType
	Name                   string
	SearchAliases          []string
	Icon                   common.WoxImage
	PreventHideAfterAction bool
	Matcher                ResultActionMatcher
	Form                   definition.PluginSettingDefinitions
}

type ResultActionSource struct {
	PluginId string
	Title    string
}
type ResultActionContext struct {
	Payload QueryResultPayload
	Source  ResultActionSource
}
type ResultFormActionContext struct {
	Payload QueryResultPayload
	Source  ResultActionSource
	Values  map[string]string
}
type ResultActionHandler func(context.Context, ResultActionContext)
type ResultFormActionHandler func(context.Context, ResultFormActionContext)
type RegisterResultActionOption struct {
	Action   ResultActionDescriptor
	Handler  ResultActionHandler
	OnSubmit ResultFormActionHandler
}
type RegisterResultActionResult struct {
	Success bool
	ErrMsg  string
}
type UnregisterResultActionOption struct{ Id string }
type UnregisterResultActionResult struct {
	Success bool
	ErrMsg  string
}

var resultActionID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

// ValidateResultActionDescriptor rejects registrations that cannot match or execute.
func ValidateResultActionDescriptor(a ResultActionDescriptor) error {
	if !resultActionID.MatchString(a.Id) || strings.TrimSpace(a.Name) == "" {
		return fmt.Errorf("result action requires a valid id and name")
	}
	if a.Type != "" && a.Type != QueryResultActionTypeExecute && a.Type != QueryResultActionTypeForm {
		return fmt.Errorf("unknown result action type %q", a.Type)
	}
	if (a.Type == QueryResultActionTypeForm) != (len(a.Form) > 0) {
		return fmt.Errorf("only form actions may declare fields and must supply at least one")
	}
	for _, field := range a.Form {
		if field.Type != definition.PluginSettingDefinitionTypeNewLine && field.Value == nil {
			return fmt.Errorf("result action form field requires a value")
		}
	}
	m := a.Matcher
	if len(m.Types)+len(m.CustomTypes)+len(m.SourcePluginIds) == 0 {
		return fmt.Errorf("result action requires a payload type or source plugin")
	}
	for _, t := range m.Types {
		switch t {
		case ResultPayloadText, ResultPayloadURL, ResultPayloadFile, ResultPayloadDirectory, ResultPayloadFiles, ResultPayloadImage:
		case ResultPayloadCustom:
			if len(m.CustomTypes) == 0 {
				return fmt.Errorf("custom type requires CustomTypes")
			}
		default:
			return fmt.Errorf("unknown payload type %q", t)
		}
	}
	for _, group := range [][]string{m.CustomTypes, m.SourcePluginIds, m.URLSchemes, m.FileExtensions} {
		for _, value := range group {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("matcher contains an empty filter")
			}
		}
	}
	return nil
}

// matches checks constraints on the payload as delivered to the consumer.
func (m ResultActionMatcher) matches(p QueryResultPayload) bool {
	if p.Type == ResultPayloadCustom {
		return p.CustomType != "" && slices.Contains(m.CustomTypes, p.CustomType)
	}
	if !slices.Contains(m.Types, p.Type) {
		return false
	}
	matchesPath := func(path string) bool {
		if path == "" || len(m.FileExtensions) == 0 {
			return path != ""
		}
		suffix := filepath.Ext(path)
		return slices.ContainsFunc(m.FileExtensions, func(ext string) bool { return strings.EqualFold(suffix, "."+strings.TrimPrefix(ext, ".")) })
	}
	switch p.Type {
	case ResultPayloadText:
		return p.Text != ""
	case ResultPayloadURL:
		if p.URL == "" {
			return false
		}
		if len(m.URLSchemes) == 0 {
			return true
		}
		u, err := url.Parse(p.URL)
		return err == nil && slices.ContainsFunc(m.URLSchemes, func(s string) bool { return strings.EqualFold(s, u.Scheme) })
	case ResultPayloadFile:
		return matchesPath(p.Path)
	case ResultPayloadFiles:
		return len(p.Paths) > 0 && !slices.ContainsFunc(p.Paths, func(s string) bool { return !matchesPath(s) })
	case ResultPayloadImage:
		return p.Path != "" || p.URL != ""
	case ResultPayloadDirectory:
		return p.Path != ""
	}
	return false
}

// matchResultAction considers all exact subjects before any lossless projections.
func matchResultAction(payloads []QueryResultPayload, source string, m ResultActionMatcher) (QueryResultPayload, bool) {
	if len(m.SourcePluginIds) > 0 {
		if !slices.Contains(m.SourcePluginIds, source) {
			return QueryResultPayload{}, false
		}
		if len(m.Types)+len(m.CustomTypes) == 0 {
			return QueryResultPayload{Type: ResultPayloadCustom}, true
		}
	}
	for _, p := range payloads {
		if m.matches(p) {
			return p, true
		}
	}
	for _, p := range payloads {
		switch p.Type {
		case ResultPayloadImage, ResultPayloadFile:
			if p.Path == "" {
				continue
			}
			if p.Type == ResultPayloadImage {
				file := QueryResultPayload{Type: ResultPayloadFile, Path: p.Path, Title: p.Title}
				if m.matches(file) {
					return file, true
				}
			}
			files := QueryResultPayload{Type: ResultPayloadFiles, Paths: []string{p.Path}, Title: p.Title}
			if m.matches(files) {
				return files, true
			}
		case ResultPayloadURL:
			t := QueryResultPayload{Type: ResultPayloadText, Text: p.URL, Title: p.Title}
			if m.matches(t) {
				return t, true
			}
		}
	}
	return QueryResultPayload{}, false
}

// PathResultPayload preserves the producer's file type without probing the filesystem during matching.
func PathResultPayload(path, title string, isDir bool) QueryResultPayload {
	t := ResultPayloadFile
	if isDir {
		t = ResultPayloadDirectory
	}
	return QueryResultPayload{Type: t, Path: path, Title: title}
}
