package wrapped

import (
	"strconv"
	"strings"
)

// exactAppCategories maps normalized cross-platform app names/executables to AppCategory.
// Read-only after package initialization so lookups are lock-free and never suffer substring false positives.
var exactAppCategories = func() map[string]AppCategory {
	m := make(map[string]AppCategory, 280)
	register := func(cat AppCategory, names ...string) {
		for _, n := range names {
			m[n] = cat
		}
	}

	register(AppCategoryAIAgent,
		"chatgpt", "claude", "claude code", "codex", "openai codex",
		"antigravity", "google antigravity", "cursor", "windsurf", "trae",
		"cline", "opencode", "kiro", "cherry studio", "cherrystudio",
		"lm studio", "ollama", "perplexity", "gemini", "google gemini",
		"copilot", "github copilot", "microsoft copilot", "deepseek",
		"doubao", "豆包", "kimi", "yuanbao", "元宝", "腾讯元宝",
		"qwen", "通义", "通义千问", "poe", "jan", "anythingllm", "msty", "chatbox",
	)

	register(AppCategoryMusic,
		"qqmusic", "qq音乐", "qq 音乐", "neteasemusic", "cloudmusic", "网易云音乐",
		"apple music", "music", "音乐", "spotify", "kugou", "酷狗", "酷狗音乐",
		"kuwo", "酷我", "酷我音乐", "汽水音乐", "sodamusic", "tidal",
		"youtube music", "soundcloud", "foobar2000", "itunes",
		"xiaoyuzhou", "小宇宙", "overcast", "pocket casts", "audible",
		"rhythmbox", "audacious", "strawberry", "yesplaymusic", "lx music", "洛雪音乐",
	)

	register(AppCategoryIDE,
		"visual studio code", "vscode", "code", "code - oss", "vscodium",
		"visual studio", "intellij idea", "idea", "goland", "pycharm",
		"webstorm", "clion", "rustrover", "android studio", "xcode",
		"zed", "sublime text", "neovim", "nvim", "vim", "gvim", "macvim",
		"fleet", "helix", "datagrip", "rider", "phpstorm", "rubymine",
		"notepad++", "nova", "bbedit",
	)

	register(AppCategoryTerminal,
		"terminal", "终端", "iterm", "iterm2", "warp", "ghostty",
		"wezterm", "alacritty", "kitty", "hyper", "windows terminal",
		"windowsterminal", "wt", "powershell", "windows powershell",
		"command prompt", "cmd", "命令提示符", "tabby", "finalshell",
		"termius", "electerm", "konsole", "gnome terminal", "gnome-terminal",
		"tilix", "terminator", "foot", "rio",
	)

	register(AppCategoryBrowser,
		"google chrome", "chrome", "chromium", "safari", "arc", "dia",
		"microsoft edge", "edge", "msedge", "firefox", "mozilla firefox",
		"brave", "brave browser", "vivaldi", "opera", "opera gx",
		"zen", "zen browser", "orion", "quark", "夸克", "夸克浏览器",
		"360浏览器", "360极速浏览器", "tor browser", "floorp", "helium",
	)

	register(AppCategoryChat,
		"wechat", "微信", "wecom", "wxwork", "企业微信",
		"feishu", "lark", "飞书", "dingtalk", "钉钉", "qq", "tim",
		"slack", "discord", "telegram", "whatsapp", "microsoft teams", "teams",
		"zoom", "zoom.us", "zoom workplace", "tencent meeting", "wemeet", "腾讯会议",
		"signal", "line", "messenger", "messages", "信息", "skype", "mattermost", "element",
	)

	register(AppCategoryNotes,
		"obsidian", "notion", "logseq", "bear", "craft",
		"notes", "apple notes", "备忘录", "onenote", "microsoft onenote",
		"evernote", "印象笔记", "yuque", "语雀", "siyuan", "思源", "思源笔记",
		"heptabase", "roam", "roam research", "typora", "flomo", "day one",
		"goodnotes", "notability", "ulysses", "ia writer", "joplin",
		"anytype", "capacities", "workflowy", "dynalist", "wolai", "我来",
	)

	register(AppCategoryDesign,
		"figma", "sketch", "photoshop", "adobe photoshop", "illustrator", "adobe illustrator",
		"lightroom", "adobe lightroom", "adobe lightroom classic",
		"premiere", "adobe premiere", "after effects", "adobe after effects",
		"indesign", "adobe indesign", "final cut pro", "final cut", "motion", "compressor",
		"davinci resolve", "capcut", "jianying", "jianyingpro", "剪映",
		"blender", "cinema 4d", "affinity designer", "affinity photo", "affinity publisher",
		"canva", "pixelmator", "eagle", "gimp", "inkscape", "kdenlive",
		"krita", "aseprite", "framer", "rive", "sketchbook", "spline",
	)

	register(AppCategoryRemote,
		"microsoft remote desktop", "windows app", "remote desktop connection", "mstsc", "远程桌面连接",
		"rustdesk", "anydesk", "teamviewer", "parsec", "moonlight",
		"sunlogin", "sunloginclient", "向日葵", "向日葵远程控制", "todesk",
		"vnc viewer", "realvnc", "royal tsx", "docker", "docker desktop", "orbstack",
		"postman", "apifox", "insomnia", "bruno", "tableplus",
		"navicat", "navicat premium", "dbeaver", "sequel ace", "proxyman",
		"charles", "wireshark", "transmit", "cyberduck", "filezilla",
		"fork", "sourcetree", "github desktop", "tower",
	)

	register(AppCategoryGame,
		"steam", "epic games", "epic games launcher", "battle.net", "战网",
		"wegame", "riot client", "league of legends", "英雄联盟",
		"genshin impact", "原神", "honkai: star rail", "崩坏：星穹铁道",
		"minecraft", "minecraft launcher", "prism launcher", "xbox",
		"playstation remote play", "openemu", "retroarch", "gog galaxy",
		"ea app", "ubisoft connect", "heroic", "lutris",
	)

	register(AppCategoryVideo,
		"bilibili", "哔哩哔哩", "youtube", "netflix", "iina", "vlc", "vlc media player",
		"potplayer", "potplayermini64", "potplayermini", "infuse", "plex", "emby", "jellyfin",
		"iqiyi", "爱奇艺", "qqlive", "腾讯视频", "youku", "优酷",
		"quicktime", "quicktime player", "obs", "obs studio", "mpv",
		"movist", "elmedia player", "tv", "apple tv", "芒果tv",
	)

	register(AppCategoryOffice,
		"microsoft word", "word", "winword", "microsoft excel", "excel",
		"microsoft powerpoint", "powerpoint", "powerpnt", "keynote", "pages", "numbers",
		"wps", "wps office", "libreoffice", "libreoffice writer", "libreoffice calc", "libreoffice impress",
		"mail", "apple mail", "邮件", "outlook", "microsoft outlook",
		"spark", "spark desktop", "thunderbird", "mimestream", "mailmate",
		"foxmail", "网易邮箱大师", "calendar", "apple calendar", "日历",
		"fantastical", "notion calendar", "cron", "todoist", "things", "things3",
		"ticktick", "滴答清单", "microsoft to do", "reminders", "提醒事项", "linear", "jira",
	)

	register(AppCategorySystem,
		"finder", "访达", "explorer", "file explorer", "文件资源管理器",
		"files", "nautilus", "dolphin", "thunar", "pcmanfm",
		"activity monitor", "活动监视器", "task manager", "任务管理器",
		"system monitor", "ksysguard", "mission center",
		"system settings", "系统设置", "system preferences", "系统偏好设置",
		"settings", "设置", "control panel", "控制面板",
		"privacy & security", "隐私与安全性", "1password", "bitwarden", "keepassxc",
		"raycast", "alfred", "surge", "clash", "clash verge", "clashx", "mihomo",
		"tailscale", "cleanmymac", "bartender", "stats", "istat menus",
		"disk utility", "磁盘工具", "console", "控制台",
		"keychain access", "钥匙串访问", "calculator", "计算器",
	)

	register(AppCategoryReading,
		"readwise", "readwise reader", "reeder", "netnewswire", "feedly", "inoreader",
		"kindle", "books", "apple books", "图书", "weread", "微信读书",
		"calibre", "zotero", "preview", "预览", "pdf expert",
		"adobe acrobat", "acrobat", "skim", "evince", "okular", "folo", "follow",
	)

	return m
}()

