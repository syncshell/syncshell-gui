import { ArrowDown, ArrowUp, ChevronLeft, ChevronRight, PanelLeft, Search, TextAlignStart } from 'lucide-preact';
import { render } from 'preact';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';

import tokens from '../../../design/tokens.json';
import { act, follow } from './core.js';
import { Dialogs } from './dialogs.jsx';
import { Divider } from './divider.jsx';
import { FileTree, useTree } from './files.jsx';
import { arrow, useKeys } from './keys.js';
import { usePlaces } from './places.js';
import { Details, List } from './lists.jsx';
import { Logo } from './logo.jsx';
import { Activity, Conflicts, Notifications, notifications, Toasts } from './pages.jsx';
import { Button, IconButton, onPress, problems, State } from './parts.jsx';
import { search } from './search.js';
import { Tips } from './tips.jsx';
import './style.css';

const css = (mode) =>
  Object.entries(tokens[mode]).map(([name, value]) => `--${name}:${value}`).join(';');
document.head.append(Object.assign(document.createElement('style'), {
  textContent: `:root{color-scheme:light dark;${css('light')}} @media(prefers-color-scheme:dark){:root{${css('dark')}}}`,
}));

// The web view's own menu, with Reload and the like, is only for copying text.
addEventListener('contextmenu', (event) => {
  if (!event.target.closest?.('input, dd, .log, .path')) event.preventDefault();
});

const pages = ['File Tree', 'Folders', 'Devices', 'Activity', 'Conflicts', 'Notifications'];

const itemsOf = (state, page) => {
  if (page === 'Folders') return state.folders;
  if (page !== 'Devices' || !state.self.id) return [];
  const { connection, self } = state;
  return [{ ...self, own: true, down: connection.down, up: connection.up, status: { text: 'This Device', role: 'muted' } }, ...state.devices];
};

