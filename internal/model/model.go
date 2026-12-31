// Package model holds the plain data types shared by the backend and the UI.
package model

type SerialConfig struct {
	Port     string `json:"port"`
	Baud     int    `json:"baud"`
	DataBits int    `json:"dataBits"`
	StopBits string `json:"stopBits"` // "1", "1.5", "2"
	Parity   string `json:"parity"`   // none, odd, even, mark, space
}

// Forward is a saved port-forwarding rule.
type Forward struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Type      string `json:"type"` // local | remote | dynamic
	BindHost  string `json:"bindHost"`
	BindPort  int    `json:"bindPort"`
	DestHost  string `json:"destHost"`
	DestPort  int    `json:"destPort"`
	AutoStart bool   `json:"autoStart"`
}

type Host struct {
	ID             string            `json:"id"`
	Label          string            `json:"label"`
	Kind           string            `json:"kind"` // ssh | local | serial
	Address        string            `json:"address"`
	Port           int               `json:"port"`
	Username       string            `json:"username"`
	Auth           string            `json:"auth"` // auto | password | key | agent | interactive
	KeyID          string            `json:"keyId"`
	KeyPath        string            `json:"keyPath"`
	JumpHostID     string            `json:"jumpHostId"`
	GroupID        string            `json:"groupId"`
	Tags           []string          `json:"tags"`
	Color          string            `json:"color"`
	Notes          string            `json:"notes"`
	Favorite       bool              `json:"favorite"`
	AgentForward   bool              `json:"agentForward"`
	KeepAlive      int               `json:"keepAlive"` // seconds, 0 = app default
	StartupCommand string            `json:"startupCommand"`
	Env            map[string]string `json:"env"`
	LocalShell     string            `json:"localShell"`
	Serial         *SerialConfig     `json:"serial"`
	Forwards       []Forward         `json:"forwards"`
	Source         string            `json:"source"` // e.g. "aws:i-0abc", "sshconfig"
	Created        int64             `json:"created"`
	LastUsed       int64             `json:"lastUsed"`
}

type Group struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parentId"`
	Color    string `json:"color"`
}

type Snippet struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Command     string   `json:"command"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type Settings struct {
	TabLayout        string  `json:"tabLayout"` // horizontal | vertical
	VerticalTabWidth int     `json:"verticalTabWidth"`
	Theme            string  `json:"theme"`       // system | dark | light | custom
	CustomTheme      string  `json:"customTheme"` // theme file name (no .json)
	LightTheme       string  `json:"lightTheme"`  // used when Theme == system
	DarkTheme        string  `json:"darkTheme"`
	UIFont           string  `json:"uiFont"` // overrides the theme font when set
	UIFontSize       int     `json:"uiFontSize"`
	TermFont         string  `json:"termFont"`
	TermFontSize     int     `json:"termFontSize"`
	LineHeight       float64 `json:"lineHeight"`
	CursorStyle      string  `json:"cursorStyle"` // block | bar | underline
	CursorBlink      bool    `json:"cursorBlink"`
	Scrollback       int     `json:"scrollback"`
	CopyOnSelect     bool    `json:"copyOnSelect"`
	RightClickPaste  bool    `json:"rightClickPaste"`
	GPURendering     bool    `json:"gpuRendering"`
	DefaultShell     string  `json:"defaultShell"`
	KeepAlive        int     `json:"keepAlive"`
	AutoReconnect    bool    `json:"autoReconnect"`
	ReconnectMax     int     `json:"reconnectMax"`
	ConfirmClose     bool    `json:"confirmClose"`
	LogSessions      bool    `json:"logSessions"`
	RememberVault    bool    `json:"rememberVault"`
	AutoLockMinutes  int     `json:"autoLockMinutes"`
	ShowHiddenFiles  bool    `json:"showHiddenFiles"`
	SidebarCollapsed bool    `json:"sidebarCollapsed"`
}

func DefaultSettings() Settings {
	return Settings{
		TabLayout: "horizontal", VerticalTabWidth: 200,
		Theme: "system", DarkTheme: "Ember", LightTheme: "Daylight",
		UIFontSize: 13, TermFontSize: 14, LineHeight: 1.15,
		CursorStyle: "bar", CursorBlink: true, Scrollback: 10000,
		CopyOnSelect: false, RightClickPaste: true, GPURendering: true,
		KeepAlive: 30, AutoReconnect: true, ReconnectMax: 5, ConfirmClose: true,
	}
}

// Data is the non-secret part of the user's library (secrets live in the vault).
type Data struct {
	Hosts    []Host    `json:"hosts"`
	Groups   []Group   `json:"groups"`
	Snippets []Snippet `json:"snippets"`
}
