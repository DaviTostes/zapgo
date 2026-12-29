// Package theme define as cores e a folha de estilo dos temas do ZapGo.
package theme

import (
	"fmt"
	"strings"
	"sync"
)

// Theme é a paleta completa de um tema.
type Theme struct {
	ID    string
	Name  string
	Light bool

	Window   string
	Panel    string
	PanelAlt string
	Border   string

	Text  string
	Muted string
	Faint string

	Accent  string
	Accent2 string

	BubbleIn      string
	BubbleInText  string
	BubbleOutFrom string
	BubbleOutTo   string
	BubbleOutText string

	MetaIn  string
	MetaOut string
	Link    string

	Online     string
	UnreadBG   string
	UnreadText string

	ChipBG         string
	ChipActive     string
	ChipActiveText string

	InputBG     string
	InputBorder string
	SendBG      string

	Danger       string
	DateChipBG   string
	DateChipText string

	SelectionFrom string
	SelectionTo   string

	WallpaperFrom    string
	WallpaperTo      string
	WallpaperOverlay string

	AvatarColors []string

	Radius      int
	PanelRadius int
	FontFamily  string
	FontSize    int
}

var (
	mu         sync.RWMutex
	current    = auroraTheme()
	allOnce    sync.Once
	allThemes  []Theme
	themesByID map[string]Theme
)

func initCatalog() {
	allOnce.Do(func() {
		allThemes = []Theme{
			auroraTheme(),
			obsidianTheme(),
			emeraldTheme(),
			midnightTheme(),
			sakuraTheme(),
			nordTheme(),
			draculaTheme(),
			gruvboxTheme(),
			oceanTheme(),
			graphiteTheme(),
			wineTheme(),
			solarTheme(),
			amberTheme(),
			forestTheme(),
			neonTheme(),
			coffeeTheme(),
			volcanoTheme(),
			nightTheme(),
			mossTheme(),
			vaporTheme(),
			daylightTheme(),
			roseTheme(),
			latteTheme(),
			mintTheme(),
			sandTheme(),
			skyTheme(),
			lavenderTheme(),
			iceTheme(),
			peachTheme(),
			paperTheme(),
		}
		themesByID = make(map[string]Theme, len(allThemes))
		for _, t := range allThemes {
			themesByID[t.ID] = t
		}
	})
}

// Current devolve o tema ativo.
func Current() Theme {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// SetCurrent troca o tema ativo.
func SetCurrent(t Theme) {
	mu.Lock()
	current = t
	mu.Unlock()
}

// ByID devolve um tema pelo ID (ou o Aurora).
func ByID(id string) Theme {
	initCatalog()
	if t, ok := themesByID[id]; ok {
		return t
	}
	return allThemes[0]
}

// All lista os temas disponíveis (cacheado).
func All() []Theme {
	initCatalog()
	return allThemes
}

func base(radius, panelRadius int) Theme {
	return Theme{
		Radius:      radius,
		PanelRadius: panelRadius,
		FontFamily:  `"Inter", "Noto Sans", "DejaVu Sans", sans-serif`,
		FontSize:    14,
	}
}

func auroraTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "aurora", "Aurora"
	t.Window = "#08060f"
	t.Panel = "#100b1c"
	t.PanelAlt = "#17102a"
	t.Border = "#241a3d"
	t.Text = "#f4f0ff"
	t.Muted = "#a89cc8"
	t.Faint = "#6f658c"
	t.Accent = "#8b5cf6"
	t.Accent2 = "#7c3aed"
	t.BubbleIn = "#1d1633"
	t.BubbleInText = "#f1ebff"
	t.BubbleOutFrom = "#8b5cf6"
	t.BubbleOutTo = "#6d28d9"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#9c90bd"
	t.MetaOut = "#efe7ff"
	t.Link = "#c4b5fd"
	t.Online = "#3ddc84"
	t.UnreadBG = "#8b5cf6"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#1a1230"
	t.ChipActive = "#8b5cf6"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#171028"
	t.InputBorder = "#2c2148"
	t.SendBG = "#8b5cf6"
	t.Danger = "#ff6b81"
	t.DateChipBG = "#241a3f"
	t.DateChipText = "#cfc3ee"
	t.SelectionFrom = "#3b2470"
	t.SelectionTo = "#2a1855"
	t.WallpaperFrom = "#1a0f33"
	t.WallpaperTo = "#0b0714"
	t.WallpaperOverlay = "#0b0714"
	t.AvatarColors = []string{"#8b5cf6", "#6366f1", "#ec4899", "#14b8a6", "#f59e0b", "#ef4444"}
	return t
}

func obsidianTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "obsidian", "Obsidian"
	t.Window = "#0b0d10"
	t.Panel = "#13161b"
	t.PanelAlt = "#1a1e25"
	t.Border = "#262c36"
	t.Text = "#eef1f6"
	t.Muted = "#9aa4b2"
	t.Faint = "#66707e"
	t.Accent = "#4f8cff"
	t.Accent2 = "#3b74e0"
	t.BubbleIn = "#1d222b"
	t.BubbleInText = "#eef1f6"
	t.BubbleOutFrom = "#4f8cff"
	t.BubbleOutTo = "#2f5fbf"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#8f99a8"
	t.MetaOut = "#e6efff"
	t.Link = "#9cc0ff"
	t.Online = "#3ddc84"
	t.UnreadBG = "#4f8cff"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#1b2029"
	t.ChipActive = "#4f8cff"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#171b22"
	t.InputBorder = "#2b323d"
	t.SendBG = "#4f8cff"
	t.Danger = "#ff6b81"
	t.DateChipBG = "#20252f"
	t.DateChipText = "#b8c1cf"
	t.SelectionFrom = "#233a63"
	t.SelectionTo = "#172844"
	t.WallpaperFrom = "#121a2a"
	t.WallpaperTo = "#0b0d10"
	t.WallpaperOverlay = "#0b0d10"
	t.AvatarColors = []string{"#4f8cff", "#22c1c3", "#a78bfa", "#f59e0b", "#f472b6", "#34d399"}
	return t
}

func emeraldTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "emerald", "Emerald"
	t.Window = "#0b100e"
	t.Panel = "#0f1513"
	t.PanelAlt = "#111a17"
	t.Border = "#263a33"
	t.Text = "#e6f0ec"
	t.Muted = "#8ea8a0"
	t.Faint = "#6f8880"
	t.Accent = "#1f6f57"
	t.Accent2 = "#25846a"
	t.BubbleIn = "#16211d"
	t.BubbleInText = "#e6f0ec"
	t.BubbleOutFrom = "#1f6f57"
	t.BubbleOutTo = "#17624d"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#9fb8b0"
	t.MetaOut = "#cfeee4"
	t.Link = "#7fd1b0"
	t.Online = "#3ddc84"
	t.UnreadBG = "#1f6f57"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#16211d"
	t.ChipActive = "#1f6f57"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#16211d"
	t.InputBorder = "#263a33"
	t.SendBG = "#1f6f57"
	t.Danger = "#ff8a8a"
	t.DateChipBG = "#1b2723"
	t.DateChipText = "#bfd6cd"
	t.SelectionFrom = "#1b3a31"
	t.SelectionTo = "#122a23"
	t.WallpaperFrom = "#13241f"
	t.WallpaperTo = "#0b100e"
	t.WallpaperOverlay = "#0b100e"
	t.AvatarColors = []string{"#1f6f57", "#2f6f8f", "#6f4d8f", "#8f5a2f", "#4d7a3a", "#8f2f4d"}
	return t
}

func midnightTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "midnight", "Midnight"
	t.Window = "#070d1a"
	t.Panel = "#0d1628"
	t.PanelAlt = "#121d33"
	t.Border = "#1e2e4a"
	t.Text = "#eaf1ff"
	t.Muted = "#93a4c4"
	t.Faint = "#627392"
	t.Accent = "#3b82f6"
	t.Accent2 = "#2563eb"
	t.BubbleIn = "#16243d"
	t.BubbleInText = "#eaf1ff"
	t.BubbleOutFrom = "#3b82f6"
	t.BubbleOutTo = "#1d4ed8"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#8fa3c4"
	t.MetaOut = "#e2edff"
	t.Link = "#93c5fd"
	t.Online = "#34d399"
	t.UnreadBG = "#3b82f6"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#14203a"
	t.ChipActive = "#3b82f6"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#0f1a2d"
	t.InputBorder = "#223353"
	t.SendBG = "#3b82f6"
	t.Danger = "#fb7185"
	t.DateChipBG = "#1a2a47"
	t.DateChipText = "#aec3e6"
	t.SelectionFrom = "#1e3a68"
	t.SelectionTo = "#13274a"
	t.WallpaperFrom = "#101d36"
	t.WallpaperTo = "#070d1a"
	t.WallpaperOverlay = "#070d1a"
	t.AvatarColors = []string{"#3b82f6", "#06b6d4", "#8b5cf6", "#f59e0b", "#ec4899", "#10b981"}
	return t
}

func sakuraTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "sakura", "Sakura"
	t.Window = "#140a12"
	t.Panel = "#1d0f1a"
	t.PanelAlt = "#261525"
	t.Border = "#3d2038"
	t.Text = "#fdeef8"
	t.Muted = "#c9a3bc"
	t.Faint = "#8e6a81"
	t.Accent = "#ec4899"
	t.Accent2 = "#db2777"
	t.BubbleIn = "#2a1627"
	t.BubbleInText = "#fdeef8"
	t.BubbleOutFrom = "#ec4899"
	t.BubbleOutTo = "#be185d"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#c4a0b8"
	t.MetaOut = "#ffe4f3"
	t.Link = "#f9a8d4"
	t.Online = "#4ade80"
	t.UnreadBG = "#ec4899"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#261525"
	t.ChipActive = "#ec4899"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#221220"
	t.InputBorder = "#3d2038"
	t.SendBG = "#ec4899"
	t.Danger = "#fb7185"
	t.DateChipBG = "#341a30"
	t.DateChipText = "#e3b9d3"
	t.SelectionFrom = "#4a1f42"
	t.SelectionTo = "#33162e"
	t.WallpaperFrom = "#2a1226"
	t.WallpaperTo = "#140a12"
	t.WallpaperOverlay = "#140a12"
	t.AvatarColors = []string{"#ec4899", "#a855f7", "#f97316", "#14b8a6", "#eab308", "#ef4444"}
	return t
}

func daylightTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "daylight", "Daylight", true
	t.Window = "#f1eef7"
	t.Panel = "#ffffff"
	t.PanelAlt = "#f7f5fb"
	t.Border = "#e2dcea"
	t.Text = "#241d33"
	t.Muted = "#6f6883"
	t.Faint = "#9a93ac"
	t.Accent = "#7c3aed"
	t.Accent2 = "#6d28d9"
	t.BubbleIn = "#ffffff"
	t.BubbleInText = "#241d33"
	t.BubbleOutFrom = "#8b5cf6"
	t.BubbleOutTo = "#6d28d9"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#7b7390"
	t.MetaOut = "#f0e9ff"
	t.Link = "#6d28d9"
	t.Online = "#16a34a"
	t.UnreadBG = "#7c3aed"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#eeeaf6"
	t.ChipActive = "#7c3aed"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#f7f5fb"
	t.InputBorder = "#dcd6e8"
	t.SendBG = "#7c3aed"
	t.Danger = "#dc2626"
	t.DateChipBG = "#ece7f6"
	t.DateChipText = "#6f6883"
	t.SelectionFrom = "#ede7fb"
	t.SelectionTo = "#e2d8fa"
	t.WallpaperFrom = "#ede9f7"
	t.WallpaperTo = "#f7f5fb"
	t.WallpaperOverlay = "#ffffff"
	t.AvatarColors = []string{"#7c3aed", "#2563eb", "#db2777", "#0d9488", "#d97706", "#dc2626"}
	return t
}

func nordTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "nord", "Nord"
	t.Window = "#242933"
	t.Panel = "#2e3440"
	t.PanelAlt = "#3b4252"
	t.Border = "#434c5e"
	t.Text = "#eceff4"
	t.Muted = "#aab4c8"
	t.Faint = "#7b869c"
	t.Accent = "#5e81ac"
	t.Accent2 = "#4c6f94"
	t.BubbleIn = "#3b4252"
	t.BubbleInText = "#eceff4"
	t.BubbleOutFrom = "#5e81ac"
	t.BubbleOutTo = "#4a6b94"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#a3aec3"
	t.MetaOut = "#e5ecf7"
	t.Link = "#88c0d0"
	t.Online = "#a3be8c"
	t.UnreadBG = "#5e81ac"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#3b4252"
	t.ChipActive = "#5e81ac"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#343b49"
	t.InputBorder = "#4c566a"
	t.SendBG = "#5e81ac"
	t.Danger = "#bf616a"
	t.DateChipBG = "#3b4252"
	t.DateChipText = "#c8d1e0"
	t.SelectionFrom = "#3f5370"
	t.SelectionTo = "#33435c"
	t.WallpaperFrom = "#303b4d"
	t.WallpaperTo = "#242933"
	t.WallpaperOverlay = "#242933"
	t.AvatarColors = []string{"#5e81ac", "#a3be8c", "#b48ead", "#ebcb8b", "#d08770", "#88c0d0"}
	return t
}

func draculaTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "dracula", "Dracula"
	t.Window = "#191a21"
	t.Panel = "#21222c"
	t.PanelAlt = "#282a36"
	t.Border = "#3a3d4d"
	t.Text = "#f8f8f2"
	t.Muted = "#a8aec7"
	t.Faint = "#6f7ba6"
	t.Accent = "#8b5cf6"
	t.Accent2 = "#7647e0"
	t.BubbleIn = "#2b2d3a"
	t.BubbleInText = "#f8f8f2"
	t.BubbleOutFrom = "#8b5cf6"
	t.BubbleOutTo = "#6d3fd1"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#a9b0c9"
	t.MetaOut = "#efe7ff"
	t.Link = "#8be9fd"
	t.Online = "#50fa7b"
	t.UnreadBG = "#8b5cf6"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#2b2d3a"
	t.ChipActive = "#8b5cf6"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#282a36"
	t.InputBorder = "#44475a"
	t.SendBG = "#8b5cf6"
	t.Danger = "#ff5555"
	t.DateChipBG = "#343746"
	t.DateChipText = "#c9cbe0"
	t.SelectionFrom = "#443a6b"
	t.SelectionTo = "#332b52"
	t.WallpaperFrom = "#2a2140"
	t.WallpaperTo = "#191a21"
	t.WallpaperOverlay = "#191a21"
	t.AvatarColors = []string{"#8b5cf6", "#50fa7b", "#8be9fd", "#ffb86c", "#ff79c6", "#ff5555"}
	return t
}

func gruvboxTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "gruvbox", "Gruvbox"
	t.Window = "#1d2021"
	t.Panel = "#282828"
	t.PanelAlt = "#32302f"
	t.Border = "#3c3836"
	t.Text = "#ebdbb2"
	t.Muted = "#bdae93"
	t.Faint = "#928374"
	t.Accent = "#c9540c"
	t.Accent2 = "#b34700"
	t.BubbleIn = "#32302f"
	t.BubbleInText = "#ebdbb2"
	t.BubbleOutFrom = "#d65d0e"
	t.BubbleOutTo = "#b34700"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#a89984"
	t.MetaOut = "#ffedcc"
	t.Link = "#83a598"
	t.Online = "#b8bb26"
	t.UnreadBG = "#c9540c"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#32302f"
	t.ChipActive = "#c9540c"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#282828"
	t.InputBorder = "#504945"
	t.SendBG = "#c9540c"
	t.Danger = "#fb4934"
	t.DateChipBG = "#3c3836"
	t.DateChipText = "#d5c4a1"
	t.SelectionFrom = "#4a3a2a"
	t.SelectionTo = "#3a2e22"
	t.WallpaperFrom = "#3a2a20"
	t.WallpaperTo = "#1d2021"
	t.WallpaperOverlay = "#1d2021"
	t.AvatarColors = []string{"#d65d0e", "#b8bb26", "#83a598", "#d79921", "#fb4934", "#b16286"}
	return t
}

func oceanTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "ocean", "Oceano"
	t.Window = "#041318"
	t.Panel = "#07222b"
	t.PanelAlt = "#0a2c37"
	t.Border = "#14404e"
	t.Text = "#e6fbff"
	t.Muted = "#8dc0cc"
	t.Faint = "#5c8c99"
	t.Accent = "#0891b2"
	t.Accent2 = "#0e7490"
	t.BubbleIn = "#0b2f3a"
	t.BubbleInText = "#e6fbff"
	t.BubbleOutFrom = "#0891b2"
	t.BubbleOutTo = "#0e7490"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#82b6c2"
	t.MetaOut = "#d9f6ff"
	t.Link = "#67e8f9"
	t.Online = "#34d399"
	t.UnreadBG = "#0891b2"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#0b2f3a"
	t.ChipActive = "#0891b2"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#082731"
	t.InputBorder = "#17444f"
	t.SendBG = "#0891b2"
	t.Danger = "#fb7185"
	t.DateChipBG = "#123d49"
	t.DateChipText = "#a9d6e0"
	t.SelectionFrom = "#10505f"
	t.SelectionTo = "#0b3a47"
	t.WallpaperFrom = "#0b3543"
	t.WallpaperTo = "#041318"
	t.WallpaperOverlay = "#041318"
	t.AvatarColors = []string{"#06b6d4", "#14b8a6", "#3b82f6", "#f59e0b", "#ec4899", "#84cc16"}
	return t
}

func graphiteTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "graphite", "Grafite"
	t.Window = "#0e0e10"
	t.Panel = "#161618"
	t.PanelAlt = "#1d1d21"
	t.Border = "#2b2b31"
	t.Text = "#f4f4f5"
	t.Muted = "#a1a1aa"
	t.Faint = "#71717a"
	t.Accent = "#71717a"
	t.Accent2 = "#52525b"
	t.BubbleIn = "#222227"
	t.BubbleInText = "#f4f4f5"
	t.BubbleOutFrom = "#52525b"
	t.BubbleOutTo = "#3f3f46"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#9a9aa3"
	t.MetaOut = "#e4e4e7"
	t.Link = "#d4d4d8"
	t.Online = "#22c55e"
	t.UnreadBG = "#e4e4e7"
	t.UnreadText = "#111113"
	t.ChipBG = "#222227"
	t.ChipActive = "#e4e4e7"
	t.ChipActiveText = "#111113"
	t.InputBG = "#1a1a1e"
	t.InputBorder = "#32323a"
	t.SendBG = "#52525b"
	t.Danger = "#f87171"
	t.DateChipBG = "#26262c"
	t.DateChipText = "#b4b4bd"
	t.SelectionFrom = "#34343c"
	t.SelectionTo = "#26262c"
	t.WallpaperFrom = "#1c1c20"
	t.WallpaperTo = "#0e0e10"
	t.WallpaperOverlay = "#0e0e10"
	t.AvatarColors = []string{"#71717a", "#52525b", "#8b8b95", "#3f3f46", "#64748b", "#27272a"}
	return t
}

func wineTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "wine", "Vinho"
	t.Window = "#150a0d"
	t.Panel = "#1e0d12"
	t.PanelAlt = "#2a1219"
	t.Border = "#451e28"
	t.Text = "#fbeef0"
	t.Muted = "#c69aa4"
	t.Faint = "#8f6b74"
	t.Accent = "#be123c"
	t.Accent2 = "#9f1239"
	t.BubbleIn = "#2a1219"
	t.BubbleInText = "#fbeef0"
	t.BubbleOutFrom = "#be123c"
	t.BubbleOutTo = "#881337"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#c0919c"
	t.MetaOut = "#ffe1e8"
	t.Link = "#fda4af"
	t.Online = "#4ade80"
	t.UnreadBG = "#be123c"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#2a1219"
	t.ChipActive = "#be123c"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#241016"
	t.InputBorder = "#481f2b"
	t.SendBG = "#be123c"
	t.Danger = "#fb7185"
	t.DateChipBG = "#371824"
	t.DateChipText = "#dcb3c0"
	t.SelectionFrom = "#4d1a28"
	t.SelectionTo = "#36121d"
	t.WallpaperFrom = "#3a121d"
	t.WallpaperTo = "#150a0d"
	t.WallpaperOverlay = "#150a0d"
	t.AvatarColors = []string{"#be123c", "#a855f7", "#f59e0b", "#14b8a6", "#ef4444", "#9f1239"}
	return t
}

func roseTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "rose", "Rosé", true
	t.Window = "#fbeef4"
	t.Panel = "#ffffff"
	t.PanelAlt = "#fdf4f8"
	t.Border = "#f2d9e5"
	t.Text = "#3b1f2b"
	t.Muted = "#8a6678"
	t.Faint = "#b393a2"
	t.Accent = "#db2777"
	t.Accent2 = "#be185d"
	t.BubbleIn = "#ffffff"
	t.BubbleInText = "#3b1f2b"
	t.BubbleOutFrom = "#db2777"
	t.BubbleOutTo = "#be185d"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#8a6678"
	t.MetaOut = "#ffe4f2"
	t.Link = "#be185d"
	t.Online = "#16a34a"
	t.UnreadBG = "#db2777"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#f8e3ee"
	t.ChipActive = "#db2777"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#fdf4f8"
	t.InputBorder = "#f0d3e1"
	t.SendBG = "#db2777"
	t.Danger = "#dc2626"
	t.DateChipBG = "#f8e3ee"
	t.DateChipText = "#8a6678"
	t.SelectionFrom = "#fbe0ee"
	t.SelectionTo = "#f7d3e6"
	t.WallpaperFrom = "#fce7f1"
	t.WallpaperTo = "#fdf4f8"
	t.WallpaperOverlay = "#ffffff"
	t.AvatarColors = []string{"#db2777", "#a855f7", "#f97316", "#0d9488", "#eab308", "#ef4444"}
	return t
}

func latteTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "latte", "Latte", true
	t.Window = "#e6e9ef"
	t.Panel = "#eff1f5"
	t.PanelAlt = "#f7f8fb"
	t.Border = "#dce0e8"
	t.Text = "#4c4f69"
	t.Muted = "#6c6f85"
	t.Faint = "#9ca0b0"
	t.Accent = "#1e66f5"
	t.Accent2 = "#1554d1"
	t.BubbleIn = "#ffffff"
	t.BubbleInText = "#4c4f69"
	t.BubbleOutFrom = "#1e66f5"
	t.BubbleOutTo = "#0d4bc4"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#6c6f85"
	t.MetaOut = "#e8efff"
	t.Link = "#1e66f5"
	t.Online = "#40a02b"
	t.UnreadBG = "#1e66f5"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#e2e5ee"
	t.ChipActive = "#1e66f5"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#ffffff"
	t.InputBorder = "#dce0e8"
	t.SendBG = "#1e66f5"
	t.Danger = "#d20f39"
	t.DateChipBG = "#e2e5ee"
	t.DateChipText = "#6c6f85"
	t.SelectionFrom = "#dbe6fd"
	t.SelectionTo = "#cfdcfb"
	t.WallpaperFrom = "#e8ebf2"
	t.WallpaperTo = "#f7f8fb"
	t.WallpaperOverlay = "#eff1f5"
	t.AvatarColors = []string{"#1e66f5", "#8839ef", "#ea76cb", "#179299", "#df8e1d", "#d20f39"}
	return t
}

func solarTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "solar", "Solar"
	t.Window = "#00212b"
	t.Panel = "#002b36"
	t.PanelAlt = "#073642"
	t.Border = "#1d5666"
	t.Text = "#eee8d5"
	t.Muted = "#93a1a1"
	t.Faint = "#657b83"
	t.Accent = "#268bd2"
	t.Accent2 = "#1a6fa8"
	t.BubbleIn = "#073642"
	t.BubbleInText = "#eee8d5"
	t.BubbleOutFrom = "#268bd2"
	t.BubbleOutTo = "#1a6fa8"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#93a1a1"
	t.MetaOut = "#e2f4ff"
	t.Link = "#2aa198"
	t.Online = "#859900"
	t.UnreadBG = "#268bd2"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#073642"
	t.ChipActive = "#268bd2"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#073642"
	t.InputBorder = "#1d5666"
	t.SendBG = "#268bd2"
	t.Danger = "#dc322f"
	t.DateChipBG = "#0b3d4b"
	t.DateChipText = "#a8c3c7"
	t.SelectionFrom = "#14485a"
	t.SelectionTo = "#0d3747"
	t.WallpaperFrom = "#073b4a"
	t.WallpaperTo = "#00212b"
	t.WallpaperOverlay = "#00212b"
	t.AvatarColors = []string{"#268bd2", "#2aa198", "#859900", "#b58900", "#d33682", "#cb4b16"}
	return t
}

func amberTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "amber", "Âmbar"
	t.Window = "#1a1206"
	t.Panel = "#241a0b"
	t.PanelAlt = "#302310"
	t.Border = "#4a3719"
	t.Text = "#fff4dd"
	t.Muted = "#c9b083"
	t.Faint = "#8f7b52"
	t.Accent = "#b45309"
	t.Accent2 = "#92400e"
	t.BubbleIn = "#302310"
	t.BubbleInText = "#fff4dd"
	t.BubbleOutFrom = "#c2740a"
	t.BubbleOutTo = "#92400e"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#c9b083"
	t.MetaOut = "#ffeccc"
	t.Link = "#fbbf24"
	t.Online = "#84cc16"
	t.UnreadBG = "#d97706"
	t.UnreadText = "#1a1206"
	t.ChipBG = "#302310"
	t.ChipActive = "#d97706"
	t.ChipActiveText = "#1a1206"
	t.InputBG = "#2b1f0d"
	t.InputBorder = "#4a3719"
	t.SendBG = "#b45309"
	t.Danger = "#f87171"
	t.DateChipBG = "#3a2b14"
	t.DateChipText = "#d8c29a"
	t.SelectionFrom = "#4d3a1a"
	t.SelectionTo = "#3a2b14"
	t.WallpaperFrom = "#3b2a12"
	t.WallpaperTo = "#1a1206"
	t.WallpaperOverlay = "#1a1206"
	t.AvatarColors = []string{"#d97706", "#b45309", "#f59e0b", "#84cc16", "#f97316", "#ef4444"}
	return t
}

func forestTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "forest", "Floresta"
	t.Window = "#07120c"
	t.Panel = "#0c1c13"
	t.PanelAlt = "#11271b"
	t.Border = "#1e3d2b"
	t.Text = "#e8f5ea"
	t.Muted = "#93b8a1"
	t.Faint = "#648c75"
	t.Accent = "#2f855a"
	t.Accent2 = "#276749"
	t.BubbleIn = "#14301f"
	t.BubbleInText = "#e8f5ea"
	t.BubbleOutFrom = "#2f855a"
	t.BubbleOutTo = "#226b47"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#93b8a1"
	t.MetaOut = "#d9f5e3"
	t.Link = "#68d391"
	t.Online = "#38a169"
	t.UnreadBG = "#2f855a"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#14301f"
	t.ChipActive = "#2f855a"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#0f2318"
	t.InputBorder = "#265039"
	t.SendBG = "#2f855a"
	t.Danger = "#fc8181"
	t.DateChipBG = "#1a3a27"
	t.DateChipText = "#b7d8c2"
	t.SelectionFrom = "#1e4a32"
	t.SelectionTo = "#153725"
	t.WallpaperFrom = "#123a25"
	t.WallpaperTo = "#07120c"
	t.WallpaperOverlay = "#07120c"
	t.AvatarColors = []string{"#2f855a", "#38a169", "#68d391", "#a3e635", "#0d9488", "#ca8a04"}
	return t
}

func neonTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "neon", "Neon"
	t.Window = "#08040f"
	t.Panel = "#0f0817"
	t.PanelAlt = "#160d22"
	t.Border = "#2c1743"
	t.Text = "#f6ecff"
	t.Muted = "#b49ad6"
	t.Faint = "#7d639e"
	t.Accent = "#c026d3"
	t.Accent2 = "#a21caf"
	t.BubbleIn = "#1c0f2e"
	t.BubbleInText = "#f6ecff"
	t.BubbleOutFrom = "#c026d3"
	t.BubbleOutTo = "#7e22ce"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#b49ad6"
	t.MetaOut = "#fbe8ff"
	t.Link = "#22d3ee"
	t.Online = "#4ade80"
	t.UnreadBG = "#22d3ee"
	t.UnreadText = "#08040f"
	t.ChipBG = "#1c0f2e"
	t.ChipActive = "#c026d3"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#150b20"
	t.InputBorder = "#321b4d"
	t.SendBG = "#c026d3"
	t.Danger = "#fb7185"
	t.DateChipBG = "#241234"
	t.DateChipText = "#cbb0e8"
	t.SelectionFrom = "#3a1550"
	t.SelectionTo = "#28103a"
	t.WallpaperFrom = "#2a0a3f"
	t.WallpaperTo = "#08040f"
	t.WallpaperOverlay = "#08040f"
	t.AvatarColors = []string{"#c026d3", "#22d3ee", "#a855f7", "#f472b6", "#4ade80", "#facc15"}
	return t
}

func coffeeTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "coffee", "Café"
	t.Window = "#14100c"
	t.Panel = "#1d1712"
	t.PanelAlt = "#27201a"
	t.Border = "#3b2f24"
	t.Text = "#f3e9dd"
	t.Muted = "#c0ab94"
	t.Faint = "#8c7963"
	t.Accent = "#a16207"
	t.Accent2 = "#854d0e"
	t.BubbleIn = "#2a221b"
	t.BubbleInText = "#f3e9dd"
	t.BubbleOutFrom = "#a16207"
	t.BubbleOutTo = "#854d0e"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#c0ab94"
	t.MetaOut = "#f5e6cf"
	t.Link = "#d6a86a"
	t.Online = "#65a30d"
	t.UnreadBG = "#a16207"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#2a221b"
	t.ChipActive = "#a16207"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#211a14"
	t.InputBorder = "#3b2f24"
	t.SendBG = "#a16207"
	t.Danger = "#f87171"
	t.DateChipBG = "#32281f"
	t.DateChipText = "#d4c0a8"
	t.SelectionFrom = "#423325"
	t.SelectionTo = "#32261a"
	t.WallpaperFrom = "#342619"
	t.WallpaperTo = "#14100c"
	t.WallpaperOverlay = "#14100c"
	t.AvatarColors = []string{"#a16207", "#d97706", "#92400e", "#ca8a04", "#7c2d12", "#a3a3a3"}
	return t
}

func volcanoTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "volcano", "Vulcão"
	t.Window = "#0f0908"
	t.Panel = "#180d0b"
	t.PanelAlt = "#22120f"
	t.Border = "#3d1d17"
	t.Text = "#ffece6"
	t.Muted = "#c99a8d"
	t.Faint = "#96695d"
	t.Accent = "#dc2626"
	t.Accent2 = "#b91c1c"
	t.BubbleIn = "#2a1511"
	t.BubbleInText = "#ffece6"
	t.BubbleOutFrom = "#dc2626"
	t.BubbleOutTo = "#991b1b"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#c99a8d"
	t.MetaOut = "#ffdcd2"
	t.Link = "#fb923c"
	t.Online = "#84cc16"
	t.UnreadBG = "#dc2626"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#2a1511"
	t.ChipActive = "#dc2626"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#21100d"
	t.InputBorder = "#431f18"
	t.SendBG = "#dc2626"
	t.Danger = "#fb7185"
	t.DateChipBG = "#36201b"
	t.DateChipText = "#e0b8ae"
	t.SelectionFrom = "#4a201a"
	t.SelectionTo = "#35130f"
	t.WallpaperFrom = "#3d130c"
	t.WallpaperTo = "#0f0908"
	t.WallpaperOverlay = "#0f0908"
	t.AvatarColors = []string{"#dc2626", "#f97316", "#f59e0b", "#e11d48", "#be123c", "#9a3412"}
	return t
}

func mintTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "mint", "Menta", true
	t.Window = "#e9f7ef"
	t.Panel = "#ffffff"
	t.PanelAlt = "#f5fbf7"
	t.Border = "#d7ecdf"
	t.Text = "#143625"
	t.Muted = "#5d7d6b"
	t.Faint = "#8aa895"
	t.Accent = "#047857"
	t.Accent2 = "#065f46"
	t.BubbleIn = "#ffffff"
	t.BubbleInText = "#143625"
	t.BubbleOutFrom = "#047857"
	t.BubbleOutTo = "#065f46"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#5d7d6b"
	t.MetaOut = "#e6fbf0"
	t.Link = "#047857"
	t.Online = "#16a34a"
	t.UnreadBG = "#047857"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#e3f3ea"
	t.ChipActive = "#047857"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#ffffff"
	t.InputBorder = "#cfe7da"
	t.SendBG = "#047857"
	t.Danger = "#dc2626"
	t.DateChipBG = "#e3f3ea"
	t.DateChipText = "#5d7d6b"
	t.SelectionFrom = "#d7f0e2"
	t.SelectionTo = "#c8e9d8"
	t.WallpaperFrom = "#e6f6ee"
	t.WallpaperTo = "#f5fbf7"
	t.WallpaperOverlay = "#ffffff"
	t.AvatarColors = []string{"#047857", "#0d9488", "#0ea5e9", "#84cc16", "#f59e0b", "#db2777"}
	return t
}

func sandTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "sand", "Areia", true
	t.Window = "#f7f1e6"
	t.Panel = "#fffdf9"
	t.PanelAlt = "#faf5ec"
	t.Border = "#e8ddc9"
	t.Text = "#3a2e1f"
	t.Muted = "#7d6b52"
	t.Faint = "#a5947b"
	t.Accent = "#b45309"
	t.Accent2 = "#92400e"
	t.BubbleIn = "#fffdf9"
	t.BubbleInText = "#3a2e1f"
	t.BubbleOutFrom = "#b45309"
	t.BubbleOutTo = "#92400e"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#7d6b52"
	t.MetaOut = "#ffeeda"
	t.Link = "#b45309"
	t.Online = "#4d7c0f"
	t.UnreadBG = "#b45309"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#f1e8d5"
	t.ChipActive = "#b45309"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#fffdf9"
	t.InputBorder = "#e8ddc9"
	t.SendBG = "#b45309"
	t.Danger = "#dc2626"
	t.DateChipBG = "#f1e8d5"
	t.DateChipText = "#7d6b52"
	t.SelectionFrom = "#f0e3c9"
	t.SelectionTo = "#e9d9ba"
	t.WallpaperFrom = "#f4ecdd"
	t.WallpaperTo = "#faf5ec"
	t.WallpaperOverlay = "#ffffff"
	t.AvatarColors = []string{"#b45309", "#d97706", "#ca8a04", "#0d9488", "#be123c", "#7c2d12"}
	return t
}

func skyTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "sky", "Céu", true
	t.Window = "#eaf4fc"
	t.Panel = "#ffffff"
	t.PanelAlt = "#f5faff"
	t.Border = "#d6e6f3"
	t.Text = "#17324a"
	t.Muted = "#5b7890"
	t.Faint = "#8aa3b8"
	t.Accent = "#0369a1"
	t.Accent2 = "#075985"
	t.BubbleIn = "#ffffff"
	t.BubbleInText = "#17324a"
	t.BubbleOutFrom = "#0369a1"
	t.BubbleOutTo = "#075985"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#5b7890"
	t.MetaOut = "#e4f3ff"
	t.Link = "#0284c7"
	t.Online = "#16a34a"
	t.UnreadBG = "#0369a1"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#e3f0fa"
	t.ChipActive = "#0369a1"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#ffffff"
	t.InputBorder = "#d6e6f3"
	t.SendBG = "#0369a1"
	t.Danger = "#dc2626"
	t.DateChipBG = "#e3f0fa"
	t.DateChipText = "#5b7890"
	t.SelectionFrom = "#d8ecfb"
	t.SelectionTo = "#c9e4f8"
	t.WallpaperFrom = "#e8f4fd"
	t.WallpaperTo = "#f5faff"
	t.WallpaperOverlay = "#ffffff"
	t.AvatarColors = []string{"#0369a1", "#0ea5e9", "#0d9488", "#6366f1", "#f59e0b", "#db2777"}
	return t
}

func lavenderTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "lavender", "Lavanda", true
	t.Window = "#f1edfa"
	t.Panel = "#ffffff"
	t.PanelAlt = "#f8f5fd"
	t.Border = "#e2d9f3"
	t.Text = "#2e2444"
	t.Muted = "#6f6389"
	t.Faint = "#9c90b3"
	t.Accent = "#6d28d9"
	t.Accent2 = "#5b21b6"
	t.BubbleIn = "#ffffff"
	t.BubbleInText = "#2e2444"
	t.BubbleOutFrom = "#6d28d9"
	t.BubbleOutTo = "#5b21b6"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#6f6389"
	t.MetaOut = "#eee7ff"
	t.Link = "#7c3aed"
	t.Online = "#16a34a"
	t.UnreadBG = "#6d28d9"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#ece6f9"
	t.ChipActive = "#6d28d9"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#ffffff"
	t.InputBorder = "#e2d9f3"
	t.SendBG = "#6d28d9"
	t.Danger = "#dc2626"
	t.DateChipBG = "#ece6f9"
	t.DateChipText = "#6f6389"
	t.SelectionFrom = "#e4dcf8"
	t.SelectionTo = "#d8ccf4"
	t.WallpaperFrom = "#eee8fb"
	t.WallpaperTo = "#f8f5fd"
	t.WallpaperOverlay = "#ffffff"
	t.AvatarColors = []string{"#6d28d9", "#8b5cf6", "#db2777", "#0d9488", "#f59e0b", "#2563eb"}
	return t
}

func nightTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "night", "Noite"
	t.Window = "#070a18"
	t.Panel = "#0c1124"
	t.PanelAlt = "#111832"
	t.Border = "#1f2a4d"
	t.Text = "#e9edff"
	t.Muted = "#9aa6cf"
	t.Faint = "#6b7aa8"
	t.Accent = "#4f46e5"
	t.Accent2 = "#4338ca"
	t.BubbleIn = "#161e3d"
	t.BubbleInText = "#e9edff"
	t.BubbleOutFrom = "#4f46e5"
	t.BubbleOutTo = "#3730a3"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#9aa6cf"
	t.MetaOut = "#e4e9ff"
	t.Link = "#a5b4fc"
	t.Online = "#34d399"
	t.UnreadBG = "#4f46e5"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#161e3d"
	t.ChipActive = "#4f46e5"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#10162e"
	t.InputBorder = "#263360"
	t.SendBG = "#4f46e5"
	t.Danger = "#fb7185"
	t.DateChipBG = "#1a2447"
	t.DateChipText = "#aab6dc"
	t.SelectionFrom = "#26336b"
	t.SelectionTo = "#1a2450"
	t.WallpaperFrom = "#151f45"
	t.WallpaperTo = "#070a18"
	t.WallpaperOverlay = "#070a18"
	t.AvatarColors = []string{"#4f46e5", "#6366f1", "#8b5cf6", "#22d3ee", "#f59e0b", "#ec4899"}
	return t
}

func mossTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "moss", "Musgo"
	t.Window = "#0d0f07"
	t.Panel = "#15180c"
	t.PanelAlt = "#1e2211"
	t.Border = "#343a1d"
	t.Text = "#f1f3df"
	t.Muted = "#b8bd91"
	t.Faint = "#878c5e"
	t.Accent = "#4d7c0f"
	t.Accent2 = "#3f6212"
	t.BubbleIn = "#262b15"
	t.BubbleInText = "#f1f3df"
	t.BubbleOutFrom = "#4d7c0f"
	t.BubbleOutTo = "#3f6212"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#b8bd91"
	t.MetaOut = "#f4f7d9"
	t.Link = "#a3e635"
	t.Online = "#84cc16"
	t.UnreadBG = "#4d7c0f"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#262b15"
	t.ChipActive = "#4d7c0f"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#1a1e0f"
	t.InputBorder = "#3b4221"
	t.SendBG = "#4d7c0f"
	t.Danger = "#f87171"
	t.DateChipBG = "#2c3218"
	t.DateChipText = "#cdd3a6"
	t.SelectionFrom = "#3a4320"
	t.SelectionTo = "#2a3117"
	t.WallpaperFrom = "#2a3113"
	t.WallpaperTo = "#0d0f07"
	t.WallpaperOverlay = "#0d0f07"
	t.AvatarColors = []string{"#4d7c0f", "#65a30d", "#a3e635", "#ca8a04", "#0d9488", "#b45309"}
	return t
}

func vaporTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name = "vapor", "Vapor"
	t.Window = "#0b0716"
	t.Panel = "#120b22"
	t.PanelAlt = "#1b1130"
	t.Border = "#33204f"
	t.Text = "#f7ecff"
	t.Muted = "#b79ddb"
	t.Faint = "#826aa8"
	t.Accent = "#db2777"
	t.Accent2 = "#be185d"
	t.BubbleIn = "#22143a"
	t.BubbleInText = "#f7ecff"
	t.BubbleOutFrom = "#db2777"
	t.BubbleOutTo = "#9d174d"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#b79ddb"
	t.MetaOut = "#ffe3f2"
	t.Link = "#22d3ee"
	t.Online = "#4ade80"
	t.UnreadBG = "#22d3ee"
	t.UnreadText = "#0b0716"
	t.ChipBG = "#22143a"
	t.ChipActive = "#db2777"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#1a0f2d"
	t.InputBorder = "#3b245c"
	t.SendBG = "#db2777"
	t.Danger = "#fb7185"
	t.DateChipBG = "#2a1845"
	t.DateChipText = "#d3b8ee"
	t.SelectionFrom = "#442060"
	t.SelectionTo = "#2f1547"
	t.WallpaperFrom = "#2b0f4a"
	t.WallpaperTo = "#0b0716"
	t.WallpaperOverlay = "#0b0716"
	t.AvatarColors = []string{"#db2777", "#22d3ee", "#a855f7", "#f472b6", "#4ade80", "#facc15"}
	return t
}

func iceTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "ice", "Gelo", true
	t.Window = "#e8f6f8"
	t.Panel = "#ffffff"
	t.PanelAlt = "#f4fbfc"
	t.Border = "#d2e9ee"
	t.Text = "#12333a"
	t.Muted = "#557a83"
	t.Faint = "#82a4ad"
	t.Accent = "#0e7490"
	t.Accent2 = "#155e75"
	t.BubbleIn = "#ffffff"
	t.BubbleInText = "#12333a"
	t.BubbleOutFrom = "#0e7490"
	t.BubbleOutTo = "#155e75"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#557a83"
	t.MetaOut = "#e2f7fb"
	t.Link = "#0891b2"
	t.Online = "#16a34a"
	t.UnreadBG = "#0e7490"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#e2f3f6"
	t.ChipActive = "#0e7490"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#ffffff"
	t.InputBorder = "#d2e9ee"
	t.SendBG = "#0e7490"
	t.Danger = "#dc2626"
	t.DateChipBG = "#e2f3f6"
	t.DateChipText = "#557a83"
	t.SelectionFrom = "#d5eff4"
	t.SelectionTo = "#c7e9f0"
	t.WallpaperFrom = "#e4f5f8"
	t.WallpaperTo = "#f4fbfc"
	t.WallpaperOverlay = "#ffffff"
	t.AvatarColors = []string{"#0e7490", "#06b6d4", "#14b8a6", "#6366f1", "#f59e0b", "#db2777"}
	return t
}

func peachTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "peach", "Pêssego", true
	t.Window = "#fdf1ea"
	t.Panel = "#ffffff"
	t.PanelAlt = "#fef8f5"
	t.Border = "#f3dfd2"
	t.Text = "#3d2417"
	t.Muted = "#86604d"
	t.Faint = "#b08f7d"
	t.Accent = "#c2410c"
	t.Accent2 = "#9a3412"
	t.BubbleIn = "#ffffff"
	t.BubbleInText = "#3d2417"
	t.BubbleOutFrom = "#c2410c"
	t.BubbleOutTo = "#9a3412"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#86604d"
	t.MetaOut = "#ffeadf"
	t.Link = "#c2410c"
	t.Online = "#16a34a"
	t.UnreadBG = "#c2410c"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#fbe9df"
	t.ChipActive = "#c2410c"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#ffffff"
	t.InputBorder = "#f3dfd2"
	t.SendBG = "#c2410c"
	t.Danger = "#dc2626"
	t.DateChipBG = "#fbe9df"
	t.DateChipText = "#86604d"
	t.SelectionFrom = "#fae0d0"
	t.SelectionTo = "#f7d4c2"
	t.WallpaperFrom = "#fceee5"
	t.WallpaperTo = "#fef8f5"
	t.WallpaperOverlay = "#ffffff"
	t.AvatarColors = []string{"#c2410c", "#ea580c", "#f59e0b", "#0d9488", "#be123c", "#92400e"}
	return t
}

func paperTheme() Theme {
	t := base(14, 20)
	t.ID, t.Name, t.Light = "paper", "Papel", true
	t.Window = "#f0f1f3"
	t.Panel = "#ffffff"
	t.PanelAlt = "#f8f9fa"
	t.Border = "#e0e2e6"
	t.Text = "#25282d"
	t.Muted = "#6a707a"
	t.Faint = "#98a0aa"
	t.Accent = "#475569"
	t.Accent2 = "#334155"
	t.BubbleIn = "#ffffff"
	t.BubbleInText = "#25282d"
	t.BubbleOutFrom = "#475569"
	t.BubbleOutTo = "#334155"
	t.BubbleOutText = "#ffffff"
	t.MetaIn = "#6a707a"
	t.MetaOut = "#eef2f7"
	t.Link = "#2563eb"
	t.Online = "#16a34a"
	t.UnreadBG = "#475569"
	t.UnreadText = "#ffffff"
	t.ChipBG = "#eceef1"
	t.ChipActive = "#475569"
	t.ChipActiveText = "#ffffff"
	t.InputBG = "#ffffff"
	t.InputBorder = "#e0e2e6"
	t.SendBG = "#475569"
	t.Danger = "#dc2626"
	t.DateChipBG = "#eceef1"
	t.DateChipText = "#6a707a"
	t.SelectionFrom = "#e6e9ee"
	t.SelectionTo = "#dde1e7"
	t.WallpaperFrom = "#eef0f3"
	t.WallpaperTo = "#f8f9fa"
	t.WallpaperOverlay = "#ffffff"
	t.AvatarColors = []string{"#475569", "#64748b", "#6366f1", "#0d9488", "#f59e0b", "#db2777"}
	return t
}

// AvatarColor devolve uma cor consistente da paleta do tema para o seed.
func AvatarColor(t Theme, seed string) string {
	palette := t.AvatarColors
	if len(palette) == 0 {
		return t.Accent
	}
	var sum int
	for _, r := range seed {
		sum += int(r)
	}
	return palette[sum%len(palette)]
}

// RGBA converte #rrggbb para rgba(r,g,b,a).
func RGBA(hex string, alpha float64) string {
	return rgba(hex, alpha)
}

// rgba converte #rrggbb para rgba(r,g,b,a).
func rgba(hex string, alpha float64) string {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return fmt.Sprintf("rgba(0,0,0,%.2f)", alpha)
	}
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b); err != nil {
		return fmt.Sprintf("rgba(0,0,0,%.2f)", alpha)
	}
	return fmt.Sprintf("rgba(%d,%d,%d,%.2f)", r, g, b, alpha)
}

func quoteGlass(t Theme) string {
	if t.Light {
		return "rgba(0,0,0,0.045)"
	}
	return "rgba(255,255,255,0.07)"
}

// AccentText devolve uma cor de texto legível sobre t.Accent.
func (t Theme) AccentText() string {
	var r, g, b int
	if _, err := fmt.Sscanf(strings.TrimPrefix(t.Accent, "#"), "%02x%02x%02x", &r, &g, &b); err != nil {
		return "#ffffff"
	}
	// Luminância relativa aproximada (sRGB).
	lum := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
	if lum > 170 {
		return "#0e1116"
	}
	return "#ffffff"
}

// Warning devolve a cor de aviso (distinta de Danger).
func (t Theme) Warning() string {
	if t.Light {
		return "#d97706"
	}
	return "#f59e0b"
}

// ReadTick devolve a cor do tique duplo lido, com bom contraste em temas claros e escuros.
func (t Theme) ReadTick() string {
	if t.Light {
		return "#0284c7"
	}
	return "#8ed7ff"
}

// QSS gera a folha de estilo completa do tema.
func (t Theme) QSS(checkIcon, chevronDown, chevronRight string) string {
	sideAlpha := 0.88
	headerAlpha := 0.88
	composerAlpha := 0.94
	inputAlpha := 0.92
	chipAlpha := 0.88
	bubbleInGlass := rgba(t.BubbleIn, 0.96)
	hoverGlass := "rgba(255, 255, 255, 0.06)"
	scrollHandle := "rgba(255, 255, 255, 0.14)"
	// Em temas escuros, separação por tom de superfície em vez de bordas claras.
	surfaceBorder := "none"
	cardBorder := "none"
	inputIdleBorder := "1px solid transparent"
	popupBorder := rgba(t.Border, 0.85)
	controlBorder := rgba(t.Border, 0.72)
	divider := rgba(t.Border, 0.55)
	selectionGlass := rgba(t.Accent, 0.18)
	if t.Light {
		sideAlpha = 0.94
		headerAlpha = 0.94
		composerAlpha = 0.98
		inputAlpha = 0.98
		chipAlpha = 0.92
		bubbleInGlass = t.BubbleIn
		hoverGlass = "rgba(15, 23, 42, 0.05)"
		scrollHandle = "rgba(15, 23, 42, 0.16)"
		surfaceBorder = "1px solid rgba(15, 23, 42, 0.08)"
		cardBorder = "1px solid rgba(15, 23, 42, 0.07)"
		inputIdleBorder = "1px solid rgba(15, 23, 42, 0.10)"
		popupBorder = "rgba(15, 23, 42, 0.12)"
		controlBorder = "rgba(15, 23, 42, 0.12)"
		divider = "rgba(15, 23, 42, 0.08)"
		selectionGlass = rgba(t.Accent, 0.12)
	}

	replacer := strings.NewReplacer(
		"$window$", t.Window,
		"$panel$", t.Panel,
		"$panelAlt$", t.PanelAlt,
		"$border$", t.Border,
		"$text$", t.Text,
		"$muted$", t.Muted,
		"$faint$", t.Faint,
		"$accent$", t.Accent,
		"$accent2$", t.Accent2,
		"$accentText$", t.AccentText(),
		"$bubbleIn$", t.BubbleIn,
		"$bubbleInText$", t.BubbleInText,
		"$bubbleInGlass$", bubbleInGlass,
		"$bubbleOutFrom$", rgba(t.BubbleOutFrom, 0.98),
		"$bubbleOutTo$", rgba(t.BubbleOutTo, 0.98),
		"$quoteGlass$", quoteGlass(t),
		"$bubbleOutText$", t.BubbleOutText,
		"$metaIn$", t.MetaIn,
		"$metaOut$", t.MetaOut,
		"$link$", t.Link,
		"$online$", t.Online,
		"$unreadBG$", t.UnreadBG,
		"$unreadText$", t.UnreadText,
		"$chipActive$", t.ChipActive,
		"$chipActiveText$", t.ChipActiveText,
		"$inputBG$", t.InputBG,
		"$inputBorder$", t.InputBorder,
		"$controlBorder$", controlBorder,
		"$surfaceBorder$", surfaceBorder,
		"$cardBorder$", cardBorder,
		"$inputIdleBorder$", inputIdleBorder,
		"$sendBG$", t.SendBG,
		"$danger$", t.Danger,
		"$dateChipBG$", rgba(t.DateChipBG, 0.88),
		"$dateChipText$", t.DateChipText,
		"$sideGlass$", rgba(t.Panel, sideAlpha),
		"$headerGlass$", rgba(t.Panel, headerAlpha),
		"$composerGlass$", rgba(t.Panel, composerAlpha),
		"$inputGlass$", rgba(t.InputBG, inputAlpha),
		"$chipGlass$", rgba(t.ChipBG, chipAlpha),
		"$divider$", divider,
		"$popupBorder$", popupBorder,
		"$borderSoft$", rgba(t.Border, 0.55),
		"$accentSoft$", rgba(t.Accent, 0.48),
		"$accentMid$", rgba(t.Accent, 0.64),
		"$accentFaint$", rgba(t.Accent, 0.18),
		"$selectionGlass$", selectionGlass,
		"$dangerFaint$", rgba(t.Danger, 0.16),
		"$hoverGlass$", hoverGlass,
		"$scrollHandle$", scrollHandle,
		"$checkIcon$", checkIcon,
		"$chevronDown$", chevronDown,
		"$chevronRight$", chevronRight,
		"$radius$", fmt.Sprintf("%d", t.Radius),
		"$panelRadius$", fmt.Sprintf("%d", t.PanelRadius),
		"$font$", t.FontFamily,
		"$fontSize$", fmt.Sprintf("%d", t.FontSize),
	)
	return replacer.Replace(qssTemplate)
}

