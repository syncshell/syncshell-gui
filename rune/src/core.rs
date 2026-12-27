// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MPL-2.0

//! The Go core as a child process. It ends by itself when this app ends,
//! because its input closes.

use std::io::{BufRead, BufReader, Write};
use std::process::{ChildStdin, Command, Stdio};
use std::sync::mpsc::{Receiver, channel};

use serde::Deserialize;
use serde_json::{Value, json};

use crate::theme::Palette;

const NAME: &str = if cfg!(windows) { "syncshell-desktop-core.exe" } else { "syncshell-desktop-core" };

/// Keeps Windows from opening a console for the core.
#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x0800_0000;

#[derive(Clone, Default, Deserialize)]
pub struct Status {
    pub text: String,
    pub role: String,
}

#[derive(Clone, Default, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct State {
    pub connection: Connection,
    pub first_start: FirstStart,
    #[serde(rename = "self")]
    pub own: Own,
    pub requests: Vec<Request>,
    pub folders: Vec<Folder>,
    pub devices: Vec<Device>,
    pub transfers: Vec<Transfer>,
    pub changes: Vec<Change>,
    pub folder_root: String,
    /// Nothing without Omarchy.
    pub theme: Option<Palette>,
}

#[derive(Clone, Default, Deserialize)]
pub struct Connection {
    pub online: bool,
    pub status: Status,
    pub error: String,
    #[serde(rename = "webURL")]
    pub web_url: String,
    pub down: String,
    pub up: String,
}

#[derive(Clone, Default, Deserialize)]
pub struct FirstStart {
    pub text: String,
    pub detail: String,
    pub installed: bool,
    pub starting: bool,
}

#[derive(Clone, Default, Deserialize)]
pub struct Own {
    pub id: String,
    pub name: String,
}

#[derive(Clone, Default, Deserialize)]
pub struct Request {
    pub key: String,
    pub kind: String,
    pub title: String,
    pub detail: String,
    #[serde(rename = "deviceID")]
    pub device_id: String,
    #[serde(rename = "deviceName")]
    pub device_name: String,
    #[serde(rename = "folderID")]
    pub folder_id: String,
    pub label: String,
    pub known: bool,
}

#[derive(Clone, Default, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Folder {
    pub id: String,
    pub label: String,
    pub path: String,
    #[serde(rename = "type")]
    pub kind: String,
    pub status: Status,
    pub percent: u8,
    pub paused: bool,
    pub size: String,
    pub need: String,
    pub error: String,
    pub errors: Vec<PathError>,
    pub last_scan: String,
    pub shares: Vec<Share>,
}

#[derive(Clone, Default, Deserialize)]
pub struct PathError {
    pub path: String,
    pub error: String,
}

#[derive(Clone, Default, Deserialize)]
pub struct Share {
    pub id: String,
    pub name: String,
    pub status: Status,
    pub percent: u8,
}

#[derive(Clone, Default, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Device {
    pub id: String,
    pub name: String,
    pub status: Status,
    pub percent: u8,
    pub paused: bool,
    pub need: String,
    pub last_seen: String,
    pub address: String,
    pub version: String,
    pub down: String,
    pub up: String,
    pub shares: Vec<Share>,
}

#[derive(Clone, Default, Deserialize)]
pub struct Transfer {
    pub folder: String,
    pub path: String,
    pub text: String,
    pub percent: u8,
}

#[derive(Clone, Default, Deserialize)]
pub struct Change {
    pub key: String,
    pub folder: String,
    pub path: String,
    pub action: Status,
    pub by: String,
    pub when: String,
}

#[derive(Deserialize)]
#[serde(tag = "type", rename_all = "lowercase")]
pub enum Message {
    State { state: Box<State> },
    Result { id: String, error: Option<String> },
    /// Never sent by the core: it stopped or sent something unreadable.
    #[serde(skip)]
    Gone(String),
}

pub struct Core {
    input: Option<ChildStdin>,
    output: Receiver<Message>,
    requests: u64,
}

impl Core {
    /// Starts the core that lies next to this program and passes it this
    /// program's arguments. `wake` runs after each message.
    pub fn start(wake: impl Fn() + Send + 'static) -> Core {
        let (send, output) = channel();
        let path = std::env::current_exe().map(|exe| exe.with_file_name(NAME));
        let child = path.and_then(|path| {
            let mut command = Command::new(path);
            #[cfg(windows)]
            std::os::windows::process::CommandExt::creation_flags(&mut command, CREATE_NO_WINDOW);
            command.args(std::env::args_os().skip(1)).stdin(Stdio::piped()).stdout(Stdio::piped()).spawn()
        });
        let mut child = match child {
            Ok(child) => child,
            Err(error) => {
                let _ = send.send(Message::Gone(format!("Could not start {NAME}: {error}")));
                wake();
                return Core { input: None, output, requests: 0 };
            }
        };
        let input = child.stdin.take();
        let lines = BufReader::new(child.stdout.take().expect("stdout is piped")).lines();
        std::thread::spawn(move || {
            for line in lines.map_while(Result::ok) {
                let message = serde_json::from_str(&line)
                    .unwrap_or_else(|error| Message::Gone(format!("Unreadable message from the core: {error}")));
                if send.send(message).is_err() {
                    break;
                }
                wake();
            }
            let _ = send.send(Message::Gone("The core stopped. Please restart Syncshell.".into()));
            wake();
            let _ = child.wait();
        });
        Core { input, output, requests: 0 }
    }

    pub fn next(&self) -> Option<Message> {
        self.output.try_recv().ok()
    }

    /// Sends an action and returns the ID its result will carry.
    pub fn act(&mut self, action: &str, args: Value) -> String {
        self.requests += 1;
        let id = self.requests.to_string();
        if let Some(input) = &mut self.input {
            // A failed write means the core is gone, which its reader reports.
            let _ = writeln!(input, "{}", json!({"id": id, "action": action, "args": args}));
        }
        id
    }
}