var appIDPrefixes = []string{
	"desktop:",
	"uwp:",
	"apps_folder:",
	"app:",
}

var appFileExtensions = []string{
	".app",
	".exe",
	".lnk",
	".desktop",
}

var appChannelSuffixes = []string{
	" - insiders",
	" insiders",
	" community edition",
	" professional",
	" ultimate",
	" community",
	" classic",
	" desktop",
	" preview",
	" nightly",
	" canary",
	" beta",
	" (64-bit)",
	" (x64)",
	" 64-bit",
	" studio",
	" lite",
	" dev",
	" pro",
	" ce",
	" cn",
	" 专业版",
	" mac版",
}

// ClassifyApp classifies a launched application by exact normalized lookup on its ID and display name.
// It avoids loose substring checks so unrelated utilities never produce false-positive category taglines.
func ClassifyApp(appID, appName string) AppCategory {
	trimmedID := strings.ToLower(strings.TrimSpace(appID))
	if strings.HasPrefix(trimmedID, "windows_setting:") {
		return AppCategorySystem
	}

	candidates := make([]string, 0, 2)
	if trimmedID != "" {
		rawID := trimmedID
		for _, prefix := range appIDPrefixes {
			if strings.HasPrefix(rawID, prefix) {
				rawID = strings.TrimSpace(rawID[len(prefix):])
				break
			}
		}
		if rawID != "" {
			candidates = append(candidates, rawID)
		}
	}
	if trimmedName := strings.TrimSpace(appName); trimmedName != "" {
		candidates = append(candidates, trimmedName)
	}

	for _, cand := range candidates {
		norm := normalizeAppKey(cand)
		if norm == "" {
			continue
		}
		if cat, ok := exactAppCategories[norm]; ok {
			return cat
		}
		if stripped := stripVersionAndChannelSuffix(norm); stripped != "" && stripped != norm {
			if cat, ok := exactAppCategories[stripped]; ok {
				return cat
			}
		}
	}
	return AppCategoryUnknown
}

