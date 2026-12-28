// The left column: the pages, the menu, and what this computer is doing.
import { ArrowDown, ArrowUp, ChevronLeft, ChevronRight, PanelLeft, Search, TextAlignStart } from 'lucide-preact';
import { useState } from 'preact/hooks';

import { Divider } from './divider.jsx';
import { Logo } from './logo.jsx';
import { notifications } from './pages.jsx';
import { Button, IconButton, Menu, onPress, problems } from './parts.jsx';

export const pages = ['File Tree', 'Folders', 'Devices', 'Activity', 'Conflicts', 'Notifications'];

const Rate = ({ icon: Icon, label, value, moving }) => (
  <div class={moving ? 'moving' : ''}><Icon size={14} strokeWidth={2.5} aria-hidden="true" /><span>{label}</span><span>{value}</span></div>
);

export function Sidebar({ state, page, open, run, setDialog, narrow, setNarrow, back, forward }) {
  const { connection, self } = state;
  const waiting = notifications(state).length;
  const attention = problems(state).length > 0;
  return (
    <nav class="sidebar">
      {!narrow && <Divider name="sidebar" />}
      <div class="tools">
        <MainMenu setDialog={setDialog} online={connection.online} />
        <IconButton icon={PanelLeft} label={narrow ? 'Show the sidebar (Ctrl+B)' : 'Hide the sidebar (Ctrl+B)'}
          onClick={() => setNarrow(!narrow)} />
        <IconButton icon={Search} label="Search everything (Ctrl+K)" onClick={() => setDialog({ name: 'search' })} />
        <span class="steps">
          <IconButton icon={ChevronLeft} label="Back (Alt+Left)" disabled={!back} onClick={back} />
          <IconButton icon={ChevronRight} label="Forward (Alt+Right)" disabled={!forward} onClick={forward} />
        </span>
      </div>
      {!narrow && (
        <>
          <Logo moving={connection.online && (connection.receiving || connection.sending)} />
          <small class={connection.online ? 'rates' : 'rates gone'}>
            <Rate icon={ArrowDown} label="Down" value={connection.down} moving={connection.receiving} />
            <Rate icon={ArrowUp} label="Up" value={connection.up} moving={connection.sending} />
          </small>
          <hr />
          {pages.map((name) => (
            <>
              {name === 'Notifications' && <hr />}
              <button key={name} class="nav" aria-current={name === page} {...onPress(() => open(name))}>
                <span>{name}</span>
                {name === 'Notifications' && waiting > 0 && <span class="badge">{waiting}</span>}
              </button>
            </>
          ))}
          <div class="connection">
            <div class="this">
              <h2 class="name" title={self.name}>{self.name}</h2>
              <small title={self.help}>{self.size}</small>
            </div>
            {connection.online && self.uptime && (
              <small class="this uptime" title="How long Syncthing has been running"><span>Uptime</span><span>{self.uptime}</span></small>
            )}
            {attention ? (
              <Button kind="status error" title="Show what is wrong" onClick={() => setDialog({ name: 'problems' })}>
                {connection.status.text}
              </Button>
            ) : <Button kind={`status ${connection.status.role}`} title={connection.help || connection.error}>{connection.status.text}</Button>}
            <Button disabled={!state.webUI} title={state.webUI || 'Set an address in Settings, Web UI'}
              onClick={() => run('open-webui')}>Open Web UI</Button>
            <Button disabled={!state.tui} title={state.tui || 'Set a path in Settings, TUI'}
              onClick={() => run('open-tui')}>Open TUI</Button>
          </div>
        </>
      )}
    </nav>
  );
}

// The menu of Syncshell Web.
function MainMenu({ setDialog, online }) {
  const [open, setOpen] = useState(false);
  const entry = (label, name, always) => (
    <button role="menuitem" disabled={!online && !always} onClick={() => { setOpen(false); setDialog({ name }); }}>{label}</button>
  );
  return (
    <div class="holder">
      <IconButton icon={TextAlignStart} label="Menu" aria-expanded={open} onClick={() => setOpen(!open)}
        onMouseDown={(event) => open && event.stopPropagation()} />
      {open && (
        <Menu close={() => setOpen(false)}>
          {entry('Settings', 'settings')}
          {entry('Advanced', 'advanced')}
          {entry('Show ID', 'id')}
          {entry('Logs', 'logs')}
          {entry('Keybindings', 'keys')}
          <hr />
          {entry('Restart', 'restart')}
          {entry('Shut Down', 'shutdown')}
          <hr />
          {entry('Documentation & About', 'about', true)}
        </Menu>
      )}
    </div>
  );
}
