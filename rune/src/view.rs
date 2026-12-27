// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

//! Everything on screen. Sizes follow wails/frontend/src/style.css.

use rune::{Align, Color, Cx, El, ScrollSpec, TextEdit, TextStyle, Tx, col, el, row, text, text_input};
use serde_json::json;

use crate::core::{Device, Folder, Request, Share, Status};
use crate::theme::{Theme, theme};
use crate::{App, Form, Mode, PAGES, Page};

const BODY: TextStyle = style(14.0, 400.0);
const STRONG: TextStyle = style(14.0, 600.0);
const STATE: TextStyle = style(13.0, 400.0);
const SMALL: TextStyle = style(12.0, 400.0);

const fn style(size: f32, weight: f32) -> TextStyle {
    let mut style = TextStyle::new(size, weight);
    style.line_height = size * 1.45;
    style
}

pub fn view(app: &App, cx: &mut Cx<App>) -> El {
    cx.press_on_return(); // as in every other Linux app, and in the Wails one
    let t = &theme(app.state.theme.as_ref(), cx.system_dark(), !app.state.connection.online);
    let mut panes = row().w_full().grow(1.0).min_h(0.0).child(sidebar(app, t));
    if !app.state.first_start.text.is_empty() {
        panes = panes.child(first_start(app, t));
    } else if app.page == Page::Activity {
        panes = panes.child(activity(app, t));
    } else {
        panes = panes.child(list(app, t)).child(
            scroll("details").grow(1.0).min_w(0.0).px(22.0).py(16.0).child(details(app, t)),
        );
    }
    let mut window = col().key("window").w_full().h_full().fill(t.bg).child(panes);
    if let Some(message) = message(app) {
        window = window.child(notice(app, message, t));
    }
    window
}

fn message(app: &App) -> Option<String> {
    let connection = &app.state.connection;
    if !app.notice.is_empty() {
        Some(app.notice.clone())
    } else if connection.online || !app.state.first_start.text.is_empty() {
        None
    } else if connection.error.is_empty() {
        Some("Connecting to Syncthing".into())
    } else {
let known = if app.state.own.id.is_empty() { "Trying" } else { "This is the last known state; trying" };
        Some(format!("{}. {known} again.", connection.error))
    }
}

fn notice(app: &App, message: String, t: &Theme) -> El {
    let bar = row().key("notice").role("alert").label(message.clone()).w_full().px(14.0).py(8.0).gap(12.0)
        .items_center().justify_between().fill(t.side).border_sides([1.0, 0.0, 0.0, 0.0], t.line)
        .child(say(message, BODY, t.error).wrap().shrink());
    if app.notice.is_empty() {
        return bar;
    }
    bar.child(button("Close", Look::Plain, true, t, |app, _| app.notice.clear()))
}

// Building blocks

fn say(words: impl Into<String>, style: TextStyle, color: Color) -> El {
    text(words.into()).font(style).color(color)
}

fn heading(words: &str, t: &Theme) -> El {
    say(words, style(17.0, 600.0), t.text).role("heading").wrap_anywhere()
}

fn section(words: &str, t: &Theme) -> El {
    say(words, style(13.0, 600.0), t.muted).role("heading").mt(22.0).mb(6.0)
}

fn state(status: &Status, t: &Theme) -> El {
    say(status.text.clone(), STATE, t.role(&status.role))
}

fn scroll(key: &'static str) -> El {
    col().key(key).min_h(0.0).scroll(ScrollSpec::default())
}

#[derive(Clone, Copy, PartialEq)]
enum Look {
    Plain,
    Primary,
    Danger,
    PrimaryDanger,
}

