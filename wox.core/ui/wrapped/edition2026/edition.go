package edition2026

import (
	wrappedui "wox/ui/wrapped"
)

type edition2026 struct{}

func init() {
	wrappedui.RegisterUIEdition(edition2026{})
}

func (edition2026) Year() int {
	return 2026
}

func (edition2026) NewSession(deps wrappedui.SessionDeps) wrappedui.EditionSession {
	return newSession(deps)
}
