package tui

import (
	"fmt"
	"strconv"
	"strings"

	"gitmate/internal/config"

	"github.com/charmbracelet/lipgloss"
)

type palette struct {
	star, projectFocus                                    lipgloss.Style
	catalogCursor                                         lipgloss.Style
	body, table, header, sorter, border, title, highlight lipgloss.Style
	menu, accent, warning, cursor, prompt, logs, help     lipgloss.Style
	promptBorder, promptCommandBorder                     lipgloss.Style
	shortcuts, selected, dashboardLabel                   lipgloss.Style
	archived, dirty, behind, running, match, failure      lipgloss.Style
}

func defaultPalette() palette {
	body := lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#172528", Dark: "#E0ECEB"})
	accent := body.Foreground(lipgloss.AdaptiveColor{Light: "#006A60", Dark: "#5FE2C5"})
	muted := body.Foreground(lipgloss.AdaptiveColor{Light: "#526769", Dark: "#8EA5A8"})
	warning := body.Foreground(lipgloss.AdaptiveColor{Light: "#8D3200", Dark: "#FFC278"})
	lavender := lipgloss.Color("#797abd")
	cursor := lipgloss.AdaptiveColor{Light: "#dce2f2", Dark: "#41445b"}
	marked := lipgloss.AdaptiveColor{Light: "#d5ebe2", Dark: "#303f42"}
	return palette{
		star:          body.Foreground(lipgloss.AdaptiveColor{Light: "#936602", Dark: "#f2cb52"}),
		projectFocus:  body.Foreground(lipgloss.AdaptiveColor{Light: "#166534", Dark: "#8de09a"}).Bold(true),
		catalogCursor: body.Background(cursor),
		body:          body, table: body, header: muted.Bold(true), sorter: accent.Bold(true), border: muted,
		title: muted, dashboardLabel: muted, highlight: accent.Bold(true), menu: muted, accent: accent,
		warning: warning, cursor: body.Background(cursor),
		archived: body.Foreground(lipgloss.Color("#888888")), dirty: body.Foreground(lipgloss.Color("#ef9e43")),
		behind: body.Foreground(lipgloss.Color("#dfc354")), running: body.Foreground(lipgloss.Color("#60cce4")),
		failure: body.Foreground(lipgloss.Color("#e06060")), match: body.Foreground(lipgloss.Color("#ffd785")),
		shortcuts: body.Foreground(lavender), selected: accent.Background(marked),
		prompt: body, promptBorder: muted, promptCommandBorder: accent, logs: body, help: body}
}

type skinFile struct {
	K9s *struct {
		Body struct {
			FGColor string `yaml:"fgColor"`
			BGColor string `yaml:"bgColor"`
		}
		Dialog struct {
			LabelFGColor string `yaml:"labelFgColor"`
		}
		Info struct {
			FGColor      string `yaml:"fgColor"`
			SectionColor string `yaml:"sectionColor"`
		}
		Prompt struct {
			FGColor string `yaml:"fgColor"`
			BGColor string `yaml:"bgColor"`
			Border  struct {
				Default string `yaml:"default"`
				Command string `yaml:"command"`
			}
		}
		Frame struct {
			Border struct {
				FGColor    string `yaml:"fgColor"`
				FocusColor string `yaml:"focusColor"`
			}
			Menu struct {
				FGColor string `yaml:"fgColor"`
			}
			Title struct {
				FGColor        string `yaml:"fgColor"`
				HighlightColor string `yaml:"highlightColor"`
			}
			Status struct {
				ErrorColor string `yaml:"errorColor"`
			}
		}
		Views struct {
			Table struct {
				FGColor       string `yaml:"fgColor"`
				BGColor       string `yaml:"bgColor"`
				CursorColor   string `yaml:"cursorColor"`
				CursorFGColor string `yaml:"cursorFgColor"`
				CursorBGColor string `yaml:"cursorBgColor"`
				Header        struct {
					FGColor     string `yaml:"fgColor"`
					BGColor     string `yaml:"bgColor"`
					SorterColor string `yaml:"sorterColor"`
				}
			}
			Logs struct {
				FGColor string `yaml:"fgColor"`
				BGColor string `yaml:"bgColor"`
			}
			Help struct {
				FGColor string `yaml:"fgColor"`
				BGColor string `yaml:"bgColor"`
			}
		}
	}
}

