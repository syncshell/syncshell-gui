// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

//! The colors both front ends share.

use std::sync::LazyLock;

use rune::Color;
use serde::Deserialize;

/// The desktop's own colors, as the core sends them.
#[derive(Clone, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct Palette {
    bg: String,
    side: String,
    raised: String,
    line: String,
    text: String,
    muted: String,
    accent: String,
    on_accent: String,
    success: String,
    warning: String,
    error: String,
    info: String,
}

#[derive(Clone, Copy)]
pub struct Theme {
    /// Nobody knows whether the states still hold, so they lose their colors.
    pub stale: bool,
    pub bg: Color,
    pub side: Color,
    pub raised: Color,
    pub line: Color,
    pub text: Color,
    pub muted: Color,
    pub accent: Color,
    pub on_accent: Color,
    pub success: Color,
    pub warning: Color,
    pub error: Color,
    pub info: Color,
}

static THEMES: LazyLock<[Theme; 2]> = LazyLock::new(|| {
    let tokens: serde_json::Value =
        serde_json::from_str(include_str!("../../design/tokens.json")).expect("tokens.json is valid");
    ["light", "dark"].map(|mode| {
        let color = |name: &str| {
            tokens[mode][name].as_str().and_then(rune::hex).unwrap_or_else(|| panic!("no color {mode}.{name}"))
        };
        Theme {
            stale: false,
            bg: color("bg"),
            side: color("side"),
            raised: color("raised"),
            line: color("line"),
            text: color("text"),
            muted: color("muted"),
            accent: color("accent"),
            on_accent: color("onAccent"),
            success: color("success"),
            warning: color("warning"),
            error: color("error"),
            info: color("info"),
        }
    })
});

pub fn theme(palette: Option<&Palette>, dark: bool, stale: bool) -> Theme {
    let own = THEMES[usize::from(dark)];
    let Some(from) = palette else { return Theme { stale, ..own } };
    let color = |value: &str, own: Color| rune::hex(value).unwrap_or(own);
    Theme {
        stale,
        bg: color(&from.bg, own.bg),
        side: color(&from.side, own.side),
        raised: color(&from.raised, own.raised),
        line: color(&from.line, own.line),
        text: color(&from.text, own.text),
        muted: color(&from.muted, own.muted),
        accent: color(&from.accent, own.accent),
        on_accent: color(&from.on_accent, own.on_accent),
        success: color(&from.success, own.success),
        warning: color(&from.warning, own.warning),
        error: color(&from.error, own.error),
        info: color(&from.info, own.info),
    }
}

impl Theme {
    pub fn role(&self, role: &str) -> Color {
        match role {
            _ if self.stale => self.muted,
            "success" => self.success,
            "warning" => self.warning,
            "error" => self.error,
            _ => self.muted,
        }
    }
}
