package tui

import "github.com/charmbracelet/lipgloss"

// styles bundles every lipgloss style the view uses. Grouping them keeps the
// view code declarative and makes the palette easy to tweak in one place.
type styles struct {
	app lipgloss.Style

	// Header.
	badge      lipgloss.Style
	meta       lipgloss.Style
	summary    lipgloss.Style
	summaryHot lipgloss.Style
	allClear   lipgloss.Style

	// Panels.
	sectionTitle lipgloss.Style
	focusedTitle lipgloss.Style
	borderFocus  lipgloss.TerminalColor
	borderBlur   lipgloss.TerminalColor

	// Footer / status.
	help      lipgloss.Style
	errorText lipgloss.Style
	notice    lipgloss.Style
	empty     lipgloss.Style

	// Refresh indicator.
	spinner  lipgloss.Style
	barFull  lipgloss.Style
	barEmpty lipgloss.Style

	// Table rendering.
	tableHeader lipgloss.Style
	cursor      lipgloss.Style
	cell        lipgloss.Style

	// Semantic cell accents.
	draft       lipgloss.Style
	inactive    lipgloss.Style
	commentsOK  lipgloss.Style
	commentsBad lipgloss.Style
	voteOK      lipgloss.Style
	voteWaiting lipgloss.Style
	voteReject  lipgloss.Style

	// Merge-readiness status accents.
	statusReady lipgloss.Style // ready to merge
	statusWarn  lipgloss.Style // waiting for approvals / checks pending
	statusBad   lipgloss.Style // unresolved comments / checks failing
}

func newStyles() styles {
	var (
		subtle    = lipgloss.AdaptiveColor{Light: "#6c6c6c", Dark: "#8a8a8a"}
		faint     = lipgloss.AdaptiveColor{Light: "#b0b0b0", Dark: "#4c4c4c"}
		highlight = lipgloss.AdaptiveColor{Light: "#3b6ea5", Dark: "#7aa2f7"}
		onAccent  = lipgloss.AdaptiveColor{Light: "#ffffff", Dark: "#1a1b26"}
		green     = lipgloss.AdaptiveColor{Light: "#2e7d32", Dark: "#9ece6a"}
		amber     = lipgloss.AdaptiveColor{Light: "#b06f00", Dark: "#e0af68"}
		red       = lipgloss.AdaptiveColor{Light: "#c62828", Dark: "#f7768e"}
	)

	return styles{
		app: lipgloss.NewStyle().Padding(0, 1),

		badge: lipgloss.NewStyle().
			Bold(true).
			Foreground(onAccent).
			Background(highlight).
			Padding(0, 1),
		meta:       lipgloss.NewStyle().Foreground(subtle),
		summary:    lipgloss.NewStyle().Foreground(subtle),
		summaryHot: lipgloss.NewStyle().Foreground(amber).Bold(true),
		allClear:   lipgloss.NewStyle().Foreground(green).Bold(true),

		sectionTitle: lipgloss.NewStyle().Bold(true).Foreground(subtle),
		focusedTitle: lipgloss.NewStyle().Bold(true).Foreground(highlight),
		borderFocus:  highlight,
		borderBlur:   faint,

		help:      lipgloss.NewStyle().Foreground(subtle),
		errorText: lipgloss.NewStyle().Foreground(red).Bold(true),
		notice:    lipgloss.NewStyle().Foreground(green),
		empty:     lipgloss.NewStyle().Foreground(subtle).Italic(true),

		spinner:  lipgloss.NewStyle().Foreground(highlight),
		barFull:  lipgloss.NewStyle().Foreground(highlight),
		barEmpty: lipgloss.NewStyle().Foreground(faint),

		tableHeader: lipgloss.NewStyle().Bold(true).Foreground(subtle),
		cursor:      lipgloss.NewStyle().Bold(true).Foreground(highlight),
		cell:        lipgloss.NewStyle(),

		draft:       lipgloss.NewStyle().Foreground(subtle),
		inactive:    lipgloss.NewStyle().Foreground(faint),
		commentsOK:  lipgloss.NewStyle().Foreground(green),
		commentsBad: lipgloss.NewStyle().Foreground(red),
		voteOK:      lipgloss.NewStyle().Foreground(green),
		voteWaiting: lipgloss.NewStyle().Foreground(amber),
		voteReject:  lipgloss.NewStyle().Foreground(red),

		statusReady: lipgloss.NewStyle().Foreground(green).Bold(true),
		statusWarn:  lipgloss.NewStyle().Foreground(amber),
		statusBad:   lipgloss.NewStyle().Foreground(red),
	}
}
