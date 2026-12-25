package icons

import "wox/common"

// Keep the front sheet large enough for a single mark at menu size.
const markedCopySheets = `<rect x="8" y="8" width="13" height="13" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>`

const homepageOutline = `<path d="M3 10.5 12 3l9 7.5M5 9.5V19q0 1.5 1.5 1.5h11Q19 20.5 19 19V9.5M9 14h6"/>`
const pinOutline = `<path d="M8 4h8m-1 0v6l3 4H6l3-4V4m3 10v6"/>`

// Action and menu outlines share a 24-unit grid and follow the active row's label color.
func newActionIcon(paths string) common.WoxImage {
	return common.NewWoxImageSvg(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="var(--wox-theme-icon-color)" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`)
}

var defaultActionIcons = map[string]common.WoxImage{
	ActionNewWindow:            newActionIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M12 12v5M9.5 14.5h5"/>`),
	ActionHotkey:               newActionIcon(`<rect x="2.5" y="5" width="19" height="14" rx="2.5"/><path d="M6.5 10h.01M10.2 10h.01M13.8 10h.01M17.5 10h.01M8 14h8"/>`),
	ActionFeedback:             newActionIcon(`<path d="M6 4h12a2.5 2.5 0 0 1 2.5 2.5V15a2.5 2.5 0 0 1-2.5 2.5H10L5.5 21v-3.55a2.5 2.5 0 0 1-2-2.45V6.5A2.5 2.5 0 0 1 6 4Z"/><path d="M7.5 8.5h9M7.5 13h6"/>`),
	ActionDebug:                newActionIcon(`<path d="m8 3 2 2m6-2-2 2M9 8V7a3 3 0 0 1 6 0v1M6 12H2m16 0h4M6 17H3l-1 3m16-3h3l1 3M7 9H4L2 6m15 3h3l2-3M12 12v9"/><rect x="6" y="8" width="12" height="13" rx="6"/>`),
	ActionInstall:              newActionIcon(`<path d="M12 4v12M8 12l4 4 4-4M5 20h14"/>`),
	ActionPin:                  newActionIcon(pinOutline),
	ActionUnpin:                newActionIcon(pinOutline + `<path d="M5 5l14 14"/>`),
	ActionRevertRanking:        newActionIcon(`<path d="M4 10a8 8 0 1 1 1.7 7.2M4 5v5h5"/>`),
	ActionQueryAlias:           newActionIcon(`<path d="M5 21V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16l-7-4zM9 10h6M12 7v6"/>`),
	ActionResultAlias:          newActionIcon(`<path d="M3 5a2 2 0 0 1 2-2h7l8.5 8.5a2 2 0 0 1 0 2.8l-6.2 6.2a2 2 0 0 1-2.8 0L3 12z"/><circle cx="8" cy="8" r="1"/>`),
	ActionOpenContainingFolder: newActionIcon(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`),
	ActionBrowse:               newActionIcon(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zM8 13h8m-3-3 3 3-3 3"/>`),
	ActionContextMenu:          newActionIcon(`<path d="M9 18H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h13a2 2 0 0 1 2 2v4M7 8.5h9M7 13h2M12 12l9 3-4 2-2 4Z"/>`),
	ActionPreview:              newActionIcon(`<path d="M3 12s3-6.5 9-6.5 9 6.5 9 6.5-3 6.5-9 6.5S3 12 3 12z"/><circle cx="12" cy="12" r="3"/>`),
	ActionPopup:                newActionIcon(`<path d="M9 19H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2h13a2 2 0 0 1 2 2v2"/><rect x="12" y="12" width="9" height="7" rx="1.5"/>`),
	// Eye-off keeps only the two lid arcs and the slash. The pupil arc made this
	// the densest verb in the panel without adding meaning next to the slash.
	ActionHide:                 newActionIcon(`<path d="M3 3l18 18"/><path d="M10.4 5.7A9.6 9.6 0 0 1 12 5.5c6 0 9 6.5 9 6.5a15.7 15.7 0 0 1-2.7 3.5"/><path d="M6.6 6.6A15.5 15.5 0 0 0 3 12s3 6.5 9 6.5a9 9 0 0 0 3.4-.7"/>`),
	ActionAirdrop:              newActionIcon(`<circle cx="12" cy="12" r="2"/><circle cx="12" cy="12" r="5.5"/><circle cx="12" cy="12" r="9"/>`),
	ActionCopy:                 newActionIcon(`<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>`),
	ActionCopyPath:             newActionIcon(markedCopySheets + `<path d="M16 12l-3 5"/>`),
	ActionCopyName:             newActionIcon(markedCopySheets + `<path d="M12 12h5m-2.5 0v5"/>`),
	ActionCopyOriginal:         newActionIcon(markedCopySheets + `<path d="M17 14.5h-5m2.5-2.5L12 14.5l2.5 2.5"/>`),
	ActionCopyText:             newActionIcon(markedCopySheets + `<path d="M12 13h5m-5 3.5h3"/>`),
	ActionCopyImage:            newActionIcon(markedCopySheets + `<path d="m11.5 17 2.5-3 3.5 3M17 12h.01"/>`),
	ActionCopyExpression:       newActionIcon(markedCopySheets + `<path d="M12 13h5m-5 3.5h5"/>`),
	ActionCopyRGB:              newActionIcon(markedCopySheets + `<path d="M11.5 14v3m3-5v5m3-4v4"/>`),
	ActionCopyHSL:              newActionIcon(markedCopySheets + `<circle cx="14.5" cy="14.5" r="2.7"/>`),
	ActionCopyComplement:       newActionIcon(markedCopySheets + `<path d="M13 11.5a3 3 0 0 1 0 6z"/>`),
	ActionCopyAnalogous:        newActionIcon(markedCopySheets + `<path d="m14 12-2.5 5m6-5L15 17"/>`),
	ActionAddToHomepage:        newActionIcon(homepageOutline + `<path d="M12 11v6"/>`),
	ActionRemoveFromHomepage:   newActionIcon(homepageOutline),
	ActionOpen:                 newActionIcon(`<path d="M14 5h5v5M19 5l-9 9"/><path d="M13 7H6a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h9a2 2 0 0 0 2-2v-7"/>`),
	ActionJump:                 newActionIcon(`<path d="M4 19v-5a6 6 0 0 1 6-6h10m-5-5 5 5-5 5"/>`),
	ActionOpenInSystemTerminal: newActionIcon(`<path d="m6 8 5 4-5 4M12 16h7"/>`),
	ActionTerminal:             newActionIcon(`<rect x="3" y="4.5" width="18" height="15" rx="2.5"/><path d="m7 9 3.5 3L7 15m6 0h4"/>`),
	ActionCode:                 newActionIcon(`<path d="m8 6-5 6 5 6m8-12 5 6-5 6"/>`),
	ActionTerminate:            newActionIcon(`<circle cx="12" cy="12" r="9"/><path d="m9 9 6 6M15 9l-6 6"/>`),
	ActionText:                 newActionIcon(`<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v5h5M9 12h6M9 16h6"/>`),
	ActionError:                newActionIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 8v5M12 16h.01"/>`),
	ActionCorrect:              newActionIcon(`<circle cx="12" cy="12" r="9"/><path d="m8 12 3 3 5-6"/>`),
	ActionMarkUnread:           newActionIcon(`<rect x="3" y="5" width="18" height="14" rx="2.5"/><path d="m4 7 8 6 8-6"/>`),
	ActionSettings:             newActionIcon(`<path d="M10.5 3h3l.6 2.1 1.3.5 1.9-1 2.1 2.1-1 1.9.5 1.3 2.1.6v3l-2.1.6-.5 1.3 1 1.9-2.1 2.1-1.9-1-1.3.5-.6 2.1h-3l-.6-2.1-1.3-.5-1.9 1-2.1-2.1 1-1.9-.5-1.3L3 13.5v-3l2.1-.6.5-1.3-1-1.9 2.1-2.1 1.9 1 1.3-.5Z"/><circle cx="12" cy="12" r="3"/>`),
	// Star pairs with Unstar for "Favorites", the per-plugin collections a user
	// curates (clipboard, color, folder, notes). Pin/Unpin above are reserved for
	// the global "Pin in current query" ranking action, which appears on every
	// result; keeping the two glyphs distinct is what stops an Action Panel from
	// showing two identical pins side by side.
	ActionStar:      newActionIcon(`<path d="m12 3 2.6 5.4 6 .9-4.3 4.2 1 5.9L12 16.8 6.7 19.4l1-5.9L3.4 9.3l6-.9z"/>`),
	ActionUnstar:    newActionIcon(`<path d="m12 3 2.6 5.4 6 .9-4.3 4.2 1 5.9L12 16.8 6.7 19.4l1-5.9L3.4 9.3l6-.9z"/><path d="M5 5l14 14"/>`),
	ActionMoveUp:    newActionIcon(`<path d="M12 19V5m-5 5 5-5 5 5"/>`),
	ActionMoveDown:  newActionIcon(`<path d="M12 5v14m-5-5 5 5 5-5"/>`),
	ActionMoveLeft:  newActionIcon(`<path d="M19 12H5m5-5-5 5 5 5"/>`),
	ActionMoveRight: newActionIcon(`<path d="M5 12h14m-5-5 5 5-5 5"/>`),
	ActionSwitch:    newActionIcon(`<path d="M4 8h16l-4-4m4 12H4l4 4"/>`),
	ActionLock:      newActionIcon(`<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>`),
	ActionDelete:    newActionIcon(`<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>`),
	// Exit is "leave Wox", so it uses the door-and-arrow log-out glyph and pairs
	// with ActionOpen's frame-and-arrow. Power-off lives in SysShutdown.
	// Fixed red keeps quitting recognizable on both light and dark launcher surfaces.
	ActionExit:               common.NewWoxImageSvg(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="#EF4444" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5M21 12H9"/></svg>`),
	ActionCPUProfile:         newActionIcon(`<rect x="7" y="7" width="10" height="10" rx="1"/><path d="M9 3v4M15 3v4M9 17v4M15 17v4M3 9h4M3 15h4M17 9h4M17 15h4"/>`),
	ActionSearch:             newActionIcon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>`),
	ActionUpdate:             newActionIcon(`<path d="M20 11a8 8 0 1 0-2.34 5.66M20 4v7h-7"/>`),
	ActionRunAsAdministrator: newActionIcon(`<path d="M12 3 5 6v5c0 4.8 2.9 8.2 7 10 4.1-1.8 7-5.2 7-10V6z"/><path d="m9 12 2 2 4-4"/>`),
	ActionExecute:            newActionIcon(`<path d="M13 2 4.5 13.5h5.5L9 22l10-13h-6z"/>`),
	ActionExecuteBackground:  newActionIcon(`<path d="M15 3 8 13h5l-1 8 9-12h-6zM3 8h4m-4 9h5"/>`),
	// Play is stroked like Pause and Skip so media rows do not mix a filled
	// triangle with outlined neighbours.
	ActionRun:           newActionIcon(`<path d="M8 5v14l11-7z"/>`),
	ActionEdit:          newActionIcon(`<path d="M13.5 6.5l4 4M4 20h4l10.5-10.5a2.83 2.83 0 1 0-4-4L4 16v4z"/>`),
	ActionSave:          newActionIcon(`<path d="M5 4h11l4 4v10a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V5a1 1 0 0 1 1-1zM8 4v6h7V4M8 20v-6h8v6"/>`),
	ActionUpgrade:       newActionIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 16V8M8 11l4-4 4 4"/>`),
	ActionTooltip:       newActionIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7h.01"/>`),
	ActionMultipleFiles: newActionIcon(`<path d="M8 5h8l4 4v10H8z"/><path d="M16 5v4h4M4 9v12h12"/>`),
	ActionVolume:        newActionIcon(`<path d="M4 9h4l5-4v14l-5-4H4z"/><path d="M16 8.5a5 5 0 0 1 0 7"/>`),
	ActionVolumeUp:      newActionIcon(`<path d="M4 9h4l5-4v14l-5-4H4z"/><path d="M18.5 9.5v5M16 12h5"/>`),
	ActionVolumeDown:    newActionIcon(`<path d="M4 9h4l5-4v14l-5-4H4z"/><path d="M16 12h5"/>`),
	ActionMute:          newActionIcon(`<path d="M4 9h4l5-4v14l-5-4H4z"/><path d="m16 9 5 5M21 9l-5 5"/>`),
	ActionPause:         newActionIcon(`<path d="M8 5v14M16 5v14"/>`),
	// Equal side bearings and a slightly shorter triangle balance the ink inside circular controls.
	ActionSkipNext:     newActionIcon(`<path d="M5 7v10l11-5zM19 6v12"/>`),
	ActionSkipPrevious: newActionIcon(`<path d="M19 7v10l-11-5zM5 6v12"/>`),
	ActionPaste:        newActionIcon(`<rect x="6" y="7" width="12" height="14" rx="2"/><path d="M9 7V5h6v2M9 13h6M9 17h4"/>`),
	ActionAdd:          newActionIcon(`<path d="M12 5v14M5 12h14"/>`),
	ActionRemove:       newActionIcon(`<path d="M5 12h14"/>`),
}
