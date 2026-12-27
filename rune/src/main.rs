// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

//! The Rune front end. The Go core runs as a child process.

#![forbid(unsafe_code)]
// Without this, Windows opens a console next to the window.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod core;
mod theme;
mod view;

use std::collections::BTreeMap;

use rune::{App as Window, AppSpec, Key, KeyEvent, TextEdit, Tx};
use serde_json::{Value, json};

use crate::core::{Core, Message, Request, State};

#[derive(Clone, Copy, PartialEq)]
pub enum Page {
    Folders,
    Devices,
    Activity,
}

pub const PAGES: [(Page, &str); 3] =
    [(Page::Folders, "Folders"), (Page::Devices, "Devices"), (Page::Activity, "Activity")];

#[derive(Clone, Copy, PartialEq)]
pub enum Mode {
    Add,
    Edit,
    Remove,
}

/// What the right pane edits or asks. Its kind follows from the page.
pub struct Form {
    pub mode: Mode,
    pub id: String,
    pub offer: Option<Request>,
    pub name: TextEdit,
    /// The location of a new folder or the ID of a new device.
    pub target: TextEdit,
    pub target_edited: bool,
    /// Only what the user set, so it holds even if the sharing changes
    /// meanwhile: device, shared.
    pub choices: BTreeMap<String, bool>,
    /// The action that saves it. A double click must not add it twice.
    pub waiting: Option<String>,
}

pub struct App {
    core: Option<Core>,
    pub state: State,
    pub page: Page,
    pub folder: String,
    pub device: String,
    pub form: Option<Form>,
    pub notice: String,
}

impl App {
    fn new() -> App {
        App {
            core: None,
            state: State::default(),
            page: Page::Folders,
            folder: String::new(),
            device: String::new(),
            form: None,
            notice: String::new(),
        }
    }

    pub fn act(&mut self, action: &str, args: Value) {
        self.send(action, args);
    }

    /// Returns the ID that the result will carry.
    fn send(&mut self, action: &str, args: Value) -> Option<String> {
        self.notice.clear();
        self.core.as_mut().map(|core| core.act(action, args))
    }

    pub fn open(&mut self, page: Page) {
        self.page = page;
        self.form = None;
        self.notice.clear();
    }

    pub fn leave(&mut self) {
        if self.form.take().is_some() {
            self.notice.clear(); // an error goes with its form
        }
    }

    /// The IDs of the visible list, and the selected one.
    fn list(&self) -> (Vec<&str>, &str) {
        match self.page {
            Page::Folders => (self.state.folders.iter().map(|one| one.id.as_str()).collect(), &self.folder),
            Page::Devices => (self.state.devices.iter().map(|one| one.id.as_str()).collect(), &self.device),
            Page::Activity => (Vec::new(), ""),
        }
    }

    /// Index of the selected row.
    pub fn selected(&self) -> Option<usize> {
        let (ids, selected) = self.list();
        ids.iter().position(|id| *id == selected)
    }

    pub fn select(&mut self, id: String) {
        self.leave();
        if self.page == Page::Folders { self.folder = id } else { self.device = id }
    }

    pub fn show_form(&mut self, mode: Mode, id: &str, offer: Option<Request>, tx: &mut Tx) {
        let folders = self.page == Page::Folders;
        let name = match (&offer, folders) {
            (Some(offer), true) => offer.label.clone(),
            (Some(offer), false) => offer.device_name.clone(),
            (None, true) => self.state.folders.iter().find(|one| one.id == id).map(|one| one.label.clone()).unwrap_or_default(),
            (None, false) => self.state.devices.iter().find(|one| one.id == id).map(|one| one.name.clone()).unwrap_or_default(),
        };
        let target = match &offer {
            _ if folders => self.location(&name),
            Some(offer) => offer.device_id.clone(),
            None => String::new(),
        };
        let first = match mode {
            Mode::Remove => "cancel",
            Mode::Add if !folders && offer.is_none() => "target",
            _ => "name",
        };
        self.notice.clear();
        self.form = Some(Form {
            mode,
            id: id.to_owned(),
            offer,
            name: TextEdit::new(name),
            target: TextEdit::new(target),
            target_edited: false,
            choices: BTreeMap::new(),
            waiting: None,
        });
        tx.focus_when_shown(first, tx.by_keys());
    }

    fn location(&self, name: &str) -> String {
        format!("{}{}", self.state.folder_root, name.trim().replace(['/', '\\'], "_"))
    }

    pub fn name_changed(&mut self) {
        let Some(form) = &self.form else { return };
        if self.page == Page::Folders && !form.target_edited {
            let location = self.location(&form.name.text);
            self.form.as_mut().expect("checked above").target = TextEdit::new(location);
        }
    }

