package wrapped

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClassifyAppCrossPlatformAndExact(t *testing.T) {
	cases := []struct {
		name    string
		appID   string
		appName string
		want    AppCategory
	}{
		// AI & Agent
		{"chatgpt mac", "desktop:ChatGPT.app", "ChatGPT", AppCategoryAIAgent},
		{"claude code", "desktop:Claude Code.app", "Claude Code", AppCategoryAIAgent},
		{"codex", "desktop:Codex.app", "Codex", AppCategoryAIAgent},
		{"antigravity", "desktop:Antigravity.app", "Antigravity", AppCategoryAIAgent},
		{"cursor win", "desktop:Cursor.exe", "Cursor", AppCategoryAIAgent},
		{"doubao zh", "desktop:豆包.app", "豆包", AppCategoryAIAgent},

		// Music (must never collide with QQ chat)
		{"qqmusic mac", "desktop:QQMusic.app", "QQ音乐", AppCategoryMusic},
		{"netease", "desktop:NetEaseMusic.app", "网易云音乐", AppCategoryMusic},
		{"spotify linux", "desktop:spotify.desktop", "Spotify", AppCategoryMusic},
		{"apple music", "desktop:Music.app", "音乐", AppCategoryMusic},

		// Chat
		{"qq exact", "desktop:QQ.app", "QQ", AppCategoryChat},
		{"wechat win", "desktop:WeChat.exe", "微信", AppCategoryChat},
		{"feishu", "desktop:Feishu.app", "飞书", AppCategoryChat},

		// IDE & Terminal
		{"vscode insiders", "desktop:Visual Studio Code - Insiders.app", "Visual Studio Code - Insiders", AppCategoryIDE},
		{"idea versioned", "desktop:IntelliJ IDEA 2025.3 Ultimate.app", "IntelliJ IDEA 2025.3 Ultimate", AppCategoryIDE},
		{"xcode", "desktop:Xcode.app", "Xcode", AppCategoryIDE},
		{"terminal mac", "desktop:Terminal.app", "终端", AppCategoryTerminal},
		{"windows terminal", "uwp:WindowsTerminal", "Windows Terminal", AppCategoryTerminal},
		{"ghostty", "desktop:Ghostty.app", "Ghostty", AppCategoryTerminal},

		// Browser
		{"arc exact", "desktop:Arc.app", "Arc", AppCategoryBrowser},
		{"chrome win", "desktop:chrome.exe", "Google Chrome", AppCategoryBrowser},
		{"edge", "desktop:msedge.exe", "Microsoft Edge", AppCategoryBrowser},

		// Notes, Design, Remote, Game, Video, Office, System, Reading
		{"obsidian", "desktop:Obsidian.app", "Obsidian", AppCategoryNotes},
		{"photoshop 2026", "desktop:Adobe Photoshop 2026.app", "Adobe Photoshop 2026", AppCategoryDesign},
		{"msrdp", "desktop:Microsoft Remote Desktop.app", "Microsoft Remote Desktop", AppCategoryRemote},
		{"steam", "desktop:steam.exe", "Steam", AppCategoryGame},
		{"iina", "desktop:IINA.app", "IINA", AppCategoryVideo},
		{"wps", "desktop:wps.exe", "WPS Office", AppCategoryOffice},
		{"windows settings", "windows_setting:display", "Display", AppCategorySystem},
		{"activity monitor", "desktop:Activity Monitor.app", "活动监视器", AppCategorySystem},
		{"weread", "desktop:WeRead.app", "微信读书", AppCategoryReading},

		// Strict non-false-positive boundary checks
		{"archive utility != arc", "desktop:Archive Utility.app", "归档实用工具", AppCategoryUnknown},
		{"coderunner != code", "desktop:CodeRunner.app", "CodeRunner", AppCategoryUnknown},
		{"mailchimp != mail", "desktop:MailChimp.app", "MailChimp", AppCategoryUnknown},
		{"notesexporter != notes", "desktop:NotesExporter.app", "NotesExporter", AppCategoryUnknown},
		{"unknown app", "desktop:MyCustomTool.app", "MyCustomTool", AppCategoryUnknown},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, ClassifyApp(tc.appID, tc.appName))
		})
	}
}
