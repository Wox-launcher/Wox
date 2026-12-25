package view

import (
	"fmt"
	"strings"
	"time"

	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Data-page error sections. Empty is a page-level message under the header.
const (
	dataErrorSectionStorage = "storage"
	dataErrorSectionBackup  = "backup"
	dataErrorSectionLogs    = "logs"
)

// DataBackup is the display data required for one backup table row.
type DataBackup struct {
	ID        string
	Timestamp int64
	Type      string
	Path      string
}

// DataSettingsLabels contains final user-facing copy for the data page.
type DataSettingsLabels struct {
	Title                 string
	Description           string
	StorageSection        string
	BackupSection         string
	LogsSection           string
	Open                  string
	Cancel                string
	LocationChange        string
	LocationChangeConfirm string
	LocationTitle         string
	LocationDescription   string
	LocationChangePrompt  string
	AutoBackupTitle       string
	AutoBackupDescription string
	BackupListTitle       string
	BackupListDescription string
	BackupNow             string
	BackupInProgress      string
	BackupEmpty           string
	BackupDate            string
	BackupType            string
	BackupOperation       string
	BackupTypeManual      string
	BackupTypeAuto        string
	BackupRestore         string
	BackupRestoreConfirm  string
	BackupDelete          string
	BackupDeleteConfirm   string
	BackupDeleting        string
	LogLevelTitle         string
	LogLevelDescription   string
	LogLevelInfo          string
	LogLevelDebug         string
	LogClearButton        string
	LogClearConfirm       string
	LogClearTitle         string
	LogClearDescription   string
	LogOpenButton         string
}

// DataSettingsProps contains the immutable state and actions rendered by the data page.
type DataSettingsProps struct {
	Width              float32
	Height             float32
	Theme              woxcomponent.ControlTheme
	Labels             DataSettingsLabels
	Location           string
	PendingLocation    string
	AutoBackup         bool
	Backups            []DataBackup
	BackupRunning      bool
	DeletingBackupID   string
	LogLevel           string
	ClearLogsArmed     bool
	Error              string
	ErrorSection       string
	OnOpenPath         func(path, section string)
	OnChooseLocation   func()
	OnCancelLocation   func()
	OnConfirmLocation  func()
	OnToggleAutoBackup func()
	OnCreateBackup     func()
	OnRestoreBackup    func(string)
	OnDeleteBackup     func(string)
	OnOpenLogLevel     func(woxui.Rect)
	OnClearLogs        func()
	OnOpenLog          func()
}

// DataSettingsView builds the storage, backup, and logs page without controller dependencies.
func DataSettingsView(props DataSettingsProps) woxwidget.Widget {
	contentWidth := SettingsPageContentWidth(props.Width)
	var keepVisible woxwidget.Key
	if props.Error != "" {
		keepVisible = dataSettingsErrorKey(props)
	}
	return SettingsPage(SettingsPageProps{Theme: props.Theme,
		ID: "data-settings-scroll", Width: props.Width, Height: props.Height, Children: dataSettingsContent(props, contentWidth),
		KeepVisibleKey: keepVisible,
	})
}

// dataSettingsContent places each failure under the section the user just used.
// A message after the logs block stays below the fold, so Restore looks like a no-op.
func dataSettingsContent(props DataSettingsProps, width float32) []woxwidget.Widget {
	children := []woxwidget.Widget{
		woxcomponent.WoxPageHeader(woxcomponent.PageHeaderProps{
			Title: props.Labels.Title, Description: props.Labels.Description, Width: width, Theme: props.Theme,
		}),
	}
	children = appendDataSectionError(children, props, "", width)
	children = append(children,
		dataSectionHeader(props, props.Labels.StorageSection, width),
		dataStorageField(props, width),
	)
	children = appendDataSectionError(children, props, dataErrorSectionStorage, width)
	children = append(children,
		dataSectionHeader(props, props.Labels.BackupSection, width),
		dataAutoBackupField(props, width),
		dataBackupTable(props, width),
	)
	children = appendDataSectionError(children, props, dataErrorSectionBackup, width)
	children = append(children,
		dataSectionHeader(props, props.Labels.LogsSection, width),
		dataLogLevelField(props, width),
		dataLogActionsField(props, width),
	)
	return appendDataSectionError(children, props, dataErrorSectionLogs, width)
}

func appendDataSectionError(children []woxwidget.Widget, props DataSettingsProps, section string, width float32) []woxwidget.Widget {
	if props.Error == "" || dataErrorSectionOrPage(props.ErrorSection) != section {
		return children
	}
	return append(children, dataSettingsError(props, width))
}

func dataErrorSectionOrPage(section string) string {
	switch section {
	case dataErrorSectionStorage, dataErrorSectionBackup, dataErrorSectionLogs:
		return section
	default:
		return ""
	}
}

func dataSettingsErrorKey(props DataSettingsProps) woxwidget.Key {
	return woxwidget.Key("data-settings-error:" + dataErrorSectionOrPage(props.ErrorSection) + ":" + props.Error)
}

// dataSettingsError keeps a long path failure readable and is the scroll target.
func dataSettingsError(props DataSettingsProps, width float32) woxwidget.Widget {
	message := props.Error
	return woxwidget.Keyed{Key: dataSettingsErrorKey(props), Child: woxwidget.Semantics{
		AutomationID: "data-settings-error", Role: woxui.AccessibilityRoleText, Label: message, Value: message,
		LiveRegion: woxui.AccessibilityLiveRegionPolite,
		Child: woxwidget.Container{Width: width, Padding: woxwidget.Insets{Top: 4, Bottom: 8}, Child: woxwidget.TextBlock{
			Value: message, Width: width, MaxLines: 3, MinLineHeight: props.Theme.Scaled(16),
			Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.Error,
		}},
	}}
}

func dataSectionHeader(props DataSettingsProps, label string, width float32) woxwidget.Widget {
	return woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: label, Width: width, Theme: props.Theme})
}