function App() {
  const [state, setState] = useState(null);
  // selected: page -> { ids, last }
  const { page, selected, setSelected, visit, back, forward } = usePlaces('Folders', () => { setForm(null); setNotice(''); });
  const [queries, setQueries] = useState({}); // page -> text
  const [form, setForm] = useState(null); // what the right pane edits or asks
  const [dialog, setDialog] = useState(null);
  const [narrow, setNarrow] = useState(false); // the sidebar shows only its icons
  const [notice, setNotice] = useState('');
  const tree = useTree();

  useEffect(() => follow((next) =>
    setState((old) => (old && old.revision > next.revision ? old : next))), []);

  const theme = state?.theme;
  useLayoutEffect(() => {
    if (!theme) return;
    const { style } = document.documentElement;
    for (const [name, value] of Object.entries(theme)) style.setProperty(`--${name}`, value);
    style.colorScheme = theme.dark ? 'dark' : 'light';
  }, [JSON.stringify(theme)]);

  const open = (name, ids = selected) => { visit(name, ids); setForm(null); setNotice(''); };
  useEffect(() => setNotice(''), [form]); // an error goes with its form
  const all = state ? itemsOf(state, page) : [];
  const query = queries[page] ?? '';
  const items = search(all, query, (one) => (one.label ? `${one.label} ${one.short}` : one.name));
  // The first row counts as chosen at once and stays so. New data must never
  // put another folder under the buttons, not even if the chosen one goes.
  const { ids, last } = selected[page] ?? { ids: all.slice(0, 1).map(({ id }) => id), last: all[0]?.id };
  useEffect(() => { if (last && !selected[page]) setSelected({ ...selected, [page]: { ids, last } }); }, [page, last]);

  // Shift takes everything up to here, Ctrl one more or one less.
  const select = (id, event = {}) => {
    const order = items.map((one) => one.id);
    let next = [id];
    if (event.shiftKey && order.includes(last)) {
      const [from, to] = [order.indexOf(last), order.indexOf(id)].sort((a, b) => a - b);
      next = [...new Set([...ids, ...order.slice(from, to + 1)])];
    } else if (event.ctrlKey || event.metaKey) {
      next = ids.includes(id) ? ids.filter((one) => one !== id) : [...ids, id];
    }
    setSelected({ ...selected, [page]: { ids: next, last: id } });
    setForm(null);
  };
  const go = (name, id) => {
    open(name, { ...selected, [name]: { ids: [id], last: id } });
    setQueries({ ...queries, [name]: '' });
  };
  const openFolder = (id) => go('Folders', id);
  const openDevice = (id) => go('Devices', id);
  const openFile = (id, path) => {
    open('File Tree', page === 'Folders' ? { ...selected, Folders: { ids: [id], last: id } } : selected);
    tree.setShow({ id, path });
  };
  const openTree = (id) => openFile(id, '');

  useKeys({
    back, forward,
    step: (by) => !dialog && open(pages.at((pages.indexOf(page) + by) % pages.length)),
    search: () => {
      const field = document.querySelector(dialog ? 'dialog .search input' : 'main .search input, .list .search input');
      if (field) field.focus();
      else if (!dialog) setDialog({ name: 'search' });
    },
    showHelp: () => !dialog && setDialog({ name: 'keys' }),
  });
  useEffect(() => {
    const own = (event) => {
      if (dialog) return; // it has its own keys
      if (event.ctrlKey || event.metaKey) {
        if (pages[event.key - 1]) return open(pages[event.key - 1]);
        const action = { k: () => setDialog({ name: 'search' }), b: () => setNarrow(!narrow) }[event.key];
        if (action) { event.preventDefault(); return action(); }
      }
      if (event.altKey) {
        const step = { ArrowLeft: back, ArrowRight: forward }[event.key];
        if (step) event.preventDefault();
        return step?.();
      }
      if (event.key === 'Escape') return setForm(null);
      const inRows = event.target.closest('.rows');
      const turn = { PageDown: 1, PageUp: -1 }[event.key];
      if (turn && !inRows) { // the file tree has its own
        event.preventDefault();
        return document.querySelector('main').scrollBy(0, turn * innerHeight * 0.8);
      }
      // Only for the list, its search, or while nothing has the focus. On a
      // button, an arrow must not put another folder under it or close a form.
      const inSearch = event.target.closest('.find') && event.key !== 'Home' && event.key !== 'End';
      if (!inRows && !inSearch && (form || event.target !== document.body)) return;
      // The focus moves at once, but the state only with the next picture, which
      // is too late for a key that is held down.
      const at = event.target.dataset?.id ?? last;
      const index = items.findIndex(({ id }) => id === at);
      const end = items.length - 1;
      const to = { ArrowDown: index + 1, ArrowUp: index - 1, Home: 0, End: end,
        PageDown: Math.min(end, index + 8), PageUp: Math.max(0, index - 8) }[event.key];
      if (to === undefined) return;
      // From outside, an arrow only enters the list.
      const next = inRows || !event.key.startsWith('Arrow') ? items[to] : items[Math.max(0, index)];
      if (inRows) event.preventDefault(); // also at the ends
      if (!next) return;
      event.preventDefault();
      select(next.id, { shiftKey: event.shiftKey });
      document.querySelector(`.rows [data-id="${CSS.escape(next.id)}"]`)?.focus();
    };
    const onKey = (event) => { own(event); arrow(event); };
    addEventListener('keydown', onKey);
    return () => removeEventListener('keydown', onKey);
  });

  if (!state) return null;
  const online = state.connection.online;
  const first = state.firstStart;
  // Runs an action and returns whether it worked.
  const run = async (action, args, done) => {
    setNotice('');
    const error = await act(action, args);
    if (error) setNotice(error);
    else done?.();
    return !error;
  };
  const accept = (request) => {
    if (request.known) return run('folder.edit', { id: request.folderID, share: [request.deviceID] });
    open(request.kind === 'folder' ? 'Folders' : 'Devices');
    setForm({ kind: request.kind, add: true, request, key: request.key });
  };
  const shared = { state, online, run, setForm, setDialog, setNotice, openFolder, openDevice, openTree, openFile };
  const chosen = form?.add ? [] : ids;

  return (
    <div class={`app${online ? '' : ' stale'}${narrow ? ' narrow' : ''}`}>
      <Sidebar {...{ state, page, open, run, setDialog, narrow, setNarrow, back, forward }} />
      {first.text ? <FirstStart {...{ first, run }} />
        : page === 'File Tree' ? <FileTree {...shared} tree={tree} />
        : page === 'Activity' ? <Activity {...shared} />
        : page === 'Conflicts' ? <Conflicts {...shared} />
        : page === 'Notifications' ? <Notifications {...shared} accept={accept} />
        : (
          <>
            <List {...shared} {...{ page, items, chosen, last, select, query }}
              setQuery={(text) => setQueries({ ...queries, [page]: text })} />
            <main class="details">
              <Details {...shared} {...{ page, form }} items={all.filter(({ id }) => chosen.includes(id))} />
            </main>
          </>
        )}
      {(notice || (!online && !first.text)) && (
        <footer class="notice" role="alert">
          <p>{notice || offlineText(state)}</p>
          {notice && <Button onClick={() => setNotice('')}>Close</Button>}
        </footer>
      )}
      <Toasts state={state} page={page} open={() => open('Notifications')} />
      <Tips />
      <Dialogs dialog={dialog} close={() => setDialog(null)} {...shared} />
    </div>
  );
}