fn button(label: &str, look: Look, enabled: bool, t: &Theme, press: impl Fn(&mut App, &mut Tx) + 'static) -> El {
    let (fill, ink) = match look {
        Look::Plain => (t.raised, t.text),
        Look::Primary => (t.accent, t.on_accent),
        Look::Danger => (t.raised, t.error),
        Look::PrimaryDanger => (t.error, t.on_accent),
    };
    let face = row().key(label.to_lowercase().replace(' ', "-")).role("button").label(label).h(30.0).px(12.0).radius(6.0)
        .center().fill(fill).focusable(true).focus_ring(2.0, 1.0, t.accent).child(say(label, BODY, ink));
    if !enabled {
        // disabled() would pass the focus on, and the next key would hit
        // another control.
        return face.aria_disabled(true).opacity(0.45);
    }
    face.hover(t.text.alpha(0.08)).press(t.text.alpha(0.14)).on_press(press)
}

fn actions(buttons: impl IntoIterator<Item = El>) -> El {
    row().gap(8.0).flex_wrap().children(buttons)
}

fn progress(percent: u8, t: &Theme) -> El {
    el().key("progress").role("progressbar").label(format!("{percent}%")).w_full().h(4.0).radius(2.0).fill(t.raised)
        .child(el().key("done").w_frac(f32::from(percent) / 100.0).h(4.0).radius(2.0).fill(t.info))
}

fn busy(paused: bool, status: &Status, percent: u8) -> bool {
    !paused && status.role == "warning" && percent < 100
}

fn facts(rows: &[(&str, &str)], t: &Theme) -> El {
    col().w_full().gap(7.0).children(rows.iter().filter(|(_, value)| !value.is_empty()).map(|(name, value)| {
        row().key(name.to_string()).w_full()
            .child(say(*name, BODY, t.muted).w(120.0))
            .child(say(*value, BODY, t.text).grow(1.0).min_w(0.0).wrap_anywhere().selectable(true))
    }))
}

fn shares(title: &str, shares: &[Share], none: &str, t: &Theme) -> El {
    let mut list = col().w_full().child(section(title, t));
    if shares.is_empty() {
        list = list.child(say(none, BODY, t.muted));
    }
    for (index, share) in shares.iter().enumerate() {
        let line = if index + 1 < shares.len() || index == 0 { t.line } else { t.bg };
        let mut one = col().key(share.id.clone()).w_full().py(7.0).gap(4.0).border_sides([0.0, 0.0, 1.0, 0.0], line).child(
            row().w_full().gap(10.0).items_center()
                .child(say(share.name.clone(), BODY, t.text).grow(1.0).truncate())
                .child(state(&share.status, t)),
        );
        if busy(false, &share.status, share.percent) {
            one = one.child(progress(share.percent, t));
        }
        list = list.child(one);
    }
    list
}

// Panes

fn sidebar(app: &App, t: &Theme) -> El {
    let connection = &app.state.connection;
    let mut nav = col().w(190.0).h_full().px(10.0).py(14.0).gap(2.0).fill(t.side)
        .child(say("Syncshell-rune", style(16.0, 600.0), t.text).role("heading").px(10.0).pt(4.0).pb(14.0));
    for (page, name) in PAGES {
        let kind = match page {
            Page::Folders => "folder",
            Page::Devices => "device",
            Page::Activity => "",
        };
        let waiting = app.state.requests.iter().filter(|request| request.kind == kind).count();
        let label = if waiting > 0 { format!("{name} {waiting}") } else { name.to_owned() };
        let mut item = row().key(name).role("button").label(label).w_full().h(35.0).px(10.0).radius(6.0)
            .items_center().justify_between().focusable(true).focus_ring(2.0, 1.0, t.accent)
            .fill(if page == app.page { t.raised } else { t.side }).hover(t.text.alpha(0.06))
            .press_on_down().on_press(move |app: &mut App| app.open(page))
            .child(say(name, BODY, t.text));
        if waiting > 0 {
            item = item.child(row().h(18.0).px(7.0).radius(9.0).center().fill(t.accent)
                .child(say(waiting.to_string(), SMALL, t.on_accent)));
        }
        nav = nav.child(item);
    }
    let mut status = col().px(10.0).gap(4.0)
        .child(say(app.state.own.name.clone(), STRONG, t.text).truncate())
        .child(state(&connection.status, t));
    if connection.online {
        status = status.child(say(format!("Down {}", connection.down), SMALL, t.muted))
            .child(say(format!("Up {}", connection.up), SMALL, t.muted));
    }
    nav.child(el().grow(1.0)).child(status.child(
        button("Open Web UI", Look::Plain, !connection.web_url.is_empty(), t, |app, _| app.act("open-webui", json!({})))
            .w_full().mt(8.0),
    ))
}

