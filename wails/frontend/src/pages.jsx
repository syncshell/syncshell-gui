// Activity, conflicts and notifications.
import { X } from 'lucide-preact';
import { useEffect, useState } from 'preact/hooks';

import { ask } from './core.js';
import { news } from './files.jsx';
import { t } from './i18n.js';
import { above, Button, does, IconButton, Path, problems, SearchField, State } from './parts.jsx';
import { search } from './search.js';

export function Activity({ state, openFile }) {
  const [query, setQuery] = useState('');
  const [stored, setStored] = useState([]); // all that Syncthing still knows
  const [more, setMore] = useState(false);
  // Of hundreds of small files, most only wait. Those that move come first.
  const [all, setAll] = useState(false);
  const moving = state.transfers.toSorted((a, b) => (b.percent > 0) - (a.percent > 0));
  const searching = query.trim() !== '';
  useEffect(() => {
    if (searching || more) ask('changes').then(setStored, () => {});
  }, [searching || more, state.changes[0]?.key]);
  // A click opens the file, with Ctrl its folder. A directory opens itself.
  const openChange = (one, event) => (event.ctrlKey || event.metaKey ? openFile(one.folderID, above(one.path), true) : openFile(one.folderID, one.path));
  const changes = searching
    ? search(stored, query, (one) => `${one.path} ${one.folder} ${one.by} ${t(one.action.text)}`).slice(0, 200)
    : more && stored.length ? stored : state.changes;
  return (
    <main class="activity">
      <h2>{t('Activity')}</h2>
      <div class="finder"><SearchField label={t('Search recent changes')} value={query} set={setQuery} /></div>
      {!searching && (
        <>
          <p class="now" role="status">
            <i class={`dot full ${state.connection.online ? state.now.role : ''}`} />
            {t(state.connection.online ? state.now.text : 'Not connected')}
          </p>
          {moving.slice(0, all ? undefined : 10).map((one) => (
            <div class="transfer" key={`${one.folderID}\n${one.path}`}>
              <Path path={one.path} /><small>{one.folder}</small><small>{t(one.text)}</small>
              <progress max="100" value={one.percent} aria-label={`${one.percent}%`} />
            </div>
          ))}
          {!all && moving.length > 10 && <Button onClick={() => setAll(true)}>{t('Show More')}</Button>}
        </>
      )}
      <div class="columns change" aria-hidden="true">
        <span>{t('Change')}</span><span>{t('Path')}</span><span>{t('Folder')}</span><span>{t('Device')}</span><span>{t('Time')}</span>
      </div>
      {changes.length === 0 && (
        <p class="empty">{t(searching ? 'Nothing like this among the last 1,000 changes.' : state.loading ? 'Loading' : 'No changes since Syncthing started.')}</p>
      )}
      {changes.map((one) => (
        <div class="change" key={one.key}>
          <State status={one.action} />
          {one.gone ? <Path path={one.path} /> : (
            <Button kind="link name" aria-label={one.path} title={does(one.path, 'Click: open', 'Ctrl with click: open its folder')}
              onClick={(event) => openChange(one, event)}><Path path={one.path} plain /></Button>
          )}
          <small>{one.folder}</small><small>{one.by}</small><small>{t(one.when)}</small>
        </div>
      ))}
      {!searching && !more && changes.length >= 50 && <Button onClick={() => setMore(true)}>{t('Show More')}</Button>}
      {!searching && more && <p class="empty">{t('Syncthing remembers its last 1,000 changes, until it restarts.')}</p>}
    </main>
  );
}