const FirstStart = ({ first, run }) => (
  <main class="first">
    <h2>{first.text}</h2>
    <p>{first.detail}</p>
    {first.installed && (
      <Button kind="primary" disabled={first.starting} onClick={() => run('start-syncthing')}>
        Start Syncthing
      </Button>
    )}
  </main>
);

const offlineText = ({ connection, self }) => {
  if (!connection.error) return 'Connecting to Syncthing';
  return `${connection.error}. ${self.id ? 'This is the last known state; trying' : 'Trying'} again.`;
};

const Rate = ({ icon: Icon, label, value, moving }) => (
  <div class={moving ? 'moving' : ''}><Icon size={14} strokeWidth={2.5} aria-hidden="true" /><span>{label}</span><span>{value}</span></div>
);

function Sidebar({ state, page, open, run, setDialog, narrow, setNarrow, back, forward }) {
  const { connection, self } = state;
  const waiting = notifications(state).length;
  const attention = problems(state).length > 0;
  return (
    <nav class="sidebar">
      {!narrow && <Divider name="sidebar" />}
      <div class="tools">
        <Menu setDialog={setDialog} online={connection.online} />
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
            ) : <Button kind={`status ${connection.status.role}`} title={connection.help}>{connection.status.text}</Button>}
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
function Menu({ setDialog, online }) {
  const [open, setOpen] = useState(false);
  const box = useRef();
  useEffect(() => {
    if (!open) return;
    box.current.querySelector('.menu button').focus();
    const close = (event) => { if (!box.current.contains(event.target)) setOpen(false); };
    addEventListener('mousedown', close);
    return () => removeEventListener('mousedown', close);
  }, [open]);
  const onKeyDown = (event) => {
    if (!open) return;
    if (event.key === 'Escape') setOpen(false);
    const entries = [...box.current.querySelectorAll('.menu button')];
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (step) entries.at((entries.indexOf(document.activeElement) + step) % entries.length).focus();
    if (step || event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); }
  };
  const entry = (label, name, always) => (
    <button role="menuitem" disabled={!online && !always} onClick={() => { setOpen(false); setDialog({ name }); }}>{label}</button>
  );
  return (
    <div class="holder" ref={box} onKeyDown={onKeyDown}>
      <IconButton icon={TextAlignStart} label="Menu" aria-expanded={open} onClick={() => setOpen(!open)} />
      {open && (
        <div class="menu" role="menu">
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
        </div>
      )}
    </div>
  );
}

render(<App />, document.body);