func (s skinFile) palette() (palette, error) {
	p := defaultPalette()
	k := s.K9s
	bodyBG := k.Body.BGColor
	tableBG := firstColor(k.Views.Table.BGColor, bodyBG)
	var invalid string
	apply := func(style lipgloss.Style, fg, bg string) lipgloss.Style {
		if fg != "" {
			if c, ok := skinColor(fg); ok {
				style = style.Foreground(c)
			} else {
				invalid = fg
			}
		}
		if bg != "" {
			if c, ok := skinColor(bg); ok {
				style = style.Background(c)
			} else {
				invalid = bg
			}
		}
		return style
	}
	p.body = apply(p.body, k.Body.FGColor, bodyBG)
	p.table = apply(p.body, k.Views.Table.FGColor, tableBG)
	p.header = apply(p.header, k.Views.Table.Header.FGColor, firstColor(k.Views.Table.Header.BGColor, tableBG))
	p.sorter = apply(p.header, k.Views.Table.Header.SorterColor, "")
	p.border = apply(p.border, k.Frame.Border.FGColor, bodyBG)
	p.title = apply(p.title, k.Frame.Title.FGColor, bodyBG)
	p.highlight = apply(p.highlight, firstColor(k.Frame.Title.HighlightColor, k.Frame.Border.FocusColor), bodyBG)
	p.menu = apply(p.menu, k.Frame.Menu.FGColor, bodyBG)
	p.dashboardLabel = apply(p.menu, k.Dialog.LabelFGColor, bodyBG)
	p.shortcuts = apply(p.shortcuts, "", bodyBG)
	for _, style := range []*lipgloss.Style{&p.archived, &p.dirty, &p.behind, &p.running, &p.failure} {
		*style = apply(*style, "", tableBG)
	}
	p.accent = apply(p.accent, firstColor(k.Info.SectionColor, k.Info.FGColor), bodyBG)
	p.warning = apply(p.warning, k.Frame.Status.ErrorColor, bodyBG)
	cursorFG := firstColor(k.Views.Table.CursorFGColor, k.Body.FGColor)
	cursorBG := firstColor(k.Views.Table.CursorBGColor, k.Views.Table.CursorColor)
	p.cursor = apply(p.cursor, cursorFG, cursorBG)
	// Keep imported K9s dialog colors. Blend the catalog row into its table.
	p.catalogCursor = p.table.Background(blend(tableBG, cursorBG, p.table.GetBackground(), p.cursor.GetBackground(), 0.36))
	p.selected = p.table.Foreground(p.highlight.GetForeground()).Background(blend(tableBG, cursorBG, p.table.GetBackground(), p.cursor.GetBackground(), 0.21))
	promptBG := firstColor(k.Prompt.BGColor, bodyBG)
	p.prompt = apply(p.body, k.Prompt.FGColor, promptBG)
	p.promptBorder = apply(p.border, k.Prompt.Border.Default, promptBG)
	p.promptCommandBorder = apply(p.highlight, firstColor(k.Prompt.Border.Command, k.Prompt.Border.Default), promptBG).Bold(false)
	p.logs = apply(p.body, k.Views.Logs.FGColor, firstColor(k.Views.Logs.BGColor, bodyBG))
	p.help = apply(p.body, k.Views.Help.FGColor, firstColor(k.Views.Help.BGColor, bodyBG))
	if invalid != "" {
		return palette{}, fmt.Errorf("unrecognized color %q", invalid)
	}
	return p, nil
}

func firstColor(colors ...string) string {
	for _, color := range colors {
		if color != "" {
			return color
		}
	}
	return ""
}

func skinColor(raw string) (lipgloss.TerminalColor, bool) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "default" || value == "transparent" {
		return lipgloss.NoColor{}, true
	}
	if strings.HasPrefix(value, "#") && (len(value) == 4 || len(value) == 7) {
		if _, err := strconv.ParseUint(value[1:], 16, 24); err == nil {
			if len(value) == 4 {
				value = fmt.Sprintf("#%c%c%c%c%c%c", value[1], value[1], value[2], value[2], value[3], value[3])
			}
			return lipgloss.Color(value), true
		}
	}
	if idx, err := strconv.Atoi(value); err == nil && idx >= 0 && idx <= 255 {
		return lipgloss.Color(value), true
	}
	if hex, ok := namedColors[value]; ok {
		return lipgloss.Color(hex), true
	}
	return lipgloss.NoColor{}, false
}

