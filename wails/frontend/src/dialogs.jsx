// Everything that opens in a window of its own: the menu's entries, the reasons
// behind "Needs Attention", and the search for everything.
import { ExternalLink, Folder, File, Laptop } from 'lucide-preact';
import { useEffect, useId, useRef, useState } from 'preact/hooks';

import { act, ask } from './core.js';
import { searching, useFileSearch } from './files.jsx';
import { help } from './keys.js';
import notes from './notes.json';
import { Button, Dialog, IconButton, ID, InfoTip, Path, problems, SearchField } from './parts.jsx';
import { questions } from './questions.js';
import { search } from './search.js';

export function Dialogs({ dialog, close, ...props }) {
  if (!dialog) return null;
  const One = { problems: Problems, id: ShowID, logs: Logs, settings: Settings, advanced: Settings, keys: Keys,
    search: Everywhere, about: About }[dialog.name] ?? Question;
  return <One key={dialog.name} name={dialog.name} of={dialog.of} close={close} {...props} />;
}

function Problems({ state, close, openFolder }) {
  const folders = problems(state);
  return (
    <Dialog title="Needs Attention" close={close} wide>
      {folders.length === 0 && <p class="empty">All is well again.</p>}
      {folders.map((folder) => {
        // Many files often fail for one reason, which then names each file.
        const reasons = Map.groupBy(folder.errors, ({ path, error }) => error.replace(` ${folder.path}/${path}`, ''));
        return (
          <section class="problem" key={folder.id}>
            <header>
              <strong>{folder.label}</strong><span class="error">{folder.status.text}</span>
              <Button onClick={() => { close(); openFolder(folder.id); }}>Go to Folder</Button>
            </header>
            <small><Path path={folder.path} /></small>
            {folder.error && <p class="error">{folder.error}</p>}
            {[...reasons].map(([reason, files]) => (
              <div key={reason}>
                <p class="error">{reason}</p>
                <ul>{files.map(({ path }) => <li key={path}>{path}</li>)}</ul>
              </div>
            ))}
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
    <Dialog title={`ID of ${name}`} close={close}>
      <p>Enter this ID on the other device, or scan it with the phone.</p>
      {picture && <img class="qr" src={`data:image/png;base64,${picture}`} alt="QR code of the ID" />}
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
    <Dialog title="Documentation & About" close={close} actions={(
      <>
        <Button onClick={() => open('')}>Website</Button>
        <Button onClick={() => open('docs/')}>Documentation</Button>
        <Button title="docs.syncthing.net" onClick={() => act('open-docs').then(setNotice)}>Syncthing Docs</Button>
      </>
    )}>
      <p>Syncthing keeps your folders the same on all your devices, without a cloud. Syncshell shows
        what it is doing and brings its everyday controls within reach.</p>
      <p>There is a Syncshell for each place you work in. All of them use the Syncthing you already have:</p>
      <dl class="family">
        {family.map(([name, path, text]) => (
          <div key={name}><dt><Button kind="link" title="Open its documentation" onClick={() => open(path)}>{name}</Button></dt><dd>{text}</dd></div>
        ))}
      </dl>
      <small>{state.version === 'dev' ? 'Development version' : `Version ${state.version}`}, MIT license.<br />An independent project, not part of Syncthing.</small>
    </Dialog>
  );
}

const Keys = ({ close }) => (
  <Dialog title="Keybindings" close={close} wide>
    <dl class="keys">{help.map(([keys, text]) => <div key={keys}><dt>{keys}</dt><dd>{text}</dd></div>)}</dl>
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
    <Dialog title="Logs" close={close} wide>
      {error && <p class="error">{error}</p>}
      <pre class="log" ref={box} tabIndex={0} onScroll={({ target }) => {
        atEnd.current = target.scrollHeight - target.scrollTop - target.clientHeight < 20;
      }}>
        {lines.map((line) => `${line.when.slice(0, 19).replace('T', ' ')}  ${line.level ?? ''}  ${line.message}`).join('\n')}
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
        <Button kind="half" autofocus onClick={close}>{safe}</Button>
        <Button kind="half act" onClick={() => { close(); run(...does); }}>{action}</Button>
      </>
    )}>
      {text.map((one) => <p key={one}>{one}</p>)}
    </Dialog>
  );
}

// Settings

const field = (path, label, type) => ({ path, label, type });
const settings = {
  General: [
    field('options.minHomeDiskFree.value', 'Minimum free disk space'),
    field('options.minHomeDiskFree.unit', 'Unit', ['%', 'kB', 'MB', 'GB', 'TB']),
    field('options.startBrowser', 'Open the Web UI when Syncthing starts'),
  ],
  Access: [ // to Syncthing's Web UI
    field('gui.user', 'User'), field('gui.password', 'Password'), field('gui.address', 'Listen address'),
    field('gui.useTLS', 'Use HTTPS'),
  ],
  Connections: [
    field('options.listenAddresses', 'Listen addresses'), field('options.globalAnnounceEnabled', 'Global discovery'),
    field('options.globalAnnounceServers', 'Global discovery servers'), field('options.localAnnounceEnabled', 'Local discovery'),
    field('options.natEnabled', 'NAT traversal'), field('options.relaysEnabled', 'Relaying'),
    field('options.maxRecvKbps', 'Incoming limit (KiB/s, 0 is none)'), field('options.maxSendKbps', 'Outgoing limit (KiB/s, 0 is none)'),
    field('options.limitBandwidthInLan', 'Limit in the local network, too'),
  ],
  // These two are of this app: what its buttons open.
  'Web UI': [{ ...field('app.webUI', 'Address of the Web UI'), empty: 'Type address of Web UI' }],
  TUI: [{ ...field('app.tui', 'Command to open a TUI'), normal: 'syncshell-tui',
    other: 'a path to a custom binary', empty: 'Type path to TUI' }],
};

// Every part of the configuration that can be changed on its own.
const partsOf = (config) => ({
  options: { label: 'Options', at: config.options },
  gui: { label: 'Web UI', at: config.gui },
  ldap: { label: 'LDAP', at: config.ldap },
  ...Object.fromEntries(config.folders.map((one) => [`folders/${encodeURIComponent(one.id)}`, { label: `Folder: ${one.label || one.id}`, at: one }])),
  ...Object.fromEntries(config.devices.map((one) => [`devices/${one.deviceID}`, { label: `Device: ${one.name || one.deviceID.slice(0, 7)}`, at: one }])),
  'defaults/folder': { label: 'New folders', at: config.defaults.folder },
  'defaults/device': { label: 'New devices', at: config.defaults.device },
});

const spaced = (key) => key.replace(/([a-z])([A-Z])|([A-Z])([A-Z][a-z])/g, '$1$3 $2$4').toLowerCase().replace(/^./, (letter) => letter.toUpperCase());
const simple = (value) => typeof value !== 'object' || (Array.isArray(value) && value.every((one) => typeof one !== 'object'));

function Settings({ name, state, close }) {
  const advanced = name === 'advanced';
  const [config, setConfig] = useState(null);
  const [changed, setChanged] = useState({}); // part -> key -> value
  const [tab, setTab] = useState(advanced ? 'options' : 'General');
  const [error, setError] = useState('');
  const [wrong, setWrong] = useState({}); // key -> why it does not work
  useEffect(() => { ask('config').then(setConfig, (failed) => setError(failed.message)); }, []);
  const parts = config ? { ...partsOf(config), ...(!advanced && { app: { at: { tui: state.tui, webUI: state.webUI } } }) } : {};
  const fields = !config ? [] : advanced
    ? Object.keys(parts[tab].at).filter((key) => simple(parts[tab].at[key])).sort().map((key) => ({ part: tab, key, label: spaced(key) }))
    : settings[tab].map((one) => {
      const [part, key, inner] = one.path.split('.');
      return { ...one, part, key, inner };
    });

  const read = ({ part, key, inner }) => {
    const value = changed[part]?.[key] ?? parts[part].at[key];
    return inner ? value[inner] : value;
  };
  const write = ({ part, key, inner }, value) => {
    const next = inner ? { ...(changed[part]?.[key] ?? parts[part].at[key]), [inner]: value } : value;
    setChanged({ ...changed, [part]: { ...changed[part], [key]: next } });
  };
  const save = async (event) => {
    event.preventDefault();
    for (const [id, values] of Object.entries(changed)) {
      const failed = await (id === 'app' ? act('app.settings', { values }) : act('config.patch', { id, values }));
      if (failed) return setError(failed);
    }
    close();
  };
  const count = Object.values(changed).reduce((sum, values) => sum + Object.keys(values).length, 0);

  return (
    <Dialog title={advanced ? 'Advanced' : 'Settings'} close={close} wide actions={(
      <>
        <Button onClick={close}>Cancel</Button>
        <Button type="submit" kind="primary" form="settings" disabled={count === 0 || Object.values(wrong).some(Boolean)}>Save</Button>
        {error && <p class="error" role="alert">{error}</p>}
      </>
    )}>
      {!config && !error && <p class="empty">Reading</p>}
      {config && (advanced ? (
        <>
          <p class="warning">Wrong values here can stop syncing. All of them are explained in
            the <Button kind="link" title="docs.syncthing.net" onClick={() => act('open-docs', { id: 'options' })}>Syncthing documentation</Button>.</p>
          <select aria-label="Part" value={tab} onChange={({ target }) => setTab(target.value)}>
            {Object.entries(parts).map(([key, { label }]) => <option key={key} value={key}>{label}</option>)}
          </select>
        </>
      ) : (
        <div class="tabs" role="tablist">
          {Object.keys(settings).map((one) => (
            <button key={one} role="tab" aria-selected={one === tab} onClick={() => setTab(one)}>{one}</button>
          ))}
        </div>
      ))}
      <form id="settings" onSubmit={save}>
        {tab === 'Web UI' && !advanced ? fields.map((one) => (
          <WhichWebUI key="webUI" of={one} own={state.connection.webURL} value={read(one)} set={(value) => write(one, value)}
            theme={read({ part: 'gui', key: 'theme' })} setTheme={(value) => write({ part: 'gui', key: 'theme' }, value)}
            setWrong={(why) => setWrong((old) => ({ ...old, webUI: why }))} />
        )) : fields.map((one) => (one.part === 'app' ? (
          <Opens key={one.key} of={one} value={read(one)} set={(value) => write(one, value)}
            setWrong={(why) => setWrong((old) => ({ ...old, [one.key]: why }))} />
        ) : (
          <Setting key={`${one.part}.${one.key}.${one.inner}`} of={one} value={read(one)} set={(value) => write(one, value)}
            edited={changed[one.part]?.[one.key] !== undefined} />
        )))}
      </form>
    </Dialog>
  );
}

// What a button of the app opens. It is checked while typing, so that nothing
// is saved that does not work. Empty turns the button off.
function Opens({ of, value, set, setWrong }) {
  const [result, setResult] = useState({ error: '', found: [] });
  useEffect(() => {
    let current = true;
    setWrong('Checking');
    const timer = setTimeout(() => ask('app.check', { id: of.key, text: value }).then((next) => {
      if (current) { setResult(next); setWrong(next.error); }
    }, (failed) => current && setWrong(failed.message)), 250);
    return () => { current = false; clearTimeout(timer); };
  }, [value]);
  const others = of.normal ? result.found.filter((one) => one && one !== value) : [];
  return (
    <div class="field">
      <label for="opens">{of.label}</label>
      <input id="opens" value={value} placeholder={of.empty} spellcheck={false} autocapitalize="off"
        aria-invalid={!!result.error} aria-describedby="opens-hint" onInput={({ target }) => set(target.value)} />
      {of.normal && <small id="opens-hint">Default: {of.normal}. Replace it with {of.other}.</small>}
      {result.error && <p class="error" role="alert">{result.error}</p>}
      {!value.trim() && <p class="warning">Without it, the button is off.</p>}
      {others.length > 0 && (
        <p class="found">Found here: {others.map((one) => <Button key={one} onClick={() => set(one)}>{one}</Button>)}</p>
      )}
    </div>
  );
}

// Syncthing serves one Web UI at its address, and its theme says which one. So
// this is a choice of themes, or the address of a Web UI from somewhere else.
function WhichWebUI({ of, own, value, set, theme, setTheme, setWrong }) {
  const [all, setAll] = useState({ known: [], directory: '' });
  const [elsewhere, setElsewhere] = useState(value !== own);
  useEffect(() => { ask('webuis').then(setAll, () => {}); }, []);
  const choose = (next) => {
    setElsewhere(next === '');
    setWrong('');
    if (next === '') return set(value === own ? '' : value);
    set(own);
    setTheme(next);
  };
  return (
    <>
      <div class="field">
        <div class="labeled"><label for="which">Web UI to open</label><InfoTip text={`Syncthing serves one Web UI at ${own}. The choice counts for every browser.

Your own one: put it into a directory of its own in ${all.directory || 'the GUI override directory of Syncthing'}, with an index.html, and restart Syncthing. Then it is in this list.

A Web UI that something else serves is opened by its address.`} /></div>
        <select id="which" value={elsewhere ? '' : theme} onChange={({ target }) => choose(target.value)}>
          {!all.known.some((one) => one.theme === theme) && <option value={theme}>{theme}</option>}
          {all.known.map((one) => <option key={one.theme} value={one.theme}>{one.label}</option>)}
          <option value="">Another one, by its address</option>
        </select>
        {!elsewhere && <small>Served by your Syncthing at {own}</small>}
      </div>
      {elsewhere && <Opens of={of} value={value} set={set} setWrong={setWrong} />}
    </>
  );
}

// What a setting does. In Advanced, also the way to its place in the
// documentation of Syncthing.
function Note({ of }) {
  const part = of.part.replace(/^(defaults\/)?(folder|device)s?(\/.*)?$/, '$2');
  const name = `${part}.${of.key}`;
  return (
    <>
      {notes[name] && of.inner !== 'unit' && <InfoTip text={notes[name]} />}
      {!of.path && <IconButton icon={ExternalLink} kind="icon tiny" label={`${of.label} in the Syncthing documentation`}
        onClick={() => act('open-docs', { id: name.toLowerCase() })} />}
    </>
  );
}

// The kind of field follows from the value.
function Setting({ of, value, set, edited }) {
  const secret = /password|apikey/i.test(of.key);
  const id = useId();
  if (typeof value === 'boolean') {
    return (
      <div class="labeled">
        <label class="check"><input type="checkbox" checked={value} onChange={({ target }) => set(target.checked)} />{of.label}</label>
        <Note of={of} />
      </div>
    );
  }
  return (
    <div class="field">
      <div class="labeled"><label for={id}>{of.label}</label><Note of={of} /></div>
      {of.type ? (
        <select id={id} value={value} onChange={({ target }) => set(target.value)}>
          {of.type.map((one) => <option key={one}>{one}</option>)}
        </select>
      ) : typeof value === 'number' ? (
        <input id={id} type="number" step="any" required value={value} onInput={({ target }) => set(Number(target.value))} />
      ) : Array.isArray(value) ? (
        <input id={id} value={value.join(', ')} onChange={({ target }) => {
          const list = target.value.split(',').map((one) => one.trim()).filter(Boolean);
          set(value.every((one) => typeof one === 'number') && value.length ? list.map(Number) : list);
        }} />
      ) : secret ? (
        <input id={id} type="password" autocomplete="off" value={edited ? value : ''} placeholder={value ? 'Set. Type to replace it' : 'Not set'}
          onInput={({ target }) => set(target.value)} />
      ) : <input id={id} value={value} spellcheck={false} onInput={({ target }) => set(target.value)} />}
    </div>
  );
}

// Folders, devices and files in one list.
function Everywhere({ state, close, openFolder, openDevice, openFile }) {
  const [query, setQuery] = useState('');
  const [at, setAt] = useState(0);
  const { hits, waiting } = useFileSearch(query);
  const labels = Object.fromEntries(state.folders.map((one) => [one.id, one.label]));
  const some = query.trim() !== '';
  const list = [
    ...search(some ? state.folders : [], query, (one) => one.label).slice(0, 8)
      .map((one) => ({ key: `f${one.id}`, icon: Folder, name: one.label, more: one.path, go: () => openFolder(one.id) })),
    ...search(some ? [state.self, ...state.devices] : [], query, (one) => one.name).slice(0, 5)
      .map((one) => ({ key: `d${one.id}`, icon: Laptop, name: one.name, more: 'Device', go: () => openDevice(one.id) })),
    ...hits.slice(0, 50).map((one) => ({
      key: `${one.folder}\n${one.path}`, icon: File, name: one.path.slice(one.path.lastIndexOf('/') + 1),
      more: `${labels[one.folder]}/${one.path.slice(0, Math.max(0, one.path.lastIndexOf('/')))}`, go: () => openFile(one.folder, one.path),
    })),
  ];
  const chosen = Math.min(at, list.length - 1);
  const go = (one) => { close(); one.go(); };
  const onKeyDown = (event) => {
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (step) setAt(Math.max(0, Math.min(list.length - 1, chosen + step)));
    else if (event.key === 'Enter' && list[chosen]) go(list[chosen]);
    else return;
    event.preventDefault();
  };
  return (
    <Dialog title="Search" close={close} wide field>
      <SearchField label="Files, folders and devices" value={query} first onKeyDown={onKeyDown}
        set={(text) => { setQuery(text); setAt(0); }} />
      <div class="results" role="listbox" aria-label="Results">
        {list.map(({ icon: Icon, ...one }, index) => (
          <button key={one.key} class="result" role="option" tabIndex={-1} aria-selected={index === chosen} onClick={() => go(one)}
            ref={index === chosen ? (element) => element?.scrollIntoView({ block: 'nearest' }) : null}>
            <Icon size={16} /><span class="name">{one.name}</span><small class="name"><Path path={one.more} /></small>
          </button>
        ))}
        {waiting && <p class="empty">{searching}</p>}
        {some && !waiting && list.length === 0 && <p class="empty">Nothing like this.</p>}
      </div>
    </Dialog>
  );
}
