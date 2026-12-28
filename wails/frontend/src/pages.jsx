// Activity, conflicts and notifications.
import { X } from 'lucide-preact';
import { useEffect, useState } from 'preact/hooks';

import { ask } from './core.js';
import { Button, IconButton, Path, problems, SearchField, State } from './parts.jsx';
import { search } from './search.js';

export function Activity({ state, setNotice }) {
  const [query, setQuery] = useState('');
  const [stored, setStored] = useState([]); // all that Syncthing still knows
  const [more, setMore] = useState(false);
  const searching = query.trim() !== '';
  useEffect(() => {
    if (searching || more) ask('changes').then(setStored, () => {});
  }, [searching || more, state.changes[0]?.key]);
  // A click opens the file, with Ctrl its folder. A directory opens itself.
  const openChange = (one, event) => ask('files.open', {
    id: one.folderID, path: event.ctrlKey || event.metaKey ? one.path.slice(0, Math.max(0, one.path.lastIndexOf('/'))) : one.path,
  }).catch((failed) => setNotice(failed.message));
  const changes = searching
    ? search(stored, query, (one) => `${one.path} ${one.folder} ${one.by} ${one.action.text}`).slice(0, 200)
    : more && stored.length ? stored : state.changes;
  return (
    <main class="activity">
      <h2>Activity</h2>
      <div class="finder"><SearchField label="Search recent changes" value={query} set={setQuery} /></div>
      {!searching && (
        <>
          <p class="now" role="status">
            <i class={`dot full ${state.connection.online ? state.now.role : ''}`} />
            {state.connection.online ? state.now.text : 'Not connected'}
          </p>
          {state.transfers.map((one) => (
            <div class="transfer" key={one.folder + one.path}>
              <Path path={one.path} /><small>{one.folder}</small><small>{one.text}</small>
              <progress max="100" value={one.percent} aria-label={`${one.percent}%`} />
            </div>
          ))}
        </>
      )}
      <div class="columns change" aria-hidden="true">
        <span>Change</span><span>Path</span><span>Folder</span><span>Device</span><span>Time</span>
      </div>
      {changes.length === 0 && (
        <p class="empty">{searching ? 'Nothing like this among the last 1,000 changes.' : state.loading ? 'Loading' : 'No changes since Syncthing started.'}</p>
      )}
      {changes.map((one) => (
        <div class="change" key={one.key}>
          <State status={one.action} />
          {one.gone ? <Path path={one.path} /> : (
            <Button kind="link name" aria-label={one.path} title={`${one.path}:\nClick: open\nCtrl with click: open its folder`}
              onClick={(event) => openChange(one, event)}><Path path={one.path} plain /></Button>
          )}
          <small>{one.folder}</small><small>{one.by}</small><small>{one.when}</small>
        </div>
      ))}
      {!searching && !more && changes.length >= 50 && <Button onClick={() => setMore(true)}>Show More</Button>}
      {!searching && more && <p class="empty">Syncthing remembers its last 1,000 changes, until it restarts.</p>}
    </main>
  );
}

export function Conflicts({ setDialog, setNotice }) {
  const [list, setList] = useState(null);
  const [query, setQuery] = useState('');
  const load = (question) => {
    setList(null);
    ask(question).then(setList, (failed) => { setList([]); setNotice(failed.message); });
  };
  useEffect(() => load('conflicts'), []);
  const openFile = (id, path) => ask('files.open', { id, path }).catch((failed) => setNotice(failed.message));
  const shown = search(list ?? [], query, (one) => `${one.label} ${one.path}`);
  const above = (path) => path.slice(0, Math.max(0, path.lastIndexOf('/')));
  return (
    <main class="activity">
      <header>
        <h2>Conflicts</h2>
        <Button disabled={!list} onClick={() => load('conflicts.recheck')}>Check Again</Button>
      </header>
      <div class="finder"><SearchField label="Search conflicts" value={query} set={setQuery} /></div>
      <p class="empty">Two devices changed the same file. Syncthing kept both: the newer one has the name, the other
        one lies beside it as a copy. Compare them, keep what you need and delete the rest in your file manager.</p>
      {!list && <p class="empty">Looking through all files. This can take a while.</p>}
      {list && shown.length === 0 && <p class="empty">{list.length ? 'No conflict like this.' : 'No conflicts.'}</p>}
      {shown.map((one) => (
        <article class="card calm" key={`${one.folder}\n${one.path}`}>
          <strong><Path path={one.path} /></strong>
          <small>{one.label}</small>
          <div class="copies">
            <span>Current file</span>
            {one.current
              ? <Button kind="link name" onClick={() => openFile(one.folder, one.current.path)}>{one.current.name}</Button>
              : <span class="warning">Missing</span>}
            <small>{one.current && `${one.current.size}, ${one.current.when}`}</small><span />
            {one.copies.map((copy) => (
              <>
                <span>Copy</span>
                <Button kind="link name" title={copy.name} onClick={() => openFile(one.folder, copy.path)}>{copy.name}</Button>
                <small>{copy.size}, {copy.when}</small>
                {one.current ? <span /> : (
                  <Button onClick={() => setDialog({ name: 'restoreCopy', of: { ...one, copy, done: () => load('conflicts') } })}>
                    Rename Back
                  </Button>
                )}
              </>
            ))}
          </div>
          <div class="actions">
            <Button onClick={() => openFile(one.folder, above(one.path))}>Open Folder</Button>
          </div>
        </article>
      ))}
    </main>
  );
}