var namedColors = map[string]string{
	"black": "#000000", "white": "#ffffff", "gray": "#808080", "grey": "#808080", "silver": "#c0c0c0",
	"red": "#ff0000", "green": "#008000", "lime": "#00ff00", "yellow": "#ffff00", "blue": "#0000ff", "navy": "#000080",
	"maroon": "#800000", "olive": "#808000", "purple": "#800080", "fuchsia": "#ff00ff", "magenta": "#ff00ff",
	"cyan": "#00ffff", "aqua": "#00ffff", "teal": "#008080", "orange": "#ffa500", "orangered": "#ff4500",
	"aliceblue": "#f0f8ff", "steelblue": "#4682b4", "dodgerblue": "#1e90ff", "lightskyblue": "#87cefa",
	"darkblue": "#00008b", "cornflowerblue": "#6495ed", "cadetblue": "#5f9ea0", "skyblue": "#87ceeb",
	"powderblue": "#b0e0e6", "indianred": "#cd5c5c", "royalblue": "#4169e1", "slategray": "#708090",
	"slategrey": "#708090", "slateblue": "#6a5acd", "darkgray": "#a9a9a9", "darkgrey": "#a9a9a9",
	"lightgray": "#d3d3d3", "lightgrey": "#d3d3d3", "gold": "#ffd700",
}

func blend(bg, tint string, base, highlight lipgloss.TerminalColor, amount float64) lipgloss.TerminalColor {
	if bg == "" || bg == "default" || bg == "transparent" {
		base = lipgloss.AdaptiveColor{Light: "#f7f7f7", Dark: "#262626"}
	}
	if tint == "default" || tint == "transparent" {
		return highlight
	}
	r, g, b, _ := base.RGBA()
	x, y, z, _ := highlight.RGBA()
	mix := func(a, b uint32) int { return int((float64(a)*(1-amount) + float64(b)*amount) / 257) }
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", mix(r, x), mix(g, y), mix(b, z)))
}

func (p *palette) override(theme config.Theme) error {
	for _, group := range []struct {
		value      string
		background bool
		styles     []*lipgloss.Style
	}{
		{theme.Background, true, []*lipgloss.Style{&p.body, &p.table, &p.prompt, &p.logs, &p.help, &p.header, &p.sorter, &p.menu, &p.dashboardLabel, &p.title, &p.border, &p.promptBorder, &p.promptCommandBorder, &p.highlight, &p.accent, &p.warning, &p.archived, &p.running, &p.match, &p.failure, &p.behind, &p.dirty, &p.shortcuts}},
		{theme.Foreground, false, []*lipgloss.Style{&p.body, &p.table, &p.logs, &p.help, &p.prompt, &p.catalogCursor}},
		{theme.Accent, false, []*lipgloss.Style{&p.highlight, &p.accent, &p.sorter, &p.promptCommandBorder}},
		{theme.Muted, false, []*lipgloss.Style{&p.header, &p.menu, &p.title, &p.dashboardLabel, &p.border, &p.promptBorder}},
		{theme.CursorBG, true, []*lipgloss.Style{&p.cursor, &p.catalogCursor}},
		{theme.CursorFG, false, []*lipgloss.Style{&p.cursor, &p.catalogCursor}},
	} {
		if group.value == "" {
			continue
		}
		c, ok := skinColor(group.value)
		if !ok {
			return fmt.Errorf("invalid theme color %q", group.value)
		}
		for _, s := range group.styles {
			if group.background {
				*s = s.Background(c)
			} else {
				*s = s.Foreground(c)
			}
		}
	}
	for _, item := range []struct {
		style *lipgloss.Style
		value string
	}{
		{&p.projectFocus, theme.ProjectFocusFG}, {&p.selected, theme.SelectedFG}, {&p.shortcuts, theme.ShortcutsFG}, {&p.archived, theme.ArchivedFG},
		{&p.dirty, theme.DirtyFG}, {&p.failure, theme.ErrorFG}, {&p.behind, theme.BehindFG},
		{&p.running, theme.RunningFG}, {&p.match, theme.MatchFG},
	} {
		if item.value == "" {
			continue
		}
		c, ok := skinColor(item.value)
		if !ok {
			return fmt.Errorf("invalid theme color %q", item.value)
		}
		*item.style = item.style.Foreground(c)
	}
	if theme.SelectedBG != "" {
		c, ok := skinColor(theme.SelectedBG)
		if !ok {
			return fmt.Errorf("invalid theme color %q", theme.SelectedBG)
		}
		p.selected = p.selected.Background(c)
	}
	return nil
}
