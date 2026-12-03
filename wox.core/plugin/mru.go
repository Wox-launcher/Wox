package plugin

import "wox/common"

type MRUData struct {
	// RestoredResultID binds callbacks to an existing launcher row on a deferred restore.
	RestoredResultID string `json:"-"`
	PluginID         string
	Title            string
	SubTitle         string
	Icon             common.WoxImage
	ContextData      map[string]string
	Env              QueryEnv
	LastUsed         int64
	UseCount         int
}