// All that waits for the user, with one key each.
export function notifications(state) {
  return [
    ...state.requests.map((one) => ({ key: one.key, title: one.title, detail: one.detail, request: one })),
    ...problems(state).map((one) => ({
      key: `problem:${one.id}`, title: `${one.label}: ${one.status.text}`, error: true, problem: one,
      detail: (one.error || one.errors[0]?.error || '').replaceAll(`${one.path}/`, ''), // it is clear which folder
    })),
    ...state.notices.map((one) => ({ ...one, error: one.kind === 'error', notice: one })),
  ];
}

export function Notifications({ state, online, run, setDialog, accept }) {
  const cards = notifications(state);
  return (
    <main class="activity">
      <h2>Notifications</h2>
      {cards.length === 0 && <p class="empty">{state.loading ? 'Loading' : 'Nothing waits for you.'}</p>}
      {cards.map((card) => (
        <article class={card.error ? 'card bad' : 'card'} key={card.key}>
          <strong>{card.title}</strong>
          <small>{card.detail}{card.when && `, ${card.when}`}</small>
          <div class="actions">
            {card.request && (
              <>
                <Button kind="primary" disabled={!online} onClick={() => accept(card.request)}>
                  {card.request.kind === 'device' ? 'Add Device' : card.request.known ? 'Share' : 'Add'}
                </Button>
                <Button disabled={!online} title="It comes back when the device reconnects"
                  onClick={() => run('request.dismiss', { deviceID: card.request.deviceID, id: card.request.folderID })}>
                  Dismiss
                </Button>
                <Button disabled={!online} title="Syncthing will not ask again"
                  onClick={() => setDialog({ name: 'ignore', of: card.request })}>
                  Ignore
                </Button>
              </>
            )}
            {card.problem && <Button onClick={() => setDialog({ name: 'problems' })}>Show Files</Button>}
            {card.kind === 'restart' && <Button onClick={() => setDialog({ name: 'restart' })}>Restart</Button>}
            {card.kind === 'error' && <Button onClick={() => run('errors.clear')}>Dismiss All Errors</Button>}
          </div>
        </article>
      ))}
    </main>
  );
}

// New ones pop up small for a while. A click opens the page.
export function Toasts({ state, page, open }) {
  const [shown, setShown] = useState([]);
  const [seen] = useState(() => new Set());
  const cards = notifications(state);
  useEffect(() => {
    const fresh = cards.filter(({ key }) => !seen.has(key));
    seen.clear();
    cards.forEach(({ key }) => seen.add(key));
    if (fresh.length === 0) return;
    setShown((old) => [...old, ...fresh].slice(-3));
    setTimeout(() => setShown((old) => old.filter((one) => !fresh.includes(one))), 8000);
  }, [cards.map(({ key }) => key).join('\n')]);
  if (page === 'Notifications') return null;
  return (
    <div class="toasts" role="status">
      {shown.filter(({ key }) => cards.some((card) => card.key === key)).map((card) => (
        <div key={card.key} class={card.error ? 'toast bad' : 'toast'}>
          <button onClick={open} title={card.detail}><strong>{card.title}</strong><small>{card.detail}</small></button>
          <IconButton icon={X} label="Close" onClick={() => setShown((old) => old.filter((one) => one !== card))} />
        </div>
      ))}
    </div>
  );
}

