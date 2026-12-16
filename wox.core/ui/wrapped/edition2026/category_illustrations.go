package edition2026

import (
	"fmt"
	"wox/common"
	"wox/wrapped"
)

func ambientGlowSVG(gradID, body string) common.WoxImage {
	return common.NewWoxImageSvg(fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 96 96"><defs><radialGradient id="%s" gradientUnits="userSpaceOnUse" cx="48" cy="48" r="46"><stop offset="0%%" stop-color="#F2A65A" stop-opacity="0.22"/><stop offset="48%%" stop-color="#F2A65A" stop-opacity="0.08"/><stop offset="100%%" stop-color="#F2A65A" stop-opacity="0"/></radialGradient></defs><circle cx="48" cy="48" r="46" fill="url(#%s)"/>%s</svg>`,
		gradID, gradID, body,
	))
}

// appCategoryAmbientImage returns the smooth radial-glow Bauhaus SVG emblem for one AppCategory.
func appCategoryAmbientImage(category wrapped.AppCategory) common.WoxImage {
	switch category {
	case wrapped.AppCategoryMusic:
		return ambientGlowSVG("gl_music",
			`<path fill="none" stroke="#F5F5F7" stroke-opacity="0.88" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" d="M39 58V32.5l24-5.5v25"/><path fill="none" stroke="#F2A65A" stroke-width="2.6" stroke-linecap="round" d="M39 39.5l24-5.5"/><ellipse cx="33.5" cy="58.5" rx="6.2" ry="4.6" transform="rotate(-14 33.5 58.5)" fill="#F2A65A"/><ellipse cx="57.5" cy="52.5" rx="6.2" ry="4.6" transform="rotate(-14 57.5 52.5)" fill="#F2A65A"/><path fill="none" stroke="#F5F5F7" stroke-opacity="0.32" stroke-width="2" stroke-linecap="round" d="M70 36c3 4 3 12 0 16"/>`,
		)
	case wrapped.AppCategoryAIAgent:
		return ambientGlowSVG("gl_ai",
			`<path fill="#F2A65A" d="M46 21c1.8 14.5 6.5 19.2 21 21c-14.5 1.8-19.2 6.5-21 21c-1.8-14.5-6.5-19.2-21-21c14.5-1.8 19.2-6.5 21-21Z"/><path fill="#F5F5F7" fill-opacity="0.9" d="M67 52c.9 5.8 2.8 7.7 8.6 8.6c-5.8.9-7.7 2.8-8.6 8.6c-.9-5.8-2.8-7.7-8.6-8.6c5.8-.9 7.7-2.8 8.6-8.6Z"/><circle cx="29" cy="64" r="2.6" fill="#F5F5F7" fill-opacity="0.45"/>`,
		)
	case wrapped.AppCategoryIDE:
		return ambientGlowSVG("gl_ide",
			`<rect x="22" y="26" width="52" height="44" rx="8" fill="#1E1E24" fill-opacity="0.7" stroke="#F5F5F7" stroke-opacity="0.75" stroke-width="2.2"/><path fill="none" stroke="#F5F5F7" stroke-opacity="0.9" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" d="M37 42l-7 6l7 6M59 42l7 6l-7 6"/><path fill="none" stroke="#F2A65A" stroke-width="2.8" stroke-linecap="round" d="M51 39l-6 18"/>`,
		)
	case wrapped.AppCategoryTerminal:
		return ambientGlowSVG("gl_term",
			`<rect x="22" y="27" width="52" height="42" rx="8" fill="#16161A" fill-opacity="0.85" stroke="#F5F5F7" stroke-opacity="0.75" stroke-width="2.2"/><path fill="none" stroke="#F2A65A" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round" d="M32 41l9 7l-9 7"/><line x1="46" y1="55" x2="60" y2="55" stroke="#F5F5F7" stroke-opacity="0.88" stroke-width="2.8" stroke-linecap="round"/>`,
		)
	case wrapped.AppCategoryBrowser:
		return ambientGlowSVG("gl_br",
			`<circle cx="48" cy="48" r="23" fill="#1E1E24" fill-opacity="0.65" stroke="#F5F5F7" stroke-opacity="0.78" stroke-width="2.2"/><polygon points="57,39 51,51 45,45" fill="#F2A65A"/><polygon points="39,57 45,45 51,51" fill="#F5F5F7" fill-opacity="0.45"/>`,
		)
	case wrapped.AppCategoryChat:
		return ambientGlowSVG("gl_chat",
			`<rect x="23" y="28" width="36" height="26" rx="8" fill="#1E1E24" fill-opacity="0.75" stroke="#F5F5F7" stroke-opacity="0.78" stroke-width="2.2"/><rect x="37" y="44" width="36" height="25" rx="8" fill="#2A221B" fill-opacity="0.92" stroke="#F2A65A" stroke-width="2.2"/><circle cx="47" cy="56.5" r="2.2" fill="#F2A65A"/><circle cx="55" cy="56.5" r="2.2" fill="#F2A65A"/><circle cx="63" cy="56.5" r="2.2" fill="#F2A65A"/>`,
		)
	case wrapped.AppCategoryNotes:
		return ambientGlowSVG("gl_notes",
			`<rect x="27" y="23" width="42" height="50" rx="7" fill="#1E1E24" fill-opacity="0.75" stroke="#F5F5F7" stroke-opacity="0.78" stroke-width="2.2"/><line x1="35" y1="23" x2="35" y2="73" stroke="#F5F5F7" stroke-opacity="0.32" stroke-width="2"/><path fill="#F2A65A" d="M52 23h9v18l-4.5-3.2L52 41Z"/><line x1="41" y1="49" x2="61" y2="49" stroke="#F5F5F7" stroke-opacity="0.42" stroke-width="2.2" stroke-linecap="round"/><line x1="41" y1="57" x2="56" y2="57" stroke="#F5F5F7" stroke-opacity="0.42" stroke-width="2.2" stroke-linecap="round"/>`,
		)
	case wrapped.AppCategoryDesign:
		return ambientGlowSVG("gl_des",
			`<rect x="25" y="37" width="29" height="29" rx="6" fill="#1E1E24" fill-opacity="0.7" stroke="#F5F5F7" stroke-opacity="0.78" stroke-width="2.2"/><circle cx="55" cy="41" r="15.5" fill="#F2A65A" fill-opacity="0.18" stroke="#F2A65A" stroke-width="2.2"/>`,
		)
	case wrapped.AppCategoryRemote:
		return ambientGlowSVG("gl_rem",
			`<rect x="23" y="27" width="31" height="22" rx="5" fill="#1E1E24" fill-opacity="0.75" stroke="#F5F5F7" stroke-opacity="0.75" stroke-width="2.1"/><rect x="42" y="47" width="31" height="22" rx="5" fill="#2A221B" fill-opacity="0.92" stroke="#F2A65A" stroke-width="2.1"/><path fill="none" stroke="#F2A65A" stroke-width="2.2" stroke-linecap="round" d="M38 49v6a3 3 0 0 0 3 3h1"/>`,
		)
	case wrapped.AppCategoryGame:
		return ambientGlowSVG("gl_game",
			`<rect x="22" y="34" width="52" height="28" rx="14" fill="#1E1E24" fill-opacity="0.75" stroke="#F5F5F7" stroke-opacity="0.8" stroke-width="2.2"/><path stroke="#F5F5F7" stroke-opacity="0.88" stroke-width="2.6" stroke-linecap="round" d="M35 43v10m-5-5h10"/><circle cx="59" cy="45" r="2.6" fill="#F2A65A"/><circle cx="64" cy="51" r="2.6" fill="#F2A65A"/>`,
		)
	case wrapped.AppCategoryVideo:
		return ambientGlowSVG("gl_vid",
			`<rect x="22" y="29" width="52" height="38" rx="8" fill="#1E1E24" fill-opacity="0.75" stroke="#F5F5F7" stroke-opacity="0.78" stroke-width="2.2"/><polygon points="42,39 58,48 42,57" fill="#F2A65A"/>`,
		)
	case wrapped.AppCategoryOffice:
		return ambientGlowSVG("gl_off",
			`<rect x="27" y="23" width="42" height="50" rx="7" fill="#1E1E24" fill-opacity="0.75" stroke="#F5F5F7" stroke-opacity="0.78" stroke-width="2.2"/><line x1="36" y1="36" x2="54" y2="36" stroke="#F2A65A" stroke-width="2.8" stroke-linecap="round"/><line x1="36" y1="45" x2="60" y2="45" stroke="#F5F5F7" stroke-opacity="0.45" stroke-width="2.2" stroke-linecap="round"/><line x1="36" y1="53" x2="60" y2="53" stroke="#F5F5F7" stroke-opacity="0.45" stroke-width="2.2" stroke-linecap="round"/><line x1="36" y1="61" x2="50" y2="61" stroke="#F5F5F7" stroke-opacity="0.45" stroke-width="2.2" stroke-linecap="round"/>`,
		)
	case wrapped.AppCategorySystem:
		return ambientGlowSVG("gl_sys",
			`<line x1="25" y1="35" x2="71" y2="35" stroke="#F5F5F7" stroke-opacity="0.42" stroke-width="2.4" stroke-linecap="round"/><line x1="25" y1="48" x2="71" y2="48" stroke="#F5F5F7" stroke-opacity="0.42" stroke-width="2.4" stroke-linecap="round"/><line x1="25" y1="61" x2="71" y2="61" stroke="#F5F5F7" stroke-opacity="0.42" stroke-width="2.4" stroke-linecap="round"/><circle cx="38" cy="35" r="4.2" fill="#F5F5F7" fill-opacity="0.9"/><circle cx="57" cy="48" r="4.5" fill="#F2A65A"/><circle cx="43" cy="61" r="4.2" fill="#F5F5F7" fill-opacity="0.9"/>`,
		)
	case wrapped.AppCategoryReading:
		return ambientGlowSVG("gl_read",
			`<path fill="#1E1E24" fill-opacity="0.72" stroke="#F5F5F7" stroke-opacity="0.78" stroke-width="2.2" stroke-linejoin="round" d="M23 31h21c2.5 0 4 1.8 4 4.5V67c-2.2-1.8-5.5-2.5-9-2.5H23Z"/><path fill="#1E1E24" fill-opacity="0.72" stroke="#F5F5F7" stroke-opacity="0.78" stroke-width="2.2" stroke-linejoin="round" d="M73 31H52c-2.5 0-4 1.8-4 4.5V67c2.2-1.8 5.5-2.5 9-2.5h16Z"/><path fill="#F2A65A" d="M58 31h6v15l-3-2.5l-3 2.5Z"/>`,
		)
	default:
		return ambientGlowSVG("gl_unk",
			`<rect x="27" y="27" width="19" height="19" rx="5.5" fill="#1E1E24" stroke="#F5F5F7" stroke-opacity="0.55" stroke-width="2"/><rect x="50" y="27" width="19" height="19" rx="5.5" fill="#F2A65A" fill-opacity="0.24" stroke="#F2A65A" stroke-width="2.2"/><rect x="27" y="50" width="19" height="19" rx="5.5" fill="#1E1E24" stroke="#F5F5F7" stroke-opacity="0.55" stroke-width="2"/><rect x="50" y="50" width="19" height="19" rx="5.5" fill="#1E1E24" stroke="#F5F5F7" stroke-opacity="0.55" stroke-width="2"/>`,
		)
	}
}