func normalizeAppKey(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	for _, ext := range appFileExtensions {
		if strings.HasSuffix(s, ext) {
			s = strings.TrimSpace(s[:len(s)-len(ext)])
			break
		}
	}
	if s == "" {
		return ""
	}
	return strings.Join(strings.Fields(s), " ")
}

func stripVersionAndChannelSuffix(norm string) string {
	cur := norm
	for {
		prev := cur
		for _, suf := range appChannelSuffixes {
			if strings.HasSuffix(cur, suf) {
				cur = strings.TrimSpace(cur[:len(cur)-len(suf)])
			}
		}
		parts := strings.Fields(cur)
		if len(parts) > 1 && isVersionToken(parts[len(parts)-1]) {
			cur = strings.Join(parts[:len(parts)-1], " ")
		}
		if cur == prev || cur == "" {
			break
		}
	}
	return cur
}

func isVersionToken(tok string) bool {
	s := strings.TrimPrefix(tok, "v")
	if s == "" {
		return false
	}
	// Accept year/version numbers like "2026", "2025.3", "1.0", "2" while rejecting ordinary words.
	hasDigit := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			hasDigit = true
			continue
		}
		if c != '.' {
			return false
		}
	}
	if !hasDigit {
		return false
	}
	if !strings.Contains(s, ".") {
		n, err := strconv.Atoi(s)
		return err == nil && ((n >= 2000 && n <= 2099) || n <= 30)
	}
	return true
}
