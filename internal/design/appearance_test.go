package design

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"

	"github.com/MaLuns/faro/resources"
)

func TestPersonalThemeConfig(t *testing.T) {
	original := Appearance
	t.Cleanup(func() { Appearance = original })
	dir := t.TempDir()
	if err := LoadAppearance(dir); err != nil || Appearance != original {
		t.Fatalf("without a personal file: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(resources.Themes, &cfg); err != nil {
		t.Fatal(err)
	}
	save := func() {
		t.Helper()
		data, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "themes.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var light, dark map[string]any
	for _, item := range cfg["themes"].([]any) {
		scheme := item.(map[string]any)
		if scheme["id"] == cfg["defaultLight"] {
			light = scheme
		}
		if scheme["id"] == cfg["defaultDark"] {
			dark = scheme
		}
	}
	light["id"], light["name"], light["accent"] = 101, "试色", "#127568"
	dark["id"], dark["accent"], cfg["defaultDark"] = 202, "#64bba0", 202
	dark["name"] = light["name"]
	cfg["themes"] = []any{dark, light}
	cfg["defaultLight"] = 101
	chart := cfg["dashboard"].(map[string]any)
	levels := chart["calendar"].([]any)
	chart["calendar"] = []any{levels[0], levels[len(levels)-1]}
	chart["gain"] = map[string]any{"color": "accent", "opacity": 0.5}
	save()
	if err := LoadAppearance(dir); err != nil {
		t.Fatal(err)
	}
	chosen := Appearance.Theme(101)
	if chosen.Name != "试色" || chosen != Appearance.Mode(false) || len(Appearance.Dashboard.Calendar) != 2 {
		t.Fatal("theme IDs, defaults or calendar levels were ignored")
	}
	color := Appearance.Dashboard.Gain.Color
	if chosen.Native(15).Resolve(color) != s.Hex("#127568").Alpha(.5) || Appearance.Mode(true).Native(15).Resolve(color) == chosen.Native(15).Resolve(color) {
		t.Fatal("chart fill did not follow the theme")
	}
	valid := Appearance
	duplicate := maps.Clone(light)
	duplicate["id"] = 303
	for _, invalid := range []struct {
		field map[string]any
		key   string
		value any
	}{
		{light, "accent", "#invalid"},
		{light, "contrast", 101},
		{light, "id", Appearance.DefaultDark},
		{cfg, "themes", []any{dark, light, duplicate}},
		{cfg, "defaultDark", 101},
		{chart, "calendar", []any{levels[0], levels[1], levels[1], levels[len(levels)-1]}},
		{chart, "gain", map[string]any{"color": "missing"}},
		{chart, "gain", map[string]any{"color": "ink", "opacity": 2}},
	} {
		prev := invalid.field[invalid.key]
		invalid.field[invalid.key] = invalid.value
		save()
		if err := LoadAppearance(dir); err == nil || Appearance != valid {
			t.Fatalf("invalid %s changed the active palette", invalid.key)
		}
		invalid.field[invalid.key] = prev
	}
}