    /// Whether the open folder form shares with a device.
    pub fn shared(&self, form: &Form, device: &str) -> bool {
        form.choices.get(device).copied().unwrap_or_else(|| match &form.offer {
            Some(offer) => offer.device_id == device,
            None => self.state.folders.iter().any(|folder| {
                folder.id == form.id && folder.shares.iter().any(|share| share.id == device)
            }),
        })
    }

    pub fn ready(&self, form: &Form) -> bool {
        let filled = |edit: &TextEdit| !edit.text.trim().is_empty();
        let complete = match (self.page, form.mode) {
            (Page::Folders, Mode::Add) => filled(&form.name) && filled(&form.target),
            (Page::Devices, Mode::Add) => filled(&form.target),
            (_, Mode::Edit) => filled(&form.name),
            _ => true,
        };
        complete && self.state.connection.online
    }

    pub fn submit(&mut self) {
        let Some(form) = &self.form else { return };
        // The button stays enabled while it waits: a disabled one loses the
        // focus, and the next key would go elsewhere.
        if !self.ready(form) || form.waiting.is_some() {
            return;
        }
        let chosen = |shared: bool| -> Vec<&String> {
            form.choices.iter().filter(|(_, on)| **on == shared).map(|(id, _)| id).collect()
        };
        let members: Vec<_> = self.state.devices.iter().map(|one| &one.id).filter(|id| self.shared(form, id)).collect();
        let name = &form.name.text;
        let (action, args) = match (self.page, form.mode) {
            (Page::Folders, Mode::Add) => ("folder.add", json!({
                "id": form.offer.as_ref().map_or("", |offer| &offer.folder_id), "name": name,
                "path": form.target.text, "share": members,
            })),
            (Page::Folders, Mode::Edit) => ("folder.edit", json!({
                "id": form.id, "name": name,
                "share": chosen(true), "unshare": chosen(false),
            })),
            (Page::Folders, Mode::Remove) => ("folder.remove", json!({"id": form.id})),
            (_, Mode::Add) => ("device.add", json!({"id": form.target.text, "name": name})),
            (_, Mode::Edit) => ("device.rename", json!({"id": form.id, "name": name})),
            (_, Mode::Remove) => ("device.remove", json!({"id": form.id})),
        };
        let id = self.send(action, args);
        if let Some(form) = &mut self.form {
            form.waiting = id;
        }
    }

    fn receive(&mut self, message: Message) {
        match message {
            Message::State { state } => {
                self.state = *state;
                // The first row counts as chosen at once and stays so. New data
                // must never put another folder under the buttons, not even if
                // the chosen one goes.
                let first = |chosen: &mut String, id: Option<&String>| {
                    if let Some(id) = id.filter(|_| chosen.is_empty()) {
                        chosen.clone_from(id);
                    }
                };
                first(&mut self.folder, self.state.folders.first().map(|one| &one.id));
                first(&mut self.device, self.state.devices.first().map(|one| &one.id));
            }
            Message::Gone(reason) => {
                self.state.connection.online = false;
                self.notice = reason;
            }
            Message::Result { id, error } => {
                let mine = self.form.as_ref().is_some_and(|form| form.waiting.as_ref() == Some(&id));
                match error {
                    Some(error) => {
                        self.notice = error;
                        if let Some(form) = self.form.as_mut().filter(|_| mine) {
                            form.waiting = None;
                        }
                    }
                    None if mine => self.form = None,
                    None => {}
                }
            }
        }
    }
}

fn poll(app: &mut App, _: f64, _: &mut Tx) -> bool {
    let mut changed = false;
    while let Some(message) = app.core.as_ref().and_then(Core::next) {
        app.receive(message);
        changed = true;
    }
    changed
}

fn on_key(app: &mut App, event: &KeyEvent, tx: &mut Tx) -> bool {
    for (number, (page, _)) in ('1'..).zip(PAGES) {
        if event.is_command(number) {
            app.open(page);
            return true;
        }
    }
    match event.key {
        Key::Escape => app.leave(),
        // The list has its own arrow keys. On a button, they must not put
        // another folder under it or close a form.
        Key::Down | Key::Up if app.form.is_none() && !tx.focus_within("window") => tx.focus_next_in("rows", true),
        _ => return false,
    }
    true
}

fn main() {
    Window::new(AppSpec {
        min_size: Some((860.0, 480.0)),
        setup: Some(|app: &mut App, waker| app.core = Some(Core::start(move || waker()))),
        poll: Some(poll),
        on_key: Some(on_key),
        ..AppSpec::new("Syncshell-rune", (1080.0, 680.0), App::new, view::view)
    })
    .app_id("io.syncshell.desktop.rune")
    .run();
}