func dataStorageField(props DataSettingsProps, width float32) woxwidget.Widget {
	buttons := []woxwidget.Widget{
		dataButton(props, "data-location-open", props.Labels.Open, woxcomponent.ButtonSecondary, func() {
			if props.OnOpenPath != nil {
				props.OnOpenPath(props.Location, dataErrorSectionStorage)
			}
		}),
		dataButton(props, "data-location-change", props.Labels.LocationChange, woxcomponent.ButtonSecondary, props.OnChooseLocation),
	}
	description := props.Labels.LocationDescription
	if props.PendingLocation != "" {
		description = strings.ReplaceAll(props.Labels.LocationChangePrompt, "{0}", props.PendingLocation)
		buttons = []woxwidget.Widget{
			dataButton(props, "data-location-cancel", props.Labels.Cancel, woxcomponent.ButtonSecondary, props.OnCancelLocation),
			dataButton(props, "data-location-confirm", props.Labels.LocationChangeConfirm, woxcomponent.ButtonMuted, props.OnConfirmLocation),
		}
	}
	return woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
		Label: props.Labels.LocationTitle, Value: props.Location, Description: description,
		Width: width, Theme: props.Theme,
		Child: woxwidget.Container{Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Child: woxwidget.Flex{
			Axis: woxwidget.Horizontal, Gap: props.Theme.Scaled(woxcomponent.SettingsContentGap), Children: buttons,
		}},
	})
}

func dataAutoBackupField(props DataSettingsProps, width float32) woxwidget.Widget {
	label := props.Labels.AutoBackupTitle
	return woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
		Label: label, Description: props.Labels.AutoBackupDescription, Width: width,
		Theme: props.Theme,
		Child: woxwidget.Align{Width: woxcomponent.SettingsSwitchWidth, Height: woxcomponent.SettingsControlHeight, Horizontal: 1, Vertical: 0.5, Child: woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
			ID: "data-auto-backup-switch", Label: label, Value: props.AutoBackup, OnChange: func(bool) {
				if props.OnToggleAutoBackup != nil {
					props.OnToggleAutoBackup()
				}
			}, Theme: props.Theme,
		})},
	})
}

func dataBackupTable(props DataSettingsProps, width float32) woxwidget.Widget {
	rows := make([]FormTableRow, 0, len(props.Backups))
	for index, backup := range props.Backups {
		backupType := props.Labels.BackupTypeManual
		if strings.EqualFold(backup.Type, "auto") {
			backupType = props.Labels.BackupTypeAuto
		}
		rows = append(rows, FormTableRow{Index: index, Cells: []FormTableCell{
			{Text: time.UnixMilli(backup.Timestamp).Format("2006-01-02 15:04:05")},
			{Text: backupType},
		}, TrailingActions: []FormTableRowAction{
			{Button: dataBackupRestoreButton(props, backup, index)},
			{Button: dataBackupOpenButton(props, backup, index)},
			{Button: dataBackupDeleteButton(props, backup, index)},
		}})
	}
	backupLabel := props.Labels.BackupNow
	if props.BackupRunning && props.Labels.BackupInProgress != "" {
		backupLabel = props.Labels.BackupInProgress
	}
	return FormTableField(FormTableFieldProps{
		ID: "data-backups", Title: props.Labels.BackupListTitle, Description: props.Labels.BackupListDescription, Width: width,
		ExpandRows: true, InlineTitle: true, ReadOnly: true, Disabled: props.BackupRunning,
		Columns:        []FormTableColumn{{Label: props.Labels.BackupDate, Width: 350}, {Label: props.Labels.BackupType, Secondary: true}},
		OperationLabel: props.Labels.BackupOperation,
		Rows:           rows, SecondaryLabel: backupLabel, EmptyLabel: props.Labels.BackupEmpty,
		HeaderWeight: woxui.FontWeightSemibold, Theme: props.Theme, OnSecondary: props.OnCreateBackup,
	})
}

