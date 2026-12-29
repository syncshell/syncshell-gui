import { Eye, EyeOff } from 'lucide-preact';
import { useEffect, useId, useState } from 'preact/hooks';

import { ask } from './core.js';
import { t } from './i18n.js';
import { Button, focus, IconButton } from './parts.jsx';

function Field({ label, value, set, hint, first, fixed }) {
  const id = useId();
  return (
    <div class="field">
      <label for={id}>{label}</label>
      <input id={id} ref={first ? focus : null} value={value} spellcheck={false}
        aria-describedby={hint && `${id}-hint`} readOnly={fixed}
        class={fixed && 'fixed'} onInput={(event) => set(event.target.value)} />
      {hint && <small id={`${id}-hint`}>{hint}</small>}
    </div>
  );
}

function Frame({ title, save, ready, online, submit, close, children }) {
  const onSubmit = (event) => {
    event.preventDefault();
    submit();
  };
  return (
    <form onSubmit={onSubmit}>
      <h2>{title}</h2>
      {children}
      <div class="actions">
        <Button onClick={close}>{t('Cancel')}</Button>
        <Button type="submit" kind="primary" disabled={!online || !ready}>{save}</Button>
      </div>
    </form>
  );
}

function Password({ device, value, set }) {
  const id = useId();
  const [shown, setShown] = useState(false);
  return (
    <div class="field password">
      <label for={id}>{t('Password for {name}', { name: device })}</label>
      <div>
        <input id={id} ref={focus} type={shown ? 'text' : 'password'} autocomplete="new-password" spellcheck={false} value={value}
          aria-describedby={`${id}-hint`} onInput={(event) => set(event.target.value)} />
        <IconButton icon={shown ? EyeOff : Eye} label={t(shown ? 'Hide the password' : 'Show the password')} onClick={() => setShown(!shown)} />
      </div>
      <small id={`${id}-hint`}>{t('{name} gets the files encrypted and cannot read them. Without this password, nobody can open them there.', { name: device })}</small>
    </div>
  );
}

export function FolderForm({ form, state, online, save, close }) {
  const folder = state.folders.find(({ id }) => id === form.id);
  const offer = form.request;
  const [name, setName] = useState(folder?.label ?? offer?.label ?? '');
  const [was] = useState(name); // somebody else may rename it meanwhile
  const [path, setPath] = useState(null); // null: follows the name
  const before = folder?.shares.map(({ id }) => id) ?? (offer ? [offer.deviceID] : []);
  // Only what the user set, so it holds even if the sharing changes meanwhile.
  const [choices, setChoices] = useState(folder && offer ? { [offer.deviceID]: true } : {}); // device -> shared
  const [passwords, setPasswords] = useState({}); // device -> what it gets the folder encrypted with
  // A name comes from another device. ".." would share what is above.
  const location = path ?? state.folderRoot + name.trim().replace(/[/\\]/g, '_').replace(/^\.+$/, '_');
  const isShared = (id) => choices[id] ?? before.includes(id);
  const chosen = (shared) => Object.keys(choices).filter((id) => choices[id] === shared);

  // Who gets the folder now can get it encrypted, unless it sends it, or it is
  // stored encrypted here already.
  const wants = (id) => !!offer?.password && offer.deviceID === id;
  const joins = (id) => isShared(id) && !offer?.encrypted && folder?.type !== 'Receive Encrypted'
    && (wants(id) || !before.includes(id));
  const secret = ({ id, untrusted }) => (joins(id) ? passwords[id] ?? (untrusted || wants(id) ? '' : undefined) : undefined);
  const secrets = Object.fromEntries(state.devices.map((one) => [one.id, secret(one)]).filter(([, one]) => one !== undefined));

  const submit = () => (folder
    ? save('folder.edit', {
      id: folder.id, name: name.trim() === was.trim() ? '' : name,
      share: chosen(true), unshare: chosen(false), passwords: secrets,
    })
    : save('folder.add', {
      id: offer?.folderID ?? '', name, path: location,
      share: state.devices.map(({ id }) => id).filter(isShared),
      deviceID: offer?.deviceID, encrypted: offer?.encrypted, passwords: secrets,
    }));
  const [near, setNear] = useState(''); // a folder that shares files with this location
  useEffect(() => {
    let current = !folder;
    if (current) ask('folder.overlap', { text: location }).then((name) => current && setNear(name), () => {});
    return () => { current = false; };
  }, [location, state.folders.map((one) => one.path).join('\n')]);

  return (
    <Frame title={folder ? t('Edit {name}', { name: folder.label }) : t('Add Folder')}
      save={t(folder ? 'Save' : 'Add')} ready={name.trim() && (folder || location.trim()) && Object.values(secrets).every(Boolean)}
      {...{ online, submit, close }}>
      <Field label={t('Name')} value={name} set={setName} first />
      {!folder && <Field label={t('Location')} value={location} set={setPath}
        hint={t('Created if it does not exist.')} />}
      {!folder && near && <p class="warning">{t('This location and that of "{name}" overlap. Files in both go to the devices of both.', { name: near })}</p>}
      <fieldset>
        <legend>{t('Share With')}</legend>
        {state.devices.length === 0 && <p class="empty">{t('No devices yet.')}</p>}
        {state.devices.map(({ id, name: device }) => (
          <div key={id} class="member">
            <label class="check">
              <input type="checkbox" checked={isShared(id)}
                onChange={(event) => setChoices({ ...choices, [id]: event.target.checked })} />{device}
            </label>
            {isShared(id) && folder?.shares.some((one) => one.id === id && one.encrypted) && <small>{t('Encrypted')}</small>}
            {joins(id) && secrets[id] === undefined && (
              <Button kind="link" aria-label={t('Encrypt for {name}', { name: device })} onClick={() => setPasswords({ ...passwords, [id]: '' })}>{t('Encrypt')}</Button>
            )}
            {secrets[id] !== undefined && <Password device={device} value={secrets[id]} set={(value) => setPasswords({ ...passwords, [id]: value })} />}
          </div>
        ))}
      </fieldset>
    </Frame>
  );
}

export function DeviceForm({ form, state, online, save, close }) {
  const device = state.devices.find(({ id }) => id === form.id);
  const offer = form.request;
  const [id, setID] = useState(offer?.deviceID ?? '');
  const [name, setName] = useState(device?.name ?? offer?.deviceName ?? '');
  const [was] = useState(name); // somebody else may rename it meanwhile
  const submit = () => (device
    ? name.trim() === was.trim() ? close() : save('device.rename', { id: device.id, name })
    : save('device.add', { id, name }));
  return (
    <Frame title={device ? t('Rename {name}', { name: device.name }) : t('Add Device')}
      save={t(device ? 'Save' : 'Add')} ready={device ? name.trim() : id.trim()}
      {...{ online, submit, close }}>
      {!device && <Field label={t('Device ID')} value={id} set={setID} first={!offer} fixed={!!offer}
        hint={t('Shown in Syncthing on the other device.')} />}
      <Field label={t('Name')} value={name} set={setName}
        first={!!device || !!offer} />
    </Frame>
  );
}