const qssTemplate = `
QMainWindow {
    background-color: $window$;
}
QStackedWidget {
    background: transparent;
}
QWidget {
    background: transparent;
    color: $text$;
    font-family: $font$;
    font-size: $fontSize$px;
}
QToolTip {
    background-color: $panelAlt$;
    color: $text$;
    border: 1px solid $popupBorder$;
    border-radius: 10px;
    padding: 6px 11px;
    font-size: 12px;
    font-weight: 500;
}
QWidget#windowRoot {
    background: transparent;
}
QLabel {
    background: transparent;
}
QToolButton {
    background: transparent;
    border: none;
    outline: none;
}
QAbstractButton, QPushButton, QCheckBox, QRadioButton, QComboBox, QSlider, QTabBar::tab {
    outline: none;
}
QToolButton::menu-indicator {
    image: none;
    width: 0px;
}
QDialog, QMessageBox {
    background-color: $panel$;
    color: $text$;
}
#title {
    font-size: 26px;
    font-weight: 700;
    color: $text$;
}
#chatTitle {
    color: $text$;
    font-size: 15px;
    font-weight: 700;
}
#sideTitle {
    color: $text$;
    font-size: 19px;
    font-weight: 700;
}
#subtitle {
    font-size: 14px;
    color: $muted$;
}
#hint {
    color: $muted$;
    font-size: 12px;
}
#error {
    color: $danger$;
}
#note {
    color: $faint$;
    font-size: 12px;
}
#code {
    color: $link$;
    font-size: 22px;
    font-weight: 700;
    letter-spacing: 4px;
}
#qr {
    background-color: #ffffff;
    border-radius: 16px;
    padding: 14px;
    color: #334155;
}
#loadingCard {
    background-color: $panel$;
    border: 1px solid $controlBorder$;
    border-radius: $panelRadius$px;
}
#loadingTitle {
    font-size: 26px;
    font-weight: 700;
    color: $text$;
}
#sidePanel {
    background-color: $sideGlass$;
    border: none;
    border-right: 1px solid $divider$;
    border-radius: 0px;
}
#conversation {
    background: transparent;
    border: none;
    border-radius: 0px;
}
#chatHeader {
    background-color: $headerGlass$;
    border: none;
    border-bottom: 1px solid $divider$;
    border-radius: 0px;
}
#composer {
    background-color: $composerGlass$;
    border: $surfaceBorder$;
    border-radius: 24px;
}
#selectionBar {
    background-color: $composerGlass$;
    border: $surfaceBorder$;
    border-radius: 20px;
}
#selectCount {
    color: $text$;
    font-size: 13px;
    font-weight: 700;
    padding-left: 4px;
}
QWidget#bubbleRow {
    background: transparent;
    border-radius: 10px;
}
QWidget#bubbleRowSelected {
    background-color: $selectionGlass$;
    border-radius: 10px;
}
#replyBanner {
    background-color: $composerGlass$;
    border: $surfaceBorder$;
    border-radius: 16px;
    margin: 0px 14px;
}
#replyAccent {
    background-color: $accent$;
    border-radius: 2px;
}
#replyTitle {
    color: $accent$;
    font-size: 12px;
    font-weight: 700;
}
#replyText {
    color: $muted$;
    font-size: 12px;
}
QLineEdit {
    background-color: $inputGlass$;
    border: $inputIdleBorder$;
    border-radius: 12px;
    padding: 8px 13px;
    color: $text$;
    selection-background-color: $accent$;
    selection-color: $accentText$;
}
QLineEdit:hover {
    border-color: $controlBorder$;
}
QLineEdit:focus {
    border-color: $accentSoft$;
    background-color: $inputBG$;
}
QLineEdit:disabled {
    color: $faint$;
    background-color: $panelAlt$;
}
QPlainTextEdit {
    background-color: $inputGlass$;
    border: $inputIdleBorder$;
    border-radius: 12px;
    padding: 8px 11px;
    color: $text$;
    selection-background-color: $accent$;
    selection-color: $accentText$;
}
QPlainTextEdit:hover {
    border-color: $controlBorder$;
}
QPlainTextEdit:focus {
    border-color: $accentSoft$;
    background-color: $inputBG$;
}
QPlainTextEdit#composerInput {
    background: transparent;
    border: none;
    padding: 9px 6px;
    color: $text$;
    selection-background-color: $accent$;
    selection-color: $accentText$;
}
QPlainTextEdit#composerInput:focus {
    border: none;
}
QPushButton {
    background-color: $accent$;
    color: $accentText$;
    border: none;
    border-radius: 12px;
    padding: 9px 18px;
    font-weight: 600;
    outline: none;
}
QPushButton:hover {
    background-color: $accent2$;
}
QPushButton:disabled {
    background-color: $panelAlt$;
    color: $faint$;
}
QPushButton#secondary {
    background-color: $inputGlass$;
    border: 1px solid $controlBorder$;
    color: $text$;
    outline: none;
}
QPushButton#secondary:hover, QPushButton#secondary:focus {
    background-color: $panelAlt$;
    border-color: $accentSoft$;
}
QPushButton#shareAction {
    background-color: $inputGlass$;
    border: none;
    border-radius: 12px;
    text-align: left;
    padding: 8px 14px;
    color: $text$;
    font-weight: 600;
}
QPushButton#shareAction:hover {
    background-color: $hoverGlass$;
}
QPushButton#chip {
    background-color: $chipGlass$;
    color: $muted$;
    border: none;
    border-radius: 14px;
    padding: 4px 11px;
    font-size: 12px;
    font-weight: 500;
}
QPushButton#chip:hover {
    color: $text$;
    background-color: $hoverGlass$;
}
QPushButton#chipActive {
    background-color: $chipActive$;
    color: $chipActiveText$;
    border: none;
    border-radius: 14px;
    padding: 4px 11px;
    font-size: 12px;
    font-weight: 600;
}
QToolButton#iconBtn {
    background-color: transparent;
    border: none;
    border-radius: 10px;
    padding: 5px;
}
QToolButton#iconBtn:hover {
    background-color: $hoverGlass$;
}
QToolButton#composerBtn {
    background-color: transparent;
    border: none;
    border-radius: 18px;
}
QToolButton#composerBtn:hover {
    background-color: $hoverGlass$;
}
QToolButton#composerBtn:disabled {
    background-color: transparent;
}
QToolButton#composerBtnRecording {
    background-color: $danger$;
    border: none;
    border-radius: 18px;
}
QToolButton#composerBtnRecording:hover {
    background-color: $danger$;
}
#toast {
    background-color: $panelAlt$;
    color: $text$;
    border: 1px solid $popupBorder$;
    border-radius: 14px;
    min-height: 28px;
    padding: 5px 16px;
    font-size: 12px;
    font-weight: 600;
}
QToolButton#scrollDownBtn {
    background-color: $panelAlt$;
    border: 1px solid $popupBorder$;
    border-radius: 19px;
}
QToolButton#scrollDownBtn:hover {
    background-color: $accent$;
    border-color: $accent$;
}
QToolButton#sendBtn {
    background-color: $sendBG$;
    border: none;
    border-radius: 20px;
}
QToolButton#sendBtn:hover {
    background-color: $accent2$;
}
QToolButton#sendBtn:disabled {
    background-color: $panelAlt$;
}
#audioTime {
    color: $muted$;
    font-size: 11px;
}
QToolButton#audioSpeed {
    background-color: $hoverGlass$;
    border: none;
    border-radius: 11px;
    color: $text$;
    font-size: 10px;
    font-weight: 700;
}
QToolButton#audioSpeed:hover {
    background-color: $accentFaint$;
}
#bubbleOut QToolButton#audioSpeed {
    background-color: rgba(255, 255, 255, 0.16);
    color: $bubbleOutText$;
    border: none;
}
#bubbleOut QLabel#audioTime {
    color: $metaOut$;
}
QToolButton#audioBtn {
    background-color: $panelAlt$;
    border: none;
    border-radius: 18px;
}
QToolButton#audioBtn:hover {
    background-color: $border$;
}
#bubbleOut QToolButton#audioBtn {
    background-color: rgba(255, 255, 255, 0.22);
    border: none;
    border-radius: 18px;
}
#bubbleOut QToolButton#audioBtn:hover {
    background-color: rgba(255, 255, 255, 0.32);
}
QMenu {
    background-color: $panelAlt$;
    border: 1px solid $popupBorder$;
    border-radius: 14px;
    color: $text$;
    padding: 6px;
}
QMenu::item {
    padding: 8px 18px;
    border-radius: 9px;
    margin: 1px 2px;
    font-weight: 500;
}
QMenu::item:selected {
    background-color: $accent$;
    color: $accentText$;
}
QMenu::item:disabled {
    color: $faint$;
}
QMenu::icon {
    padding-left: 8px;
}
QMenu::right-arrow {
    image: url($chevronRight$);
    width: 12px;
    height: 12px;
    margin-right: 6px;
}
QMenu::separator {
    height: 1px;
    background-color: $divider$;
    margin: 5px 8px;
}
QListWidget {
    background: transparent;
    outline: none;
}
QListWidget::item {
    background: transparent;
    border: none;
}
QListWidget::item:selected {
    background: transparent;
}
QScrollArea {
    background: transparent;
    border: none;
}
QScrollArea > QWidget > QWidget {
    background: transparent;
}
QScrollBar:vertical {
    background: transparent;
    border: none;
    width: 6px;
    margin: 4px 1px;
}
QScrollBar::handle:vertical {
    background: $scrollHandle$;
    border: none;
    border-radius: 3px;
    min-height: 32px;
}
QScrollBar::handle:vertical:hover {
    background: $accentSoft$;
}
QScrollBar::add-line:vertical, QScrollBar::sub-line:vertical {
    height: 0px;
    width: 0px;
    border: none;
    background: none;
}
QScrollBar::add-page:vertical, QScrollBar::sub-page:vertical {
    background: transparent;
    border: none;
}
QScrollBar:horizontal {
    background: transparent;
    border: none;
    height: 6px;
    margin: 1px 4px;
}
QScrollBar::handle:horizontal {
    background: $scrollHandle$;
    border: none;
    border-radius: 3px;
    min-width: 32px;
}
QScrollBar::handle:horizontal:hover {
    background: $accentSoft$;
}
QScrollBar::add-line:horizontal, QScrollBar::sub-line:horizontal {
    height: 0px;
    width: 0px;
    border: none;
    background: none;
}
QScrollBar::add-page:horizontal, QScrollBar::sub-page:horizontal {
    background: transparent;
    border: none;
}
QComboBox {
    background-color: $inputBG$;
    border: 1px solid $controlBorder$;
    border-radius: 12px;
    padding: 7px 13px;
    color: $text$;
    min-height: 22px;
    font-weight: 500;
}
QComboBox:hover {
    border-color: $accentSoft$;
}
QComboBox:focus, QComboBox:on {
    border-color: $accent$;
}
QComboBox::drop-down {
    subcontrol-origin: padding;
    subcontrol-position: top right;
    width: 30px;
    border: none;
    background: transparent;
}
QComboBox::down-arrow {
    image: url($chevronDown$);
    width: 14px;
    height: 14px;
}
QComboBox QAbstractItemView {
    background-color: $panelAlt$;
    color: $text$;
    selection-background-color: $accent$;
    selection-color: $accentText$;
    border: 1px solid $popupBorder$;
    border-radius: 12px;
    padding: 4px;
    outline: none;
}
QComboBox QAbstractItemView::item {
    min-height: 28px;
    padding: 6px 10px;
    border-radius: 8px;
}
QCheckBox {
    color: $text$;
    spacing: 10px;
    font-weight: 500;
}
QCheckBox::indicator {
    width: 18px;
    height: 18px;
    border-radius: 6px;
    border: 1.5px solid $controlBorder$;
    background-color: $inputBG$;
}
QCheckBox::indicator:hover {
    border-color: $accent$;
}
QCheckBox::indicator:checked {
    background-color: $accent$;
    border-color: $accent$;
    image: url($checkIcon$);
}
QWidget#chatRow {
    background: transparent;
    border: none;
    border-radius: 12px;
    margin: 2px 2px;
}
QWidget#chatRow:hover {
    background-color: $hoverGlass$;
}
QWidget#chatRowSelected {
    background-color: $selectionGlass$;
    border: none;
    border-radius: 12px;
    margin: 2px 2px;
}
#chatName {
    font-weight: 600;
    font-size: 14px;
    color: $text$;
}
#chatPreview {
    color: $muted$;
    font-size: 12px;
}
#chatPreviewActive {
    color: $accent$;
    font-size: 12px;
    font-weight: 600;
}
#chatSender {
    color: $muted$;
    font-size: 12px;
    font-weight: 600;
}
#chatTime {
    color: $faint$;
    font-size: 11px;
}
#unreadBadge {
    background-color: $unreadBG$;
    color: $unreadText$;
    border-radius: 10px;
    font-size: 11px;
    font-weight: 700;
    padding: 0px 6px;
}
#mediaImage {
    background: transparent;
    border: none;
    border-radius: 12px;
}
#bubbleIn {
    background-color: $bubbleInGlass$;
    border: $surfaceBorder$;
    border-top-left-radius: 16px;
    border-top-right-radius: 16px;
    border-bottom-right-radius: 16px;
    border-bottom-left-radius: 5px;
}
#bubbleOut {
    background: qlineargradient(x1:0,y1:0,x2:1,y2:1,stop:0 $bubbleOutFrom$,stop:1 $bubbleOutTo$);
    border: none;
    border-top-left-radius: 16px;
    border-top-right-radius: 16px;
    border-bottom-left-radius: 16px;
    border-bottom-right-radius: 5px;
}
#bubbleSticker {
    background: transparent;
    border: none;
}
#bubbleSticker QLabel {
    background: transparent;
    border: none;
}
#bubbleIn QLabel {
    color: $bubbleInText$;
}
#bubbleOut QLabel {
    color: $bubbleOutText$;
}
#bubbleIn QLabel#revokedText {
    color: $muted$;
    font-style: italic;
}
#bubbleOut QLabel#revokedText {
    color: $metaOut$;
    font-style: italic;
}
#bubbleMeta, #bubbleIn QLabel#bubbleMeta {
    color: $metaIn$;
    font-size: 11px;
}
#bubbleOut QLabel#bubbleMeta {
    color: $metaOut$;
    font-size: 11px;
}
#forwardedLabel, #bubbleIn QLabel#forwardedLabel {
    color: $metaIn$;
    font-size: 11px;
    font-style: italic;
}
#bubbleOut QLabel#forwardedLabel {
    color: $metaOut$;
    font-size: 11px;
    font-style: italic;
}
#bubbleSender, #bubbleIn QLabel#bubbleSender, #bubbleOut QLabel#bubbleSender {
    color: $link$;
    font-size: 12px;
    font-weight: 700;
}
#quoteSender, #bubbleIn QLabel#quoteSender {
    color: $link$;
    font-size: 11px;
    font-weight: 700;
}
#bubbleOut QLabel#quoteSender {
    color: $bubbleOutText$;
    font-size: 11px;
    font-weight: 700;
}
#pollCard, #linkCard, #docCard, #contactCard {
    background-color: $quoteGlass$;
    border: $cardBorder$;
    border-radius: 12px;
}
#docCard:hover {
    background-color: $hoverGlass$;
}
#bubbleOut QFrame#pollCard, #bubbleOut QFrame#linkCard, #bubbleOut QFrame#docCard, #bubbleOut QFrame#contactCard {
    background-color: rgba(0, 0, 0, 0.16);
    border: none;
    border-radius: 12px;
}
#bubbleOut QFrame#docCard:hover {
    background-color: rgba(0, 0, 0, 0.24);
}
#contactName {
    color: $bubbleInText$;
    font-size: 14px;
    font-weight: 600;
}
#bubbleOut QLabel#contactName {
    color: $bubbleOutText$;
}
#contactPhone {
    color: $metaIn$;
    font-size: 12px;
}
#bubbleOut QLabel#contactPhone {
    color: $metaOut$;
}
#contactSection {
    color: $metaIn$;
    font-size: 11px;
    font-weight: 700;
}
#bubbleOut QLabel#contactSection {
    color: $metaOut$;
}
#contactDivider {
    background-color: $divider$;
    border: none;
    min-height: 1px;
    max-height: 1px;
}
#bubbleOut QFrame#contactDivider {
    background-color: rgba(255, 255, 255, 0.16);
}
#contactVDivider {
    background-color: $divider$;
    border: none;
    min-width: 1px;
    max-width: 1px;
}
#bubbleOut QFrame#contactVDivider {
    background-color: rgba(255, 255, 255, 0.16);
}
QPushButton#contactActionPrimary {
    background: transparent;
    color: $link$;
    border: none;
    border-radius: 8px;
    padding: 6px 10px;
    font-size: 12px;
    font-weight: 700;
}
QPushButton#contactActionPrimary:hover {
    background-color: $hoverGlass$;
}
#bubbleOut QPushButton#contactActionPrimary {
    background: transparent;
    color: $bubbleOutText$;
}
#bubbleOut QPushButton#contactActionPrimary:hover {
    background-color: rgba(255, 255, 255, 0.16);
}
QPushButton#contactActionBtn {
    background: transparent;
    color: $muted$;
    border: none;
    border-radius: 8px;
    padding: 6px 10px;
    font-size: 12px;
    font-weight: 600;
}
QPushButton#contactActionBtn:hover {
    background-color: $hoverGlass$;
    color: $text$;
}
#bubbleOut QPushButton#contactActionBtn {
    background: transparent;
    color: $metaOut$;
}
#bubbleOut QPushButton#contactActionBtn:hover {
    background-color: rgba(255, 255, 255, 0.16);
    color: $bubbleOutText$;
}
#docTitle {
    color: $bubbleInText$;
    font-size: 13px;
    font-weight: 600;
}
#bubbleOut QLabel#docTitle {
    color: $bubbleOutText$;
}
#docMeta {
    color: $metaIn$;
    font-size: 11px;
}
#bubbleOut QLabel#docMeta {
    color: $metaOut$;
}
QToolButton#docActionBtn {
    background-color: $hoverGlass$;
    border: none;
    border-radius: 17px;
}
QToolButton#docActionBtn:hover {
    background-color: $accentFaint$;
}
#bubbleOut QToolButton#docActionBtn {
    background-color: rgba(255, 255, 255, 0.18);
    border: none;
    border-radius: 17px;
}
#bubbleOut QToolButton#docActionBtn:hover {
    background-color: rgba(255, 255, 255, 0.30);
}
#pdfToolbar {
    background-color: $panelAlt$;
    border: none;
    border-radius: 12px;
}
#pollTitle {
    color: $bubbleInText$;
    font-size: 13px;
    font-weight: 700;
}
#bubbleOut QLabel#pollTitle {
    color: $bubbleOutText$;
}
#pollMeta {
    color: $metaIn$;
    font-size: 11px;
}
#bubbleOut QLabel#pollMeta {
    color: $metaOut$;
}
QPushButton#pollOption {
    background-color: $inputGlass$;
    color: $text$;
    border: none;
    border-radius: 9px;
    padding: 7px 12px;
    text-align: left;
    font-weight: 500;
    font-size: 12px;
}
QPushButton#pollOption:hover {
    background-color: $hoverGlass$;
}
#bubbleOut QPushButton#pollOption {
    background-color: rgba(255, 255, 255, 0.16);
    color: $bubbleOutText$;
    border: none;
}
#bubbleOut QPushButton#pollOption:hover {
    background-color: rgba(255, 255, 255, 0.26);
}
#linkTitle {
    color: $bubbleInText$;
    font-size: 13px;
    font-weight: 600;
}
#bubbleOut QLabel#linkTitle {
    color: $bubbleOutText$;
}
#linkDesc {
    color: $muted$;
    font-size: 12px;
}
#bubbleOut QLabel#linkDesc {
    color: $metaOut$;
}
#linkHost {
    color: $link$;
    font-size: 11px;
    font-weight: 600;
}
#bubbleOut QLabel#linkHost {
    color: $bubbleOutText$;
}
#quoteBlock, #bubbleIn QFrame#quoteBlock {
    background-color: $quoteGlass$;
    border: none;
    border-left: 3px solid $accent$;
    border-radius: 10px;
}
#bubbleOut QFrame#quoteBlock {
    background-color: rgba(0, 0, 0, 0.18);
    border: none;
    border-left: 3px solid rgba(255, 255, 255, 0.80);
    border-radius: 10px;
}
#reactionPill, #bubbleIn QLabel#reactionPill, #bubbleOut QLabel#reactionPill, #bubbleSticker QLabel#reactionPill {
    background-color: $panelAlt$;
    border: $cardBorder$;
    border-radius: 14px;
    min-height: 28px;
    padding: 2px 11px;
    font-size: 18px;
    color: $text$;
}
#typingBubble {
    background-color: $bubbleInGlass$;
    border: $surfaceBorder$;
    border-top-left-radius: 15px;
    border-top-right-radius: 15px;
    border-bottom-right-radius: 15px;
    border-bottom-left-radius: 5px;
}
#unreadDivider {
    background-color: $accentFaint$;
    color: $accent$;
    border: none;
    border-radius: 11px;
    min-height: 22px;
    padding: 3px 14px;
    font-size: 11px;
    font-weight: 700;
}
#dateChip {
    background-color: $dateChipBG$;
    color: $dateChipText$;
    border: none;
    border-radius: 11px;
    min-height: 22px;
    padding: 3px 14px;
    font-size: 11px;
    font-weight: 600;
}
#systemChip {
    background-color: $dateChipBG$;
    color: $dateChipText$;
    border: none;
    border-radius: 10px;
    min-height: 22px;
    padding: 4px 14px;
    font-size: 12px;
    font-weight: 500;
}
#sideEmpty {
    color: $faint$;
    font-size: 12px;
    padding: 24px 10px;
}
#emptyState {
    color: $faint$;
    font-size: 13px;
}
#emptyTitle {
    color: $text$;
    font-size: 20px;
    font-weight: 700;
}
QSlider::groove:horizontal {
    height: 6px;
    background: $inputBG$;
    border: none;
    border-radius: 3px;
}
QSlider::handle:horizontal {
    width: 18px;
    height: 18px;
    margin: -7px 0;
    border-radius: 9px;
    background: $accent$;
    border: 2px solid #ffffff;
}
QSlider::handle:horizontal:hover {
    background: $accent2$;
}
QSlider::sub-page:horizontal {
    background: $accent$;
    border-radius: 3px;
}
#themeCard {
    background-color: $panelAlt$;
    border: 1.5px solid transparent;
    border-radius: 12px;
    color: $text$;
    padding: 10px 12px;
    text-align: left;
}
#themeCard:hover {
    border-color: $accentSoft$;
}
#themeCardActive {
    background-color: $chipActive$;
    border: 1.5px solid $accent$;
    border-radius: 12px;
    color: $chipActiveText$;
    padding: 10px 12px;
    text-align: left;
    font-weight: 600;
}
QToolButton#trayCard {
    background-color: $panelAlt$;
    border: 1.5px solid transparent;
    border-radius: 12px;
    color: $text$;
    padding: 6px;
    font-size: 11px;
    font-weight: 500;
}
QToolButton#trayCard:hover {
    border-color: $accentSoft$;
}
QToolButton#trayCardActive {
    background-color: $accentFaint$;
    border: 1.5px solid $accent$;
    border-radius: 12px;
    color: $text$;
    padding: 6px;
    font-size: 11px;
    font-weight: 600;
}
#wallpaperPreview {
    background-color: $panelAlt$;
    border: 1px solid $controlBorder$;
    border-radius: 14px;
    color: $muted$;
    font-size: 12px;
}
#settingsNav {
    background-color: $panelAlt$;
    border: none;
    border-right: 1px solid $divider$;
}
#settingsPageTitle {
    color: $text$;
    font-size: 20px;
    font-weight: 700;
}
QPushButton#settingsNavBtn {
    background-color: transparent;
    border: none;
    border-radius: 10px;
    color: $muted$;
    text-align: left;
    padding: 9px 14px;
    font-size: 13px;
    font-weight: 600;
    outline: none;
}
QPushButton#settingsNavBtn:hover {
    background-color: $hoverGlass$;
    color: $text$;
}
QPushButton#settingsNavBtnActive {
    background-color: $accentFaint$;
    border: none;
    border-radius: 10px;
    color: $accent$;
    text-align: left;
    padding: 9px 14px;
    font-size: 13px;
    font-weight: 700;
    outline: none;
}
#segTrack {
    background-color: $inputGlass$;
    border: 1px solid $controlBorder$;
    border-radius: 12px;
}
QPushButton#segBtn {
    background-color: transparent;
    border: none;
    border-radius: 9px;
    color: $muted$;
    padding: 7px 14px;
    font-size: 13px;
    font-weight: 600;
    outline: none;
}
QPushButton#segBtn:hover {
    color: $text$;
    background-color: $hoverGlass$;
}
QPushButton#segBtnActive {
    background-color: $accent$;
    border: none;
    border-radius: 9px;
    color: $accentText$;
    padding: 7px 14px;
    font-size: 13px;
    font-weight: 700;
    outline: none;
}
#overlayBadge {
    background-color: $accentFaint$;
    color: $accent$;
    border-radius: 9px;
    padding: 2px 9px;
    font-size: 12px;
    font-weight: 700;
}
#modalHeading {
    color: $text$;
    font-size: 16px;
    font-weight: 700;
}
#modalMessage {
    color: $text$;
    font-size: 14px;
}
#modalField {
    color: $text$;
    font-size: 13px;
    font-weight: 600;
}
#modalSection {
    color: $muted$;
    font-size: 12px;
    font-weight: 700;
    letter-spacing: 0.4px;
}
#modalEmpty {
    color: $faint$;
    font-size: 13px;
    padding: 28px 12px;
}
#shareOverlay {
    background-color: rgba(0, 0, 0, 0.18);
}
#reactionOverlay {
    background: transparent;
}
#sharePanel {
    background-color: $panelAlt$;
    border: 1px solid $popupBorder$;
    border-radius: 16px;
}
QPushButton#panelTab {
    background: transparent;
    border: none;
    border-radius: 9px;
    padding: 6px 12px;
    color: $muted$;
    font-weight: 600;
    font-size: 12px;
}
QPushButton#panelTab:hover {
    background: $hoverGlass$;
}
QPushButton#panelTabActive {
    background: $accent$;
    color: $accentText$;
    border: none;
    border-radius: 9px;
    padding: 6px 12px;
    font-weight: 700;
    font-size: 12px;
}
#sharePanel QToolButton {
    background: transparent;
    border: none;
    border-radius: 12px;
}
#sharePanel QToolButton:hover {
    background-color: $accentFaint$;
}
QToolButton#emojiBtn {
    background: transparent;
    border: none;
    border-radius: 9px;
    font-size: 20px;
}
QToolButton#emojiBtn:hover {
    background-color: $accentFaint$;
}
QListWidget#mentionPopup {
    background-color: $panelAlt$;
    border: 1px solid $popupBorder$;
    border-radius: 14px;
    outline: none;
    padding: 5px;
    color: $text$;
}
QListWidget#mentionPopup::item {
    padding: 7px 10px;
    border-radius: 9px;
    color: $text$;
}
QListWidget#mentionPopup::item:selected {
    background-color: $accentFaint$;
    color: $text$;
}
#reactionPanel {
    background-color: $panelAlt$;
    border: 1px solid $popupBorder$;
    border-radius: 24px;
}
#reactionPanel QToolButton {
    background: transparent;
    border: none;
    border-radius: 20px;
    font-size: 24px;
}
#reactionPanel QToolButton:hover {
    background-color: $accentFaint$;
}
#modalCard {
    background-color: $panelAlt$;
    border: none;
    border-radius: 14px;
    padding: 10px 14px;
    color: $text$;
}
#modalDivider {
    background-color: $divider$;
    border: none;
    min-height: 1px;
    max-height: 1px;
}
#modalRowTitle {
    color: $text$;
    font-size: 13px;
    font-weight: 600;
}
#modalRowSub {
    color: $muted$;
    font-size: 12px;
}
#modalRowCaption {
    color: $faint$;
    font-size: 11px;
}
QListWidget#modalList {
    background: transparent;
    border: none;
    outline: none;
}
QListWidget#modalList::item {
    border-radius: 10px;
    margin: 2px 0px;
}
QListWidget#modalList::item:hover {
    background-color: $hoverGlass$;
}
QListWidget#modalList::item:selected {
    background-color: $accentFaint$;
}
QPushButton#danger {
    background-color: transparent;
    border: 1px solid $danger$;
    color: $danger$;
}
QPushButton#danger:hover {
    background-color: $dangerFaint$;
}
#callName {
    color: $text$;
    font-size: 19px;
    font-weight: 700;
}
#callTimer {
    color: $text$;
    font-size: 26px;
    font-weight: 700;
}
QPushButton#callAccept {
    background-color: $online$;
    border: none;
    color: #ffffff;
}
QPushButton#callAccept:hover {
    background-color: $online$;
}
QPushButton#callDanger {
    background-color: $danger$;
    border: none;
    color: #ffffff;
}
QPushButton#callDanger:hover {
    background-color: $danger$;
}
#mediaStage {
    background-color: #000000;
    border: none;
    border-radius: 16px;
}
`
