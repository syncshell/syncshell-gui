// Settings and Advanced: values of Syncthing's configuration, and what the
// buttons of this app open.
import { ExternalLink } from 'lucide-preact';
import { useEffect, useId, useRef, useState } from 'preact/hooks';

import { act, ask } from './core.js';
import { checked, languages, rich, t } from './i18n.js';
import notes from './notes.json';
import { Button, Dialog, IconButton, InfoTip } from './parts.jsx';

const field = (path, label, type) => ({ path, label, type });
const settings = {
  General: [
    field('app.language', 'Language', ['', ...Object.keys(languages)]),
    field('app.appearance', 'Appearance', ['', 'light', 'dark']),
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
  TUI: [{ ...field('app.tui', 'Command to open a TUI'), normal: 'syncshell-tui', empty: 'Type path to TUI' }],
};

// The tabs where these settings are. The theme is the choice of the Web UI.
const places = (part, keys) => [...new Set(keys.map((key) => (part === 'gui' && key === 'theme' ? 'Web UI'
  : Object.keys(settings).find((tab) => settings[tab].some(({ path }) => `${path}.`.startsWith(`${part}.${key}.`))))))];

// Every part of the configuration that can be changed on its own.
const partsOf = (config) => ({
  options: { label: t('Options'), at: config.options },
  gui: { label: 'Web UI', at: config.gui },
  ldap: { label: 'LDAP', at: config.ldap },
  ...Object.fromEntries(config.folders.map((one) => [`folders/${encodeURIComponent(one.id)}`, { label: t('Folder: {name}', { name: one.label || one.id }), at: one }])),
  ...Object.fromEntries(config.devices.map((one) => [`devices/${one.deviceID}`, { label: t('Device: {name}', { name: one.name || one.deviceID.slice(0, 7) }), at: one }])),
  'defaults/folder': { label: t('New folders'), at: config.defaults.folder },
  'defaults/device': { label: t('New devices'), at: config.defaults.device },
});

const spaced = (key) => key.replace(/([a-z])([A-Z])|([A-Z])([A-Z][a-z])/g, '$1$3 $2$4').toLowerCase().replace(/^./, (letter) => letter.toUpperCase());
const simple = (value) => typeof value !== 'object' || (Array.isArray(value) && value.every((one) => typeof one !== 'object'));

export function Settings({ name, state, close, setNotice }) {
  const advanced = name === 'advanced';
  const [config, setConfig] = useState(null);
  const [changed, setChanged] = useState({}); // part -> key -> value
  const [tab, setTab] = useState(advanced ? 'options' : 'General');
  const [error, setError] = useState('');
  const [wrong, setWrong] = useState(''); // why the one field that is checked does not work
  useEffect(() => { ask('config').then(setConfig, (failed) => setError(failed.message)); }, []);
  const parts = config ? { ...partsOf(config), ...(!advanced && { app: { at: { language: state.language, appearance: state.appearance, tui: state.tui, webUI: state.webUI } } }) } : {};
  const fields = !config ? [] : advanced
    ? Object.keys(parts[tab].at).filter((key) => simple(parts[tab].at[key]) && key !== 'id' && key !== 'deviceID').sort().map((key) => ({ part: tab, key, label: spaced(key) }))
    : settings[tab].map((one) => {
      const [part, key, inner] = one.path.split('.');
      return { ...one, part, key, inner };
    });

  // With an inner one, only that is sent: the other half may have changed.
  const saved = ({ part, key, inner }) => (inner ? parts[part].at[key][inner] : parts[part].at[key]);
  const read = (one) => {
    const value = changed[one.part]?.[one.key];
    return (one.inner ? value?.[one.inner] : value) ?? saved(one);
  };
  // Without a value, the saved one stays.
  const write = ({ part, key, inner }, value) => {
    setChanged((old) => { // two can come at once
      const { [key]: before, ...others } = old[part] ?? {};
      const next = inner ? { ...before, [inner]: value } : value;
      if (inner && value === undefined) delete next[inner];
      if (inner ? Object.keys(next).length > 0 : value !== undefined) others[key] = next;
      return { ...old, [part]: others };
    });
  };
  // What is not allowed would be lost with its field.
  const leave = (to, list) => {
    if (document.getElementById('settings').reportValidity()) setTab(to);
    else if (list) list.value = tab;
  };
  // The dialog can be closed while it saves. Then an error shows below the page,
  // and what was opened after it stays open.
  const phase = useRef('open'); // 'saving', 'left'
  // Something was typed, which a click beside the dialog must not throw away. As a
  // state, it would draw a choice again before its change arrives.
  const touched = useRef(false);
  useEffect(() => () => { phase.current = 'left'; }, []);
  const save = async (event) => {
    event.preventDefault();
    if (phase.current !== 'open') return;
    phase.current = 'saving';
    setError('');
    const name = (id) => (advanced ? parts[id].label : places(id, Object.keys(changed[id])).map((one) => t(one)).join(', '));
    // A number means what stood beside it. If somebody else has changed the unit,
    // the user has to see that first.
    const halves = Object.entries(changed).flatMap(([part, values]) => Object.entries(values)
      .filter(([key, value]) => typeof value === 'object' && !Array.isArray(value)
        && Object.keys(value).length < Object.keys(parts[part].at[key]).length).map(([key]) => [part, key]));
    if (halves.length > 0) {
      const now = await ask('config').catch((failed) => failed);
      if (now instanceof Error) {
        phase.current = 'open';
        return setError(now.message);
      }
      const other = halves.find(([part, key]) => JSON.stringify(partsOf(now)[part].at[key]) !== JSON.stringify(parts[part].at[key]));
      if (other) {
        setConfig(now);
        setTab(places(other[0], [other[1]])[0]);
        phase.current = 'open';
        return setError('Somebody else has changed this meanwhile. Look at it and save again');
      }
    }
    const done = [];
    // Those of this app come first, because they can be refused, and the web
    // access last, because Syncthing restarts it then.
    const order = { app: -1, gui: 1 };
    const all = Object.entries(changed).filter(([, values]) => Object.keys(values).length > 0);
    for (const [id, values] of all.sort(([a], [b]) => (order[a] ?? 0) - (order[b] ?? 0))) {
      const failed = await (id === 'app' ? act('app.settings', { values }) : act('config.patch', { id, values }));
      if (failed) {
        const text = done.length ? `${t('Saved: {parts}. Not saved: {others}.', { parts: done.join(', '), others: all.slice(done.length).map(([one]) => name(one)).join(', ') })} ${t(failed)}` : failed;
        if (phase.current === 'left') return setNotice(text);
        // What is saved is no change any more, and not that of somebody else.
        if (done.length > 0) {
          await ask('config').then(setConfig, () => {});
          setChanged(Object.fromEntries(all.slice(done.length)));
        }
        phase.current = 'open';
        return setError(text);
      }
      done.push(name(id));
    }
    if (phase.current !== 'left') close();
  };
  const count = Object.values(changed).reduce((sum, values) => sum + Object.keys(values).length, 0);

  return (
    <Dialog title={t(advanced ? 'Advanced' : 'Settings')} close={close} keep={touched} wide actions={(
      <>
        <Button onClick={close}>{t('Cancel')}</Button>
        <Button type="submit" kind="primary" form="settings" disabled={count === 0 || !!wrong}>{t('Save')}</Button>
        {error && <p class="error" role="alert">{t(error)}</p>}
      </>
    )}>
      {!config && !error && <p class="empty">{t('Reading')}</p>}
      {config && (advanced ? (
        <>
          <p class="warning">{rich('Wrong values here can stop syncing. All of them are explained in the <a>Syncthing documentation</a>.', {
            a: (text) => <Button kind="link" title="docs.syncthing.net" onClick={() => act('open-docs', { id: 'options' })}>{text}</Button>,
          })}</p>
          <select aria-label={t('Part')} value={tab} onChange={({ target }) => leave(target.value, target)}>
            {Object.entries(parts).map(([key, { label }]) => <option key={key} value={key}>{label}</option>)}
          </select>
        </>
      ) : (
        <div class="tabs" role="tablist">
          {Object.keys(settings).map((one) => (
            <button key={one} role="tab" aria-selected={one === tab} onClick={() => leave(one)}>{t(one)}</button>
          ))}
        </div>
      ))}
      <form id="settings" onSubmit={save} onInput={() => { touched.current = true; }}>
        {tab === 'Web UI' && !advanced ? fields.map((one) => (
          <WhichWebUI key="webUI" of={one} own={state.connection.webURL} value={read(one)} set={(value) => write(one, value)}
            theme={read({ part: 'gui', key: 'theme' })} setTheme={(value) => write({ part: 'gui', key: 'theme' }, value)}
            setWrong={setWrong} />
        )) : fields.map((one) => (one.part === 'app' && !one.type ? (
          <Opens key={one.key} of={one} value={read(one)} set={(value) => write(one, value)} setWrong={setWrong} />
        ) : (
          <Setting key={`${one.part}.${one.key}.${one.inner}`} of={one} value={read(one)} was={saved(one)} set={(value) => write(one, value)}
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
    return () => { current = false; clearTimeout(timer); setWrong(''); };
  }, [value]);
  const others = of.normal ? result.found.filter((one) => one && one !== value) : [];
  return (
    <div class="field">
      <label for="opens">{t(of.label)}</label>
      <input id="opens" value={value} placeholder={t(of.empty)} spellcheck={false} autocapitalize="off"
        aria-invalid={!!result.error} aria-describedby="opens-hint" onInput={({ target }) => set(target.value)} />
      {of.normal && <small id="opens-hint">{t('Default: {name}. Replace it with a path to a custom binary.', { name: of.normal })}</small>}
      {result.error && <p class="error" role="alert">{t(result.error)}</p>}
      {!value.trim() && <p class="warning">{t('Without it, the button is off.')}</p>}
      {others.length > 0 && (
        <p class="found">{t('Found here:')}{others.map((one) => <Button key={one} onClick={() => set(one)}>{one}</Button>)}</p>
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
    if (next === '') {
      setTheme(undefined); // the one chosen before that is not wanted any more
      return set(value === own ? '' : value);
    }
    set(own);
    setTheme(next);
  };
  return (
    <>
      <div class="field">
        <div class="labeled"><label for="which">{t('Web UI to open')}</label><InfoTip text={[
          t('Syncthing serves one Web UI at {address}. The choice counts for every browser.', { address: own }),
          t('Your own one: put it into a directory of its own in {path}, with an index.html, and restart Syncthing. Then it is in this list.',
            { path: all.directory || t('the GUI override directory of Syncthing') }),
          t('A Web UI that something else serves is opened by its address.'),
        ].join('\n\n')} /></div>
        <select id="which" value={elsewhere ? '' : theme} onChange={({ target }) => choose(target.value)}>
          {!all.known.some((one) => one.theme === theme) && <option value={theme}>{theme}</option>}
          {all.known.map((one) => <option key={one.theme} value={one.theme}>{t(one.label)}</option>)}
          <option value="">{t('Another one, by its address')}</option>
        </select>
        {!elsewhere && <small>{t('Served by your Syncthing at {address}', { address: own })}</small>}
      </div>
      {elsewhere && <Opens of={of} value={value} set={set} setWrong={setWrong} />}
    </>
  );
}

// Typed text is no value yet: "0." is not a number, and a list ends with a comma
// while it grows. So the field shows the text until it is left, and if it is
// wrong, longer.
function Typed({ value, take, ...rest }) {
  const [text, setText] = useState(null);
  const [wrong, setWrong] = useState('');
  return (
    <>
      <input {...rest} value={text ?? value}
        onBlur={({ target }) => { setWrong(target.validationMessage); if (target.validity.valid) setText(null); }}
        onInput={({ target }) => { setText(target.value); setWrong(''); take(target.value, target.validity.valid); }} />
      {wrong && <span class="wrong" role="alert">{wrong}</span>}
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
      {notes[name] && of.inner !== 'unit' && <InfoTip text={t(notes[name])} />}
      {!of.path && <IconButton icon={ExternalLink} kind="icon tiny" label={t('{name} in the Syncthing documentation', { name: t(of.label) })}
        onClick={() => act('open-docs', { id: name.toLowerCase() })} />}
    </>
  );
}

// The kind of field follows from the value. was is the saved one.
function Setting({ of, value, was, set, edited }) {
  const secret = /password|apikey/i.test(of.key);
  const names = (one) => languages[one] ?? { '': of.key === 'language' ? t('As in the system') : t('System'), light: t('Light'), dark: t('Dark') }[one] ?? one;
  const id = useId();
  if (typeof value === 'boolean') {
    return (
      <div class="labeled">
        <label class="check"><input type="checkbox" checked={value} onChange={({ target }) => set(target.checked)} />{t(of.label)}</label>
        <Note of={of} />
      </div>
    );
  }
  return (
    <div class="field">
      <div class="labeled"><label for={id}>{t(of.label)}</label><Note of={of} /></div>
      {of.type ? (
        <select id={id} value={value} onChange={({ target }) => set(target.value)}>
          {!of.type.includes(value) && <option value={value}>{value}</option>}
          {of.type.map((one) => <option key={one} value={one}>{names(one)}</option>)}
        </select>
      ) : typeof value === 'number' ? (
        <Typed id={id} type="number" step={of.path && !of.inner ? 1 : 'any'} min={of.path && 0} required value={value}
          take={(text, valid) => set(valid ? Number(text) : undefined)} />
      ) : Array.isArray(value) ? (
        <Typed id={id} value={value.join(', ')} spellcheck={false} take={(text) => {
          const list = text.split(of.path ? /[\s,]+/ : ',').map((one) => one.trim()).filter(Boolean); // addresses have no spaces
          set(was.length && was.every((one) => typeof one === 'number') ? list.map(Number) : list);
        }} />
      ) : secret ? (
        <input id={id} type="password" autocomplete="off" value={edited ? value : ''} placeholder={t(value ? 'Set. Type to replace it' : 'Not set')}
          onInput={({ target }) => set(target.value || undefined)} />
      ) : <input id={id} value={value} spellcheck={false} onInput={({ target }) => set(target.value)} />}
      {of.key === 'language' && !checked() && (
        <small>{rich('Translated by a machine. <a>Report a mistake</a>', {
          a: (text) => <Button kind="link" onClick={() => act('open-page', { path: 'issues' })}>{text}</Button>,
        })}</small>
      )}
    </div>
  );
}
