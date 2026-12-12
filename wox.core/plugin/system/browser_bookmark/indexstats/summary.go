// Package indexstats defines the content-free measurements shared by bookmark indexing and feedback.
package indexstats

import (
	"errors"
	"io/fs"
)

// Summary counts source entries before cross-profile and cross-browser deduplication.
// Value fields keep a completed scan detached from subsequent reloads.
type Summary struct {
	Bookmarks        Source `json:"Bookmarks,omitzero"`
	AccountBookmarks Source `json:"AccountBookmarks,omitzero"`
	Places           Source `json:"places.sqlite,omitzero"`
	Safari           Source `json:"Bookmarks.plist,omitzero"`
}

type Source struct {
	FilesIndexed int    `json:"filesIndexed"`
	Entries      int    `json:"entries"`
	Errors       Errors `json:"errors,omitzero"`
}

// Errors has no free-form fields. Optional profile candidates only count as missing
// when the entire scan found no file or other failure for that source.
type Errors struct {
	NotFound         bool `json:"not_found,omitempty"`
	PermissionDenied bool `json:"permission_denied,omitempty"`
	Read             bool `json:"read_error,omitempty"`
	InvalidJSON      bool `json:"invalid_json,omitempty"`
	InvalidPlist     bool `json:"invalid_plist,omitempty"`
	Database         bool `json:"database_error,omitempty"`
}

type Failure uint8

const (
	Success Failure = iota
	NotFound
	PermissionDenied
	ReadError
	InvalidJSON
	InvalidPlist
	DatabaseError
)

// FileFailure retains actionable OS errors without serializing their messages.
func FileFailure(err error, fallback Failure) Failure {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return NotFound
	case errors.Is(err, fs.ErrPermission):
		return PermissionDenied
	default:
		return fallback
	}
}

// Record combines outcomes across profiles. A partial read can yield entries and a failure.
func (s *Source) Record(entries int, failure Failure) {
	if failure == NotFound {
		if *s == (Source{}) {
			s.Errors.NotFound = true
		}
		return
	}
	s.Errors.NotFound = false
	s.Entries += entries
	switch failure {
	case Success:
		s.FilesIndexed++
	case PermissionDenied:
		s.Errors.PermissionDenied = true
	case ReadError:
		s.Errors.Read = true
	case InvalidJSON:
		s.Errors.InvalidJSON = true
	case InvalidPlist:
		s.Errors.InvalidPlist = true
	case DatabaseError:
		s.Errors.Database = true
	}
}