func dataBackupRestoreButton(props DataSettingsProps, backup DataBackup, rowIndex int) woxwidget.Widget {
	return dataBackupConfirmButton(props, backup, fmt.Sprintf("data-backup-restore-%d", rowIndex),
		props.Labels.BackupRestore, props.Labels.BackupRestoreConfirm, icons.ControlUndo, props.OnRestoreBackup)
}

func dataBackupDeleteButton(props DataSettingsProps, backup DataBackup, rowIndex int) woxwidget.Widget {
	id := fmt.Sprintf("data-backup-delete-%d", rowIndex)
	if props.DeletingBackupID != "" && props.DeletingBackupID == backup.ID {
		return formTableIconButton(FormTableFieldProps{Theme: props.Theme}, id, props.Labels.BackupDeleting, nil,
			woxcomponent.WoxLoadingIndicator(16, props.Theme.TextSecondary), true, nil)
	}
	return dataBackupConfirmButton(props, backup, id, props.Labels.BackupDelete, props.Labels.BackupDeleteConfirm, icons.ControlDelete, props.OnDeleteBackup)
}

// Keep confirmation tied to the backup even when a new entry takes its row index.
func dataBackupConfirmButton(props DataSettingsProps, backup DataBackup, id, label, confirmLabel, icon string, onConfirm func(string)) woxwidget.Widget {
	glyph := woxcomponent.IconGlyph(icon, 16, props.Theme.TextSecondary)
	if props.BackupRunning || props.DeletingBackupID != "" {
		return formTableIconButton(FormTableFieldProps{Theme: props.Theme}, id, label, nil, glyph, true, nil)
	}
	return woxcomponent.WoxConfirmIconButton(woxcomponent.ConfirmIconButtonProps{
		ID: id, TargetID: backup.ID, Label: label, ConfirmLabel: confirmLabel, IdleIcon: glyph, Theme: props.Theme, Tooltip: true,
		OnDelete: func() {
			if onConfirm != nil {
				onConfirm(backup.ID)
			}
		},
	})
}

// dataBackupOpenButton opens only the directory for this recovery point.
func dataBackupOpenButton(props DataSettingsProps, backup DataBackup, rowIndex int) woxwidget.Widget {
	id := fmt.Sprintf("data-backup-open-%d", rowIndex)
	button := formTableIconButton(FormTableFieldProps{Theme: props.Theme}, id, props.Labels.Open, nil, woxcomponent.FolderGlyph(16, props.Theme.TextSecondary), false, func() {
		if props.OnOpenPath != nil {
			props.OnOpenPath(backup.Path, dataErrorSectionBackup)
		}
	})
	return woxcomponent.WoxTooltip(woxcomponent.TooltipProps{Key: woxwidget.Key(id + "/hint"), Message: props.Labels.Open, Theme: props.Theme, Child: button})
}

func dataLogLevelField(props DataSettingsProps, width float32) woxwidget.Widget {
	level := strings.ToUpper(props.LogLevel)
	if level != "DEBUG" {
		level = "INFO"
	}
	controlWidth := min(props.Theme.Scaled(160), width*0.34)
	choice := woxwidget.Keyed{Key: SettingChoiceAnchorKey("LogLevel"), Child: woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
		ID: "data-log-level", Label: props.Labels.LogLevelTitle, Value: level, Width: controlWidth, Height: woxcomponent.SettingsControlHeight,
		Foreground: props.Theme.Text, Theme: props.Theme, OnTapBounds: props.OnOpenLogLevel,
	})}
	return woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
		Label: props.Labels.LogLevelTitle, Description: props.Labels.LogLevelDescription,
		Width: width, Child: choice, Theme: props.Theme,
	})
}

func dataLogActionsField(props DataSettingsProps, width float32) woxwidget.Widget {
	clearLabel := props.Labels.LogClearButton
	if props.ClearLogsArmed {
		clearLabel = props.Labels.LogClearConfirm
	}
	return woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
		Label: props.Labels.LogClearTitle, Description: props.Labels.LogClearDescription,
		Width: width, Theme: props.Theme,
		Child: woxwidget.Container{Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: props.Theme.Scaled(woxcomponent.SettingsContentGap), Children: []woxwidget.Widget{
			dataButton(props, "data-log-clear", clearLabel, woxcomponent.ButtonSecondary, props.OnClearLogs),
			dataButton(props, "data-log-open", props.Labels.LogOpenButton, woxcomponent.ButtonSecondary, props.OnOpenLog),
		}}},
	})
}

func dataButton(props DataSettingsProps, id, label string, variant woxcomponent.ButtonVariant, onTap func()) woxwidget.Widget {
	return woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: id, Label: label, Variant: variant, OnTap: onTap, Theme: props.Theme,
	})
}
