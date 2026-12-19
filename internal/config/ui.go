package config

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Edit only the requested mapping keys, preserving comments and unrelated settings.
func field(node *yaml.Node, name string) (*yaml.Node, error) {
	if node.Kind != yaml.MappingNode || node.Anchor != "" {
		return nil, fmt.Errorf("cannot safely edit %s in this configuration", name)
	}
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == name {
			child := node.Content[i+1]
			if child.Anchor != "" || child.Kind == yaml.AliasNode {
				return nil, fmt.Errorf("cannot replace anchored %s", name)
			}
			return child, nil
		}
	}
	child := &yaml.Node{Kind: yaml.MappingNode}
	node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: name}, child)
	return child, nil
}

func replaceField(node *yaml.Node, value any) error {
	var next yaml.Node
	if err := next.Encode(value); err != nil {
		return err
	}
	node.Kind, node.Tag, node.Content, node.Value, node.Style = next.Kind, next.Tag, next.Content, next.Value, next.Style
	return nil
}

type Launchers struct{ Terminal, Editor Tool }

func (t Tools) Launchers() Launchers { return Launchers{t.Terminal, t.Editor} }

func UpdateUI(path string, expected, next UI, before, after Launchers) error {
	original, err := os.Lstat(path)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := ReadYAML(path, &doc); err != nil {
		return err
	}
	cfg := Defaults()
	if err := doc.Decode(&cfg); err != nil {
		return err
	}
	if !reflect.DeepEqual(cfg.UI, expected) {
		return errors.New("UI settings changed on disk. Restart before saving")
	}
	cfg.UI = next
	if err := cfg.Validate(); err != nil {
		return err
	}
	ui, err := field(doc.Content[0], "ui")
	if err != nil {
		return err
	}
	for _, item := range []struct {
		name          string
		before, after any
	}{
		{"highlightTreePath", expected.HighlightTreePath, next.HighlightTreePath},
		{"language", expected.Language, next.Language}, {"skin", expected.Skin, next.Skin}, {"icons", expected.Icons, next.Icons},
		{"scrollOffset", expected.ScrollOffset, next.ScrollOffset}, {"treeGuides", expected.TreeGuides, next.TreeGuides},
		{"compactFolders", expected.CompactFolders, next.CompactFolders}, {"defaultTree", expected.DefaultTree, next.DefaultTree},
		{"showScrollbar", expected.ShowScrollbar, next.ShowScrollbar},
		{"autoScan", expected.AutoScan, next.AutoScan},
		{"groupDiskUsage", expected.GroupDiskUsage, next.GroupDiskUsage},
		{"showDashboard", expected.ShowDashboard, next.ShowDashboard}, {"liveSearch", expected.LiveSearch, next.LiveSearch},
		{"squareBorders", expected.SquareBorders, next.SquareBorders},
		{"enableMouse", expected.EnableMouse, next.EnableMouse},
		{"confirmFetch", expected.ConfirmFetch, next.ConfirmFetch},
	} {
		if item.before == item.after {
			continue
		}
		n, err := field(ui, item.name)
		if err != nil {
			return err
		}
		if err := replaceField(n, item.after); err != nil {
			return err
		}
	}
	if expected.Theme != next.Theme {
		theme, err := field(ui, "theme")
		if err != nil {
			return err
		}
		before, after := reflect.ValueOf(expected.Theme), reflect.ValueOf(next.Theme)
		for i := 0; i < before.NumField(); i++ {
			if before.Field(i).String() == after.Field(i).String() {
				continue
			}
			name, _, _ := strings.Cut(before.Type().Field(i).Tag.Get("yaml"), ",")
			node, err := field(theme, name)
			if err != nil {
				return err
			}
			if err := replaceField(node, after.Field(i).String()); err != nil {
				return err
			}
		}
	}
	for _, item := range []struct {
		name                    string
		previous, updated, disk Tool
	}{
		{"terminal", before.Terminal, after.Terminal, cfg.Tools.Terminal},
		{"editor", before.Editor, after.Editor, cfg.Tools.Editor},
	} {
		if reflect.DeepEqual(item.previous, item.updated) {
			continue
		}
		if !reflect.DeepEqual(item.previous, item.disk) {
			return fmt.Errorf("tools.%s changed on disk. Restart before saving", item.name)
		}
		node, err := field(doc.Content[0], "tools")
		if err != nil {
			return err
		}
		node, err = field(node, item.name)
		if err != nil {
			return err
		}
		for _, value := range []struct {
			key  string
			data any
		}{{"command", item.updated.Command}, {"args", item.updated.Args}} {
			part, err := field(node, value.key)
			if err != nil {
				return err
			}
			if err := replaceField(part, value.data); err != nil {
				return err
			}
		}
	}
	return writeYAML(path, &doc, true, original)
}

func UpdateColumns(path, view string, expected, next []string) error {
	original, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	root := &yaml.Node{Kind: yaml.MappingNode}
	doc := yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
	if original != nil {
		doc = yaml.Node{}
		if err := ReadYAML(path, &doc); err != nil {
			return err
		}
		root = doc.Content[0]
	}
	var current struct {
		Views map[string]struct{ Columns []string }
	}
	if err := root.Decode(&current); err != nil {
		return err
	}
	if !slices.Equal(current.Views[view].Columns, expected) {
		return errors.New("Columns changed on disk. Reopen the editor")
	}
	for _, key := range []string{"views", view, "columns"} {
		root, err = field(root, key)
		if err != nil {
			return err
		}
	}
	if err := replaceField(root, next); err != nil {
		return err
	}
	return writeYAML(path, &doc, original != nil, original)
}