fn list(app: &App, t: &Theme) -> El {
    let online = app.state.connection.online;
    let folders = app.page == Page::Folders;
    let (title, kind) = if folders { ("Folders", "folder") } else { ("Devices", "device") };
    let pane = col().key(title).w(320.0).h_full().border_sides([0.0, 1.0, 0.0, 0.0], t.line).child(
        row().w_full().padding(14.0).items_center().justify_between().child(heading(title, t))
            .child(button("Add", Look::Plain, online, t, |app, tx| app.show_form(Mode::Add, "", None, tx))),
    );
    // Many requests must not push the list out of the window.
    let mut both = scroll("both").w_full().grow(1.0).px(10.0).children(
        app.state.requests.iter().filter(|request| request.kind == kind).map(|one| request(one, online, t).mb(10.0)),
    );
    let chosen = (app.form.as_ref().is_none_or(|form| form.mode != Mode::Add)).then(|| app.selected()).flatten();
    let mut rows = col().key("rows").role("listbox").label(title).focus_group().focus_follows().w_full().py(2.0).mb(8.0);
    if folders {
        rows = rows.children(app.state.folders.iter().enumerate().map(|(index, one)| {
            let detail = if one.need.is_empty() { one.size.clone() } else { format!("{} missing", one.need) };
            list_row(&one.id, &one.label, &one.status, detail, one.paused, one.percent, chosen == Some(index), t)
        }));
    } else {
        rows = rows.children(app.state.devices.iter().enumerate().map(|(index, one)| {
            let detail = if one.need.is_empty() { format!("Seen {}", one.last_seen) } else { format!("{} missing", one.need) };
            list_row(&one.id, &one.name, &one.status, detail, one.paused, one.percent, chosen == Some(index), t)
        }));
    }
    if !app.state.own.id.is_empty() && app.list().0.is_empty() {
        rows = rows.child(say(format!("No {} yet.", title.to_lowercase()), BODY, t.muted).px(10.0));
    }
    both = both.child(rows);
    pane.child(both)
}

#[expect(clippy::too_many_arguments, reason = "one row, two kinds of data")]
fn list_row(id: &str, name: &str, status: &Status, detail: String, paused: bool, percent: u8, selected: bool, t: &Theme) -> El {
    let key = id.to_owned();
    let mut item = col().key(id.to_owned()).role("option").label(format!("{name} {} {detail}", status.text)).checked(selected).focus_selected(selected)
        .w_full().px(10.0).py(8.0).gap(1.0).radius(6.0).focusable(true).focus_ring(2.0, 0.0, t.accent)
        .fill(if selected { t.raised } else { t.bg }).hover(t.text.alpha(0.05))
        .press_on_down().on_press(move |app: &mut App| app.select(key.clone()))
        .child(row().w_full().gap(10.0).items_center()
            .child(say(name, BODY, t.text).grow(1.0).truncate()).child(state(status, t)))
        .child(say(detail, SMALL, t.muted));
    if busy(paused, status, percent) {
        item = item.child(progress(percent, t).mt(3.0));
    }
    item
}

fn request(one: &Request, online: bool, t: &Theme) -> El {
    let (accepted, dismissed) = (one.clone(), one.clone());
    let accept = button("Accept", Look::Primary, online, t, move |app, tx| {
        if accepted.known {
            app.act("folder.edit", json!({"id": accepted.folder_id, "share": [&accepted.device_id]}));
        } else {
            app.show_form(Mode::Add, "", Some(accepted.clone()), tx);
        }
    });
    let dismiss = button("Not Now", Look::Plain, online, t, move |app, _| {
        app.act("request.dismiss", json!({"deviceID": dismissed.device_id, "id": dismissed.folder_id}));
    });
    col().key(one.key.clone()).role("article").w_full().padding(12.0).gap(6.0).radius(8.0).border(1.0, t.accent)
        .child(say(one.title.clone(), STRONG, t.text).wrap_anywhere())
        .child(say(one.detail.clone(), SMALL, t.muted).wrap_anywhere())
        .child(actions([accept, dismiss.help("It comes back when the device reconnects")]))
}

