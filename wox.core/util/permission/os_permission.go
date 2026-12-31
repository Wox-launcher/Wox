package permission

import "wox/common"

type OSPermission string

const OSPermissionMicrophone OSPermission = "microphone"

func (p OSPermission) IsValid() bool {
	return p == OSPermissionMicrophone
}

type OSPermissionStatus string

const (
	OSPermissionGranted       OSPermissionStatus = "granted"
	OSPermissionNotDetermined OSPermissionStatus = "notDetermined"
	OSPermissionDenied        OSPermissionStatus = "denied"
	OSPermissionRestricted    OSPermissionStatus = "restricted"
	OSPermissionUnsupported   OSPermissionStatus = "unsupported"
)

func GetOSPermissionStatus(p OSPermission) OSPermissionStatus {
	switch p {
	case OSPermissionMicrophone:
		return microphonePermissionStatus()
	default:
		return OSPermissionUnsupported
	}
}

// OSPermissionPrompt identifies the requester before the system authorization dialog.
type OSPermissionPrompt struct {
	PluginIcon    common.WoxImage
	Title         string
	Reason        string
	NextStep      string
	ContinueLabel string
	CancelLabel   string
}

func RequestOSPermission(p OSPermission, prompt *OSPermissionPrompt) OSPermissionStatus {
	switch p {
	case OSPermissionMicrophone:
		return requestMicrophonePermission(prompt)
	default:
		return OSPermissionUnsupported
	}
}