export function Conflicts({ state, setDialog, openFile }) {
  const [list, setList] = useState(null);
  const [query, setQuery] = useState('');
  const [failed, setFailed] = useState('');
  const read = (question) => ask(question).then((all) => { setList(all); setFailed(''); }, ({ message }) => setFailed(message));
  const load = (question) => { setList(null); read(question); };
  useEffect(() => { read('conflicts'); }, [news(state)]);
  const shown = search(list ?? [], query, (one) => `${one.label} ${one.path}`);
  return (
    <main class="activity">
      <header>
        <h2>{t('Conflicts')}</h2>
        <Button disabled={!list && !failed} onClick={() => load('conflicts.recheck')}>{t('Check Again')}</Button>
      </header>
      <div class="finder"><SearchField label={t('Search conflicts')} value={query} set={setQuery} /></div>
      <p class="empty">{t('Two devices changed the same file. Syncthing kept both: the newer one has the name, the other one lies beside it as a copy. Compare them, keep what you need and delete the rest in your file manager.')}</p>
      {failed && <p class="error" role="alert">{t(failed)}</p>}
      {!list && !failed && <p class="empty">{t('Looking through all files. This can take a while.')}</p>}
      {list && !failed && shown.length === 0 && <p class="empty">{t(list.length ? 'No conflict like this.' : 'No conflicts.')}</p>}
      {shown.map((one) => (
        <article class="card calm" key={`${one.folder}\n${one.path}`}>
          <strong><Path path={one.path} /></strong>
          <small>{one.label}</small>
          <div class="copies">
            <span>{t('Current file')}</span>
            {one.current
              ? <Button kind="link name" onClick={() => openFile(one.folder, one.current.path)}>{one.current.name}</Button>
              : <span class="warning">{t('Missing')}</span>}
            <small>{one.current && `${t(one.current.size)}, ${t(one.current.when)}`}</small><span />
            {one.copies.map((copy) => (
              <>
                <span>{t('Copy')}</span>
                <Button kind="link name" title={copy.name} onClick={() => openFile(one.folder, copy.path)}>{copy.name}</Button>
                <small>{t(copy.size)}, {t(copy.when)}</small>
                {one.current ? <span /> : (
                  <Button onClick={() => setDialog({ name: 'restoreCopy', of: { ...one, copy, done: () => load('conflicts') } })}>
                    {t('Rename Back')}
                  </Button>
                )}
              </>
            ))}
          </div>
          <div class="actions">
            <Button onClick={() => openFile(one.folder, above(one.path), true)}>{t('Open Folder')}</Button>
          </div>
        </article>
      ))}
    </main>
  );
}

// All that waits for the user, with one key each.
export function notifications(state) {
  return [
    ...state.requests.map((one) => ({ key: one.key, title: t(one.title), detail: t(one.detail), request: one })),
    ...problems(state).map((one) => ({
      key: `problem:${one.id}`, title: `${one.label}: ${t(one.status.text)}`, error: true, problem: one,
      detail: t(one.error || one.errors[0]?.error || '').replaceAll(`${one.path}/`, ''), // it is clear which folder
    })),
    ...state.notices.map((one) => ({ ...one, title: t(one.title), detail: t(one.detail), error: one.kind === 'error', notice: one })),
  ];
}

export function Notifications({ state, online, run, setDialog, accept }) {
  const cards = notifications(state);
  return (
    <main class="activity">
      <h2>{t('Notifications')}</h2>
      {cards.length === 0 && <p class="empty">{t(state.loading ? 'Loading' : 'Nothing waits for you.')}</p>}
      {cards.map((card) => (
        <article class={card.error ? 'card bad' : 'card'} key={card.key}>
          <strong>{card.title}</strong>
          <small>{card.detail}{card.when && `, ${t(card.when)}`}</small>
          <div class="actions">
            {card.request && (
              <>
                <Button kind="primary" disabled={!online} onClick={() => accept(card.request)}>
                  {t(card.request.kind === 'device' ? 'Add Device' : card.request.known ? 'Share' : 'Add')}
                </Button>
                <Button disabled={!online} title={t('It comes back when the device reconnects')}
                  onClick={() => run('request.dismiss', { deviceID: card.request.deviceID, id: card.request.folderID })}>
                  {t('Dismiss')}
                </Button>
                <Button disabled={!online} title={t('Syncthing will not ask again')}
                  onClick={() => setDialog({ name: 'ignore', of: card.request })}>
                  {t('Ignore')}
                </Button>
              </>
            )}
            {card.problem && <Button onClick={() => setDialog({ name: 'problems' })}>{t('Show Files')}</Button>}
            {card.kind === 'restart' && <Button onClick={() => setDialog({ name: 'restart' })}>{t('Restart')}</Button>}
            {card.kind === 'error' && <Button onClick={() => run('errors.clear')}>{t('Dismiss All Errors')}</Button>}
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
          <IconButton icon={X} label={t('Close')} onClick={() => setShown((old) => old.filter((one) => one !== card))} />
        </div>
      ))}
    </div>
  );
}

