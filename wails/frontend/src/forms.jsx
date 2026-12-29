import { useEffect, useId, useState } from 'preact/hooks';

import { ask } from './core.js';
import { t } from './i18n.js';
import { Button, focus } from './parts.jsx';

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

export function FolderForm({ form, state, online, save, close }) {
  const folder = state.folders.find(({ id }) => id === form.id);
  const offer = form.request;
  const [name, setName] = useState(folder?.label ?? offer?.label ?? '');
  const [was] = useState(name); // somebody else may rename it meanwhile
  const [path, setPath] = useState(null); // null: follows the name
  const before = folder?.shares.map(({ id }) => id) ?? (offer ? [offer.deviceID] : []);
  // Only what the user set, so it holds even if the sharing changes meanwhile.
  const [choices, setChoices] = useState({}); // device -> shared
  // A name comes from another device. ".." would share what is above.
  const location = path ?? state.folderRoot + name.trim().replace(/[/\\]/g, '_').replace(/^\.+$/, '_');
  const isShared = (id) => choices[id] ?? before.includes(id);
  const chosen = (shared) => Object.keys(choices).filter((id) => choices[id] === shared);

  const submit = () => (folder
    ? save('folder.edit', {
      id: folder.id, name: name.trim() === was.trim() ? '' : name,
      share: chosen(true), unshare: chosen(false),
    })
    : save('folder.add', {
      id: offer?.folderID ?? '', name, path: location,
      share: state.devices.map(({ id }) => id).filter(isShared),
      deviceID: offer?.deviceID, encrypted: offer?.encrypted,
    }));
  const [near, setNear] = useState(''); // a folder that shares files with this location
  useEffect(() => {
    let current = !folder;
    if (current) ask('folder.overlap', { text: location }).then((name) => current && setNear(name), () => {});
    return () => { current = false; };
  }, [location, state.folders.length]);

  return (
    <Frame title={folder ? t('Edit {name}', { name: folder.label }) : t('Add Folder')}
      save={t(folder ? 'Save' : 'Add')} ready={name.trim() && (folder || location.trim())}
      {...{ online, submit, close }}>
      <Field label={t('Name')} value={name} set={setName} first />
      {!folder && <Field label={t('Location')} value={location} set={setPath}
        hint={t('Created if it does not exist.')} />}
      {!folder && near && <p class="warning">{t('This location and that of "{name}" overlap. Files in both go to the devices of both.', { name: near })}</p>}
      <fieldset>
        <legend>{t('Share With')}</legend>
        {state.devices.length === 0 && <p class="empty">{t('No devices yet.')}</p>}
        {state.devices.map(({ id, name: device }) => (
          <label key={id} class="check">
            <input type="checkbox" checked={isShared(id)}
              onChange={(event) => setChoices({ ...choices, [id]: event.target.checked })} />{device}
          </label>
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
