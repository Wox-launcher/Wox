// Package settingsrpc bridges Settings and onboarding windows to their authoritative Core services.
package settingsrpc

import "wox/ui/contract"

//go:generate go run ./gen

type Services = contract.SettingsProcessServices
