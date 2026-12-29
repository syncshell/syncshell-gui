import { render } from 'preact';
import { useEffect, useLayoutEffect, useState } from 'preact/hooks';

import tokens from '../../../design/tokens.json';
import { act, ask, follow } from './core.js';
import { Dialogs } from './dialogs.jsx';
import { FileTree, useTree } from './files.jsx';
import { speak, t } from './i18n.js';
import { arrow, useKeys } from './keys.js';
import { Details, List } from './lists.jsx';
import { Activity, Conflicts, Notifications, Toasts } from './pages.jsx';
import { Button } from './parts.jsx';
import { usePlaces } from './places.js';
import { search } from './search.js';
import { pages, Sidebar } from './sidebar.jsx';
import { Tips } from './tips.jsx';
import './style.css';

const css = (mode) =>
  Object.entries(tokens[mode]).map(([name, value]) => `--${name}:${value}`).join(';');
document.head.append(Object.assign(document.createElement('style'), {
  textContent: `:root{color-scheme:light dark;${css('light')}} @media(prefers-color-scheme:dark){:root{${css('dark')}}}
    ${['light', 'dark'].map((mode) => `:root[data-look=${mode}]{color-scheme:${mode};${css(mode)}}`).join('')}`,
}));
// The window says it in its address, or it would first flash in the other one.
const look = (mode) => { document.documentElement.dataset.look = mode; };
look(location.search.slice(1));

// The web view's own menu, with Reload and the like, is only for copying text.
addEventListener('contextmenu', (event) => {
  if (!event.target.closest?.('input, dd, .log, .path')) event.preventDefault();
});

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
    if (!state) return;
    look(state.appearance);
    const { style } = document.documentElement;
    for (const name of Object.keys(tokens.light)) style.setProperty(`--${name}`, theme?.[name] ?? '');
    style.colorScheme = theme ? (theme.dark ? 'dark' : 'light') : '';
  }, [state?.appearance, JSON.stringify(theme)]);

  const [spoken, setSpoken] = useState(null);
  const wanted = state && [state.language, state.systemLanguages].join();
  useEffect(() => { if (state) speak(state.language, state.systemLanguages).then(() => setSpoken(wanted)); }, [wanted]);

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
  const showFile = (id, path) => {
    open('File Tree', page === 'Folders' ? { ...selected, Folders: { ids: [id], last: id } } : selected);
    tree.setShow({ id, path });
  };
  const openTree = (id) => showFile(id, '');
  // Opens a file in its app and a directory in the file browser.
  const openFile = (id, path, dir = false) => ask('files.open', { id, path, dir }).catch((failed) => setNotice(failed.message));

  useKeys({
    back: () => !dialog && back?.(),
    forward: () => !dialog && forward?.(),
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
      if (event.key === 'Escape') return event.defaultPrevented || setForm(null); // a search has used it
      const inRows = event.target.closest('.rows');
      const turn = { PageDown: 1, PageUp: -1 }[event.key];
      if (turn && !inRows) { // the file tree has its own
        event.preventDefault();
        return document.querySelector('main')?.scrollBy(0, turn * innerHeight * 0.8);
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

  if (!state || spoken === null) return null;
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
    const { known, password, folderID, deviceID, kind, key } = request;
    if (known && !password) return run('folder.edit', { id: folderID, share: [deviceID] });
    open(kind === 'folder' ? 'Folders' : 'Devices');
    setForm({ kind, add: !known, id: known ? folderID : undefined, request, key });
  };
  const shared = { state, online, run, setForm, setDialog, setNotice, openFolder, openDevice, openTree, openFile, showFile };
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
          <p>{t(notice) || offlineText(state)}</p>
          {notice && <Button onClick={() => setNotice('')}>{t('Close')}</Button>}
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
    <h2>{t(first.text)}</h2>
    <p>{t(first.detail)}</p>
    {first.installed && (
      <Button kind="primary" disabled={first.starting} onClick={() => run('start-syncthing')}>
        {t('Start Syncthing')}
      </Button>
    )}
  </main>
);

const offlineText = ({ connection, self }) => {
  if (!connection.error) return t('Connecting to Syncthing');
  return t(self.id ? '{error}. This is the last known state; trying again.' : '{error}. Trying again.', { error: connection.error });
};

render(<App />, document.body);
