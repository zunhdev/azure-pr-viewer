package tui

import "github.com/charmbracelet/bubbles/key"

// keyMap defines the application's key bindings. It implements help.KeyMap so
// the bubbles help component can render short and full help automatically.
type keyMap struct {
	Up      key.Binding
	Down    key.Binding
	Switch  key.Binding
	Open    key.Binding
	Copy    key.Binding
	Refresh key.Binding
	Help    key.Binding
	Quit    key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Switch: key.NewBinding(
			key.WithKeys("tab", "left", "right", "h", "l"),
			key.WithHelp("tab", "switch list"),
		),
		Open: key.NewBinding(
			key.WithKeys("enter", "o"),
			key.WithHelp("enter/o", "open in browser"),
		),
		Copy: key.NewBinding(
			key.WithKeys("y", "c"),
			key.WithHelp("y", "copy URL"),
		),
		Refresh: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "refresh"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c", "esc"),
			key.WithHelp("q", "quit"),
		),
	}
}

// ShortHelp is the single-line help shown by default.
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Switch, k.Open, k.Copy, k.Refresh, k.Help, k.Quit}
}

// FullHelp is the expanded help shown when toggled.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.Switch},
		{k.Open, k.Copy, k.Refresh},
		{k.Help, k.Quit},
	}
}