fn details(app: &App, t: &Theme) -> El {
    if let Some(form) = &app.form {
        return match form.mode {
            Mode::Remove => remove(app, form, t),
            _ => edit(app, form, t),
        };
    }
    if app.state.own.id.is_empty() {
        return el(); // nothing is known yet
    }
    let selected = app.selected();
    let own = facts(&[("ID of this device", &app.state.own.id)], t);
    if app.page == Page::Folders {
        match selected.map(|index| &app.state.folders[index]) {
            Some(folder) => folder_details(app, folder, t),
            None if app.state.folders.is_empty() => say("Add a folder to start syncing.", BODY, t.muted),
            None => say("Choose a folder from the list.", BODY, t.muted),
        }
    } else {
        match selected.map(|index| &app.state.devices[index]) {
            Some(device) => device_details(app, device, t).child(own.mt(22.0)),
            None => {
                let none = app.state.devices.is_empty();
                let hint = if none { "Add a device to sync with it." } else { "Choose a device from the list." };
                col().w_full().child(say(hint, BODY, t.muted)).child(own)
            }
        }
    }
}

fn title(name: &str, status: &Status, t: &Theme) -> El {
    row().w_full().gap(12.0).items_baseline().child(heading(name, t).shrink()).child(state(status, t))
}

fn pause(app: &App, action: &'static str, id: &str, paused: bool, t: &Theme) -> El {
    let id = id.to_owned();
    button(if paused { "Resume" } else { "Pause" }, Look::Plain, app.state.connection.online, t, move |app, _| {
        app.act(action, json!({"id": id, "paused": !paused}));
    })
    .key("pause") // one button with two labels, or it would lose the focus
}

fn form_button(app: &App, label: &str, look: Look, mode: Mode, id: &str, t: &Theme) -> El {
    let id = id.to_owned();
    button(label, look, app.state.connection.online, t, move |app, tx| app.show_form(mode, &id, None, tx))
}

fn folder_details(app: &App, folder: &Folder, t: &Theme) -> El {
    let id = folder.id.clone();
    let rescan = button("Rescan", Look::Plain, app.state.connection.online && !folder.paused, t, move |app, _| {
        app.act("folder.rescan", json!({"id": id}));
    });
    let mut pane = col().key(folder.id.clone()).w_full().child(title(&folder.label, &folder.status, t)).child(
        actions([
            pause(app, "folder.pause", &folder.id, folder.paused, t),
            rescan,
            form_button(app, "Edit", Look::Plain, Mode::Edit, &folder.id, t),
            form_button(app, "Remove", Look::Danger, Mode::Remove, &folder.id, t),
        ])
        .mt(14.0).mb(14.0),
    );
    if !folder.error.is_empty() {
        pane = pane.child(say(folder.error.clone(), BODY, t.error).wrap_anywhere().mb(10.0));
    }
    pane = pane.child(facts(
        &[
            ("Location", &folder.path),
            ("Content", &folder.size),
            ("Missing here", &folder.need),
            ("Type", &folder.kind),
            ("Last scan", &folder.last_scan),
            ("Folder ID", &folder.id),
        ],
        t,
    ));
    if !folder.errors.is_empty() {
        pane = pane.child(section("Failed Items", t)).children(folder.errors.iter().map(|one| {
            col().key(one.path.clone()).w_full().mb(6.0)
                .child(say(one.path.clone(), BODY, t.text).wrap_anywhere())
                .child(say(one.error.clone(), SMALL, t.muted).wrap_anywhere())
        }));
    }
    pane.child(shares("Shared With", &folder.shares, "Only on this device.", t))
}

