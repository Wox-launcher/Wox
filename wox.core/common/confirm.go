package common

// ConfirmOption describes a modal choice. Labels default to the localized OK and Cancel.
type ConfirmOption struct {
	Title        string
	Message      string
	ConfirmLabel string
	CancelLabel  string
	Destructive  bool
}
