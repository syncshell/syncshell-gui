// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// Package theme turns the active Omarchy theme into the colors of the front
// ends. Their names are those of design/tokens.json.
package theme

import (
	"cmp"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// Theme is a set of colors as #rrggbb.
type Theme struct {
	Dark     bool   `json:"dark"`
	Bg       string `json:"bg"`
	Side     string `json:"side"`
	Raised   string `json:"raised"`
	Line     string `json:"line"`
	Text     string `json:"text"`
	Muted    string `json:"muted"`
	Accent   string `json:"accent"`
	OnAccent string `json:"onAccent"`
	Success  string `json:"success"`
	Warning  string `json:"warning"`
	Error    string `json:"error"`
	Info     string `json:"info"`
}

// Plain is the background of the app's own colors, for the window before its page.
var Plain = map[string]string{"light": "#ffffff", "dark": "#181a20"}

const (
	readable = 4.5 // contrast of small text, WCAG AA
	visible  = 3   // contrast of borders and marks
)

func path() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local/state/omarchy/current/theme/colors.toml")
}

// Now returns the theme, or nil without Omarchy.
func Now() *Theme {
	source, err := os.ReadFile(path())
	if err != nil {
		return nil
	}
	return parse(string(source))
}

// Follow calls changed with the theme now and after each switch. Without
// Omarchy it calls nothing. A look at the file's time costs next to nothing,
// and a switch replaces the whole directory, which is awkward to watch.
func Follow(done <-chan struct{}, changed func(*Theme)) {
	var last time.Time
	for {
		if about, err := os.Stat(path()); err == nil && !about.ModTime().Equal(last) {
			if theme := Now(); theme != nil {
				last = about.ModTime()
				changed(theme)
			}
		}
		select {
		case <-done:
			return
		case <-time.After(time.Second):
		}
	}
}

var line = regexp.MustCompile(`(?m)^\s*(\w+)\s*=\s*["']#([0-9a-fA-F]{6})`)

// parse returns nil if the file has no background and foreground, which can be
// while Omarchy is writing it.
func parse(source string) *Theme {
	colors := map[string]string{}
	for _, one := range line.FindAllStringSubmatch(source, -1) {
		colors[one[1]] = one[2]
	}
	// Older themes only have the numbers of the terminal's colors.
	color := func(name, number string) (rgb, bool) {
		value, err := strconv.ParseUint(cmp.Or(colors[name], colors[number]), 16, 32)
		return rgb{float64(value >> 16), float64(value >> 8 & 255), float64(value & 255)}, err == nil
	}
	bg, ok1 := color("background", "color0")
	text, ok2 := color("foreground", "color7")
	if !ok1 || !ok2 {
		return nil
	}
	// Colors for words have to be readable on the background and on a chosen
	// row. Many themes have some that are not; those get darker or lighter,
	// which keeps their hue.
	raised := bg.mix(text, 0.12)
	pole := rgb{255, 255, 255}
	if bg.luminance() > text.luminance() {
		pole = rgb{}
	}
	words := func(name, number string, contrast float64) rgb {
		value, ok := color(name, number)
		if !ok {
			return text
		}
		for step := 0.0; step <= 1; step += 0.05 {
			if mixed := value.mix(pole, step); mixed.contrast(bg) >= contrast && mixed.contrast(raised) >= contrast*0.8 {
				return mixed
			}
		}
		return text
	}
	side, ok := color("dark_background", "")
	if !ok {
		side = bg.mix(text, 0.04)
	}
	accent := words("accent", "color4", visible)
	onAccent := rgb{}
	if white := (rgb{255, 255, 255}); white.contrast(accent) > onAccent.contrast(accent) {
		onAccent = white
	}
	// A theme's own muted color is for decoration and too weak for words.
	muted := text.mix(bg, 0.32)
	for step := 0.32; step > 0 && muted.contrast(bg) < readable; step -= 0.04 {
		muted = text.mix(bg, step)
	}
	return &Theme{
		Dark: bg.luminance() < text.luminance(),
		Bg:   bg.String(), Side: side.String(), Raised: raised.String(), Line: bg.mix(text, 0.18).String(),
		Text: text.String(), Muted: muted.String(), Accent: accent.String(), OnAccent: onAccent.String(),
		Success: words("green", "color2", readable).String(), Warning: words("yellow", "color3", readable).String(),
		Error: words("red", "color1", readable).String(), Info: words("cyan", "color6", readable).String(),
	}
}

type rgb [3]float64

func (c rgb) String() string {
	value := int64(math.Round(c[0]))<<16 | int64(math.Round(c[1]))<<8 | int64(math.Round(c[2]))
	digits := strconv.FormatInt(value, 16)
	return "#" + "000000"[len(digits):] + digits
}

// mix goes part of the way to another color.
func (c rgb) mix(other rgb, part float64) (mixed rgb) {
	for i := range c {
		mixed[i] = c[i] + (other[i]-c[i])*part
	}
	return mixed
}

func (c rgb) luminance() (sum float64) {
	for i, weight := range [3]float64{0.2126, 0.7152, 0.0722} {
		value := c[i] / 255
		if value <= 0.04045 {
			value /= 12.92
		} else {
			value = math.Pow((value+0.055)/1.055, 2.4)
		}
		sum += weight * value
	}
	return sum
}

func (c rgb) contrast(other rgb) float64 {
	a, b := c.luminance(), other.luminance()
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}