fn device_details(app: &App, device: &Device, t: &Theme) -> El {
    col().key(device.id.clone()).w_full().child(title(&device.name, &device.status, t))
        .child(
            actions([
                pause(app, "device.pause", &device.id, device.paused, t),
                form_button(app, "Rename", Look::Plain, Mode::Edit, &device.id, t),
                form_button(app, "Remove", Look::Danger, Mode::Remove, &device.id, t),
            ])
            .mt(14.0).mb(14.0),
        )
        .child(facts(
            &[
                ("Last seen", &device.last_seen),
                ("Missing there", &device.need),
                ("Address", &device.address),
                ("Download", &device.down),
                ("Upload", &device.up),
                ("Version", &device.version),
                ("Device ID", &device.id),
            ],
            t,
        ))
        .child(shares("Shared Folders", &device.shares, "No folders shared yet.", t))
}

fn gone(t: &Theme) -> El {
    say("It was removed in the meantime.", BODY, t.muted)
}

fn cancel(t: &Theme) -> El {
    button("Cancel", Look::Plain, true, t, |app, _| app.leave())
}

fn remove(app: &App, form: &Form, t: &Theme) -> El {
    let (name, consequence) = if app.page == Page::Folders {
        let Some(folder) = app.state.folders.iter().find(|one| one.id == form.id) else { return gone(t) };
        (&folder.label, format!("Syncthing stops syncing this folder. The files stay in {}.", folder.path))
    } else {
        let Some(device) = app.state.devices.iter().find(|one| one.id == form.id) else { return gone(t) };
        (&device.name, "This device stops syncing with it. Files on both devices stay.".to_owned())
    };
    col().key("remove-form").w_full().child(heading(&format!("Remove {name}?"), t))
        .child(say(consequence, BODY, t.text).wrap_anywhere())
        .child(actions([button("Remove", Look::PrimaryDanger, app.ready(form), t, |app, _| app.submit()), cancel(t)]).mt(14.0))
}

fn field(key: &'static str, label: &str, edit: &TextEdit, hint: &str, fixed: bool, t: &Theme) -> El {
    let input = text_input(edit, BODY).key(key).label(label).single_line().w_full().px(9.0).py(7.0).radius(6.0)
        .color(if fixed { t.muted } else { t.text }).fill(t.bg).border(1.0, t.line)
        .focus_ring(2.0, 0.0, t.accent).focus_ring_always().read_only(fixed)
        .on_edit(move |app: &mut App| {
            let form = app.form.as_mut().expect("the field belongs to the open form");
            if key == "name" { &mut form.name } else { &mut form.target }
        })
        .on_input_change(move |app: &mut App, _: &mut Tx| {
            if key == "name" {
                app.name_changed();
            } else if let Some(form) = &mut app.form {
                form.target_edited = true;
            }
        })
        .on_submit(|app: &mut App, _: &mut Tx| app.submit());
    let field = col().w_full().gap(4.0).child(say(label, BODY, t.text)).child(input);
    if hint.is_empty() { field } else { field.child(say(hint, SMALL, t.muted)) }
}

