// Everything that opens in a window of its own: the menu's entries, the reasons
// behind "Needs Attention", and the search for everything.
import { Folder, File, Laptop } from 'lucide-preact';
import { useEffect, useRef, useState } from 'preact/hooks';

import { act, ask } from './core.js';
import { searching, useFileSearch } from './files.jsx';
import { t } from './i18n.js';
import { help } from './keys.js';
import { above, baseName, Button, Dialog, ID, Path, problems, SearchField } from './parts.jsx';
import { questions } from './questions.js';
import { search } from './search.js';
import { Settings } from './settings.jsx';

export function Dialogs({ dialog, close, ...props }) {
  if (!dialog) return null;
  const One = { problems: Problems, id: ShowID, logs: Logs, settings: Settings, advanced: Settings, keys: Keys,
    search: Everywhere, about: About }[dialog.name] ?? Question;
  return <One key={dialog.name} name={dialog.name} of={dialog.of} close={close} {...props} />;
}

function Problems({ state, close, openFolder }) {
  const folders = problems(state);
  return (
    <Dialog title={t('Needs Attention')} close={close} wide>
      {folders.length === 0 && <p class="empty">{t('All is well again.')}</p>}
      {folders.map((folder) => {
        // Many files often fail for one reason, which then names each file.
        const reasons = Map.groupBy(folder.errors, ({ path, error }) => error.replace(` ${folder.path}/${path}`, ''));
        return (
          <section class="problem" key={folder.id}>
            <header>
              <strong>{folder.label}</strong><span class="error">{t(folder.status.text)}</span>
              <Button onClick={() => { close(); openFolder(folder.id); }}>{t('Go to Folder')}</Button>
            </header>
            <small><Path path={folder.path} /></small>
            {folder.error && <p class="error">{t(folder.error)}</p>}
            {[...reasons].map(([reason, files]) => (
              <div key={reason}>
                <p class="error">{reason}</p>
                <ul>{files.map(({ path }) => <li key={path}>{path}</li>)}</ul>
              </div>
            ))}
            {folder.failed > folder.errors.length && <p>{t('And {n} more.', { n: folder.failed - folder.errors.length })}</p>}
          </section>
        );
      })}
    </Dialog>
  );
}

function ShowID({ state, close }) {
  const [picture, setPicture] = useState('');
  useEffect(() => { ask('qr').then(setPicture, () => {}); }, []);
  const { id, name } = state.self;
  return (
    <Dialog title={t('ID of {name}', { name })} close={close}>
      <p>{t('Enter this ID on the other device, or scan it with the phone.')}</p>
      {picture && <img class="qr" src={`data:image/png;base64,${picture}`} alt={t('QR code of the ID')} />}
      <ID id={id} />
    </Dialog>
  );
}

const family = [
  ['This App', 'docs/desktop/', 'Folders, devices and files in one window.'],
  ['TUI', 'docs/tui/', 'The same in your terminal, also over SSH.'],
  ['Web UI', 'docs/web/', 'In your browser, served by Syncthing itself.'],
  ['Plugins', 'docs/plugin/', 'Quick controls in the bar of your desktop.'],
];

function About({ state, close, setNotice }) {
  const open = (path) => act('open-page', { path }).then(setNotice);
  return (
    <Dialog title={t('Documentation & About')} close={close} actions={(
      <>
        <Button onClick={() => open('')}>{t('Website')}</Button>
        <Button onClick={() => open('docs/')}>{t('Documentation')}</Button>
        <Button title="docs.syncthing.net" onClick={() => act('open-docs').then(setNotice)}>{t('Syncthing Docs')}</Button>
      </>
    )}>
      <p>{t('Syncthing keeps your folders the same on all your devices, without a cloud. Syncshell shows what it is doing and brings its everyday controls within reach.')}</p>
      <p>{t('There is a Syncshell for each place you work in. All of them use the Syncthing you already have:')}</p>
      <dl class="family">
        {family.map(([name, path, text]) => (
          <div key={name}><dt><Button kind="link" title={t('Open its documentation')} onClick={() => open(path)}>{t(name)}</Button></dt><dd>{t(text)}</dd></div>
        ))}
      </dl>
      <small>{state.version === 'dev' ? t('Development version, MIT license.') : t('Version {version}, MIT license.', { version: state.version })}<br />{t('An independent project, not part of Syncthing.')}</small>
    </Dialog>
  );
}

const Keys = ({ close }) => (
  <Dialog title={t('Keybindings')} close={close} wide>
    <dl class="keys">{help.map(([keys, text]) => <div key={keys}><dt>{t(keys)}</dt><dd>{t(text)}</dd></div>)}</dl>
  </Dialog>
);

