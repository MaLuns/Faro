package design

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"

	"github.com/MaLuns/faro/locales"
	"github.com/MaLuns/faro/resources"
)

type Catalog struct {
	DefaultLight, DefaultDark int
	Themes                    []Theme
	Danger, Success, Warning  string
	SelectionOpacity          float32
	NavHover, NavSelected     paint
	Dashboard                 DashboardPalette
	byID                      map[int]Theme
}

type DashboardPalette struct {
	Segment, SegmentShadow, Grid, AreaStart, AreaEnd   paint
	BandHover, BandSelected, Gain, Loss, LossHover     paint
	TableHead, RowHover, RowSelected, CalendarSelected paint
	Calendar                                           []CalendarTone
}

type CalendarTone struct {
	Max               float64
	Fill, Hover, Text paint
}

// A paint holds a MyGo palette token, so every open window follows theme changes.
type paint struct{ s.Color }

func (p *paint) UnmarshalJSON(data []byte) error {
	var raw struct {
		Color   string
		Opacity *float32
	}
	if err := decode(data, &raw); err != nil {
		return err
	}
	role, ok := map[string]s.Color{
		"canvas": Background, "surface": Surface, "raised": Raised, "line": Border,
		"ink": Text, "secondary": Secondary, "muted": Muted, "accent": Primary,
		"hover": s.Palette.AccentHover, "label": s.Palette.AccentText,
		"danger": Danger, "warning": Warning, "success": Success,
	}[raw.Color]
	if !ok {
		var err error
		role, err = s.ParseHex(raw.Color)
		if err != nil {
			return errors.New(locales.ThemeUnknownColor(raw.Color))
		}
	}
	if raw.Opacity != nil {
		if *raw.Opacity < 0 || *raw.Opacity > 1 {
			return errors.New(locales.ThemeOpacity(raw.Color))
		}
		role = role.Alpha(*raw.Opacity)
	}
	p.Color = role
	return nil
}

func decode(data []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New(locales.ThemeExtraContent())
	}
	return nil
}

func parseCatalog(data []byte) (*Catalog, error) {
	var c Catalog
	if err := decode(data, &c); err != nil {
		return nil, err
	}
	c.byID = make(map[int]Theme)
	type themeName struct {
		name string
		dark bool
	}
	names := make(map[themeName]bool)
	for _, t := range c.Themes {
		key := themeName{strings.TrimSpace(t.Name), t.Dark}
		if _, exists := c.byID[t.ID]; exists || t.ID < 0 || key.name == "" || names[key] {
			return nil, errors.New(locales.ThemeInvalid(t.Name, t.ID))
		}
		if err := t.ThemeColors.validate(t.Name); err != nil {
			return nil, err
		}
		names[key], c.byID[t.ID] = true, t
	}
	for _, dark := range []bool{false, true} {
		if t := c.Mode(dark); t.Name == "" || t.Dark != dark {
			return nil, errors.New(locales.ThemeDefaults())
		}
	}
	for _, color := range []string{c.Danger, c.Success, c.Warning} {
		if _, err := s.ParseHex(color); err != nil {
			return nil, err
		}
	}
	if c.SelectionOpacity < 0 || c.SelectionOpacity > 1 {
		return nil, errors.New(locales.ThemeSelectionOpacity())
	}
	d := &c.Dashboard
	for _, p := range []paint{
		c.NavHover, c.NavSelected, d.Segment, d.SegmentShadow, d.Grid, d.AreaStart, d.AreaEnd,
		d.BandHover, d.BandSelected, d.Gain, d.Loss, d.LossHover, d.TableHead, d.RowHover, d.RowSelected, d.CalendarSelected,
	} {
		if !p.IsSet() {
			return nil, errors.New(locales.ThemeIncomplete())
		}
	}
	levels := d.Calendar
	if len(levels) < 2 || levels[0].Max != 0 || levels[len(levels)-1].Max != 1 {
		return nil, errors.New(locales.ThemeCalendarRange())
	}
	for i, level := range levels {
		if (i > 0 && level.Max <= levels[i-1].Max) || !level.Fill.IsSet() || !level.Hover.IsSet() || !level.Text.IsSet() {
			return nil, errors.New(locales.ThemeCalendarStep(i + 1))
		}
	}
	return &c, nil
}

func (c *Catalog) Mode(dark bool) Theme {
	if dark {
		return c.byID[c.DefaultDark]
	}
	return c.byID[c.DefaultLight]
}

func (c *Catalog) Theme(id int) Theme { return c.byID[id] }

// Appearance is installed once before the first window is created.
var Appearance *Catalog

func init() {
	var err error
	Appearance, err = parseCatalog(resources.Themes)
	if err != nil {
		panic(err)
	}
}

func LoadAppearance(dir string) error {
	path := filepath.Join(dir, "themes.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	c, err := parseCatalog(data)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	Appearance = c
	return nil
}