fn edit(app: &App, form: &Form, t: &Theme) -> El {
    let folders = app.page == Page::Folders;
    let adding = form.mode == Mode::Add;
    let noun = if folders { "Folder" } else { "Device" };
    let current = if folders {
        app.state.folders.iter().find(|one| one.id == form.id).map(|one| &one.label)
    } else {
        app.state.devices.iter().find(|one| one.id == form.id).map(|one| &one.name)
    };
    let title = match (current, &form.offer) {
        (Some(name), _) if folders => format!("Edit {name}"),
        (Some(name), _) => format!("Rename {name}"),
        (None, _) if !adding => return gone(t),
        (None, Some(_)) => format!("Accept {noun}"),
        (None, None) => format!("Add {noun}"),
    };
    let name = field("name", "Name", &form.name, "", false, t);
    let mut fields = col().key("edit-form").on_escape(|app: &mut App, _| app.leave())
        .w_full().max_w(460.0).gap(14.0).child(heading(&title, t));
    if folders {
        fields = fields.child(name);
        if adding {
            fields = fields.child(field("target", "Location", &form.target, "Created if it does not exist.", false, t));
        }
        let mut group = col().w_full().gap(6.0).child(say("Share With", BODY, t.text));
        if app.state.devices.is_empty() {
            group = group.child(say("No devices yet.", BODY, t.muted));
        }
        fields = fields.child(group.children(app.state.devices.iter().map(|device| {
            checkbox(&device.id, &device.name, app.shared(form, &device.id), t)
        })));
    } else {
        if adding {
            let hint = "Shown in Syncthing on the other device.";
            fields = fields.child(field("target", "Device ID", &form.target, hint, form.offer.is_some(), t));
        }
        fields = fields.child(name);
    }
    let save = button(if adding { "Add" } else { "Save" }, Look::Primary, app.ready(form), t, |app, _| app.submit());
    fields.child(actions([save, cancel(t)]))
}

fn checkbox(id: &str, label: &str, on: bool, t: &Theme) -> El {
    let device = id.to_owned();
    let mut mark = row().size(14.0, 14.0).radius(3.0).center().border(1.0, if on { t.accent } else { t.muted })
        .fill(if on { t.accent } else { t.bg });
    if on {
        mark = mark.child(say("✓", style(11.0, 700.0), t.on_accent));
    }
    row().key(id.to_owned()).role("checkbox").label(label).checked(on).gap(8.0).items_center().self_start()
        .radius(4.0).focusable(true).focus_ring(2.0, 2.0, t.accent)
        .on_press(move |app: &mut App| {
            let Some(form) = &mut app.form else { return };
            form.choices.insert(device.clone(), !on);
        })
        .child(mark).child(say(label, BODY, t.text).shrink().min_w(0.0).wrap_anywhere())
}

fn first_start(app: &App, t: &Theme) -> El {
    let first = &app.state.first_start;
    let mut pane = col().key("first").grow(1.0).min_w(0.0).padding(22.0).gap(10.0).center()
        .child(heading(&first.text, t).align(Align::Center))
        .child(say(first.detail.clone(), BODY, t.muted).wrap().align(Align::Center));
    if first.installed {
        pane = pane.child(
            button("Start Syncthing", Look::Primary, !first.starting, t, |app, _| app.act("start-syncthing", json!({})))
                .mt(10.0),
        );
    }
    pane
}

fn activity(app: &App, t: &Theme) -> El {
    let mut pane = scroll("activity").grow(1.0).min_w(0.0).px(22.0).py(16.0)
        .child(heading("Activity", t)).child(section("Downloading", t));
    if app.state.transfers.is_empty() {
        pane = pane.child(say("Nothing right now.", BODY, t.muted));
    }
    pane = pane.children(app.state.transfers.iter().map(|one| {
        col().key(format!("{} {}", one.folder, one.path)).w_full().gap(3.0).mb(10.0)
            .child(say(one.path.clone(), BODY, t.text).truncate())
            .child(say(format!("{}, {}", one.folder, one.text), SMALL, t.muted))
            .child(progress(one.percent, t))
    }));
    pane = pane.child(section("Recent Changes", t));
    if app.state.changes.is_empty() {
        pane = pane.child(say("No changes since Syncthing started.", BODY, t.muted));
    }
    pane.children(app.state.changes.iter().map(|one| {
        row().key(one.key.clone()).w_full().gap(10.0).py(6.0).items_baseline().border_sides([0.0, 0.0, 1.0, 0.0], t.line)
            .child(state(&one.action, t).w(70.0))
            .child(say(one.path.clone(), BODY, t.text).grow(1.0).truncate())
            .child(say(one.folder.clone(), SMALL, t.muted).w(140.0).truncate())
            .child(say(one.by.clone(), SMALL, t.muted).w(110.0).truncate())
            .child(say(one.when.clone(), SMALL, t.muted).w(90.0))
    }))
}