function Logs({ close }) {
  const [lines, setLines] = useState([]);
  const [error, setError] = useState('');
  const box = useRef();
  const atEnd = useRef(true);
  useEffect(() => {
    let since = '', timer, open = true;
    const poll = async () => {
      try {
        const more = (await ask('logs', { text: since })) ?? [];
        since = more.at(-1)?.when ?? since;
        if (open && more.length) setLines((old) => [...old, ...more].slice(-2000));
        setError('');
      } catch (failed) { setError(failed.message); }
      if (open) timer = setTimeout(poll, 2000);
    };
    poll();
    return () => { open = false; clearTimeout(timer); };
  }, []);
  // Follows the end unless the user scrolled up.
  useEffect(() => { if (atEnd.current) box.current.scrollTop = box.current.scrollHeight; }, [lines]);
  return (
    <Dialog title={t('Logs')} close={close} wide>
      {error && <p class="error">{t(error)}</p>}
      <pre class="log" ref={box} tabIndex={0} onScroll={({ target }) => {
        atEnd.current = target.scrollHeight - target.scrollTop - target.clientHeight < 20;
      }}>
        {lines.map((line) => `${line.when.slice(0, 19).replace('T', ' ')}  ${typeof line.level === 'string' ? `${line.level}  ` : ''}${line.message}`).join('\n')}
      </pre>
    </Dialog>
  );
}

// The safe answer is on the left and has the focus, as in all of Syncshell. The
// other button says what it does.
function Question({ name, of, close, run }) {
  const { title, text, safe = 'Cancel', action, does } = questions[name](of);
  return (
    <Dialog title={title} close={close} field actions={(
      <>
        <Button kind="half" autofocus onClick={close}>{t(safe)}</Button>
        <Button kind="half act" onClick={() => { close(); run(...does); }}>{t(action)}</Button>
      </>
    )}>
      {text.map((one) => <p key={one}>{one}</p>)}
    </Dialog>
  );
}

// Folders, devices and files in one list.
function Everywhere({ state, close, openFolder, openDevice, showFile }) {
  const [query, setQuery] = useState('');
  const [at, setAt] = useState(''); // its key, because new files move the others
  const { hits, waiting, error } = useFileSearch(query, state);
  const labels = Object.fromEntries(state.folders.map((one) => [one.id, one.label]));
  const some = query.trim() !== '';
  const list = [
    ...search(some ? state.folders : [], query, (one) => one.label).slice(0, 8)
      .map((one) => ({ key: `f${one.id}`, icon: Folder, name: one.label, more: one.path, go: () => openFolder(one.id) })),
    ...search(some ? [state.self, ...state.devices] : [], query, (one) => one.name).slice(0, 5)
      .map((one) => ({ key: `d${one.id}`, icon: Laptop, name: one.name, more: t('Device'), go: () => openDevice(one.id) })),
    ...hits.slice(0, 50).map((one) => ({
      key: `${one.folder}\n${one.path}`, icon: File, name: baseName(one.path),
      more: `${labels[one.folder]}/${above(one.path)}`, go: () => showFile(one.folder, one.path),
    })),
  ];
  // Nothing is chosen if it is gone, or Return would take another one.
  const chosen = at ? list.findIndex(({ key }) => key === at) : 0;
  const go = (one) => { close(); one.go(); };
  const [returned, setReturned] = useState(false); // before the search was done
  useEffect(() => {
    if (waiting) return;
    if (returned && list[chosen]) go(list[chosen]);
    setReturned(false);
    if (!at) setAt(list[0]?.key ?? '');
  }, [waiting, list[0]?.key]);
  const onKeyDown = (event) => {
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (step) setAt((list[chosen + step] ?? list[Math.max(0, chosen)])?.key ?? '');
    else if (event.key === 'Escape') close(); // WebKit keeps it for the field
    // Folders and devices are found at once, only files have to be waited for.
    else if (event.key === 'Enter' && waiting && list[chosen]?.icon !== Folder && list[chosen]?.icon !== Laptop) setReturned(true);
    else if (event.key === 'Enter' && list[chosen]) go(list[chosen]);
    else return;
    event.preventDefault();
  };
  return (
    <Dialog title={t('Search')} close={close} wide field>
      <SearchField label={t('Files, folders and devices')} value={query} first onKeyDown={onKeyDown}
        set={(text) => { setQuery(text); setAt(''); setReturned(false); }} />
      <div class="results" role="listbox" aria-label={t('Results')}>
        {list.map(({ icon: Icon, ...one }, index) => (
          <button key={one.key} class="result" role="option" tabIndex={-1} aria-selected={index === chosen} onClick={() => go(one)}
            ref={index === chosen ? (element) => element?.scrollIntoView({ block: 'nearest' }) : null}>
            <Icon size={16} /><span class="name">{one.name}</span><small class="name"><Path path={one.more} /></small>
          </button>
        ))}
        {waiting && <p class="empty">{t(searching)}</p>}
        {error && <p class="error">{t(error)}</p>}
        {some && !waiting && !error && list.length === 0 && <p class="empty">{t('Nothing like this.')}</p>}
      </div>
    </Dialog>
  );
}
