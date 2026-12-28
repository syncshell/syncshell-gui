// The lists of folders and devices, and the details of what is chosen in them.
import { ChevronRight, Folder, Pause, Play, RefreshCw } from 'lucide-preact';
import { useEffect, useRef, useState } from 'preact/hooks';

import { DeviceForm, FolderForm } from './forms.jsx';
import { ask } from './core.js';
import { Divider } from './divider.jsx';
import { Button, IconButton, ID, onPress, Path, Progress, SearchField, State } from './parts.jsx';

// With little room, what is above is cut first: the last name tells folders apart.
const Place = ({ path }) => {
  const at = path.lastIndexOf('/');
  return <small class="place" aria-label={path}><span>{path.slice(0, Math.max(0, at))}</span><span>{path.slice(Math.max(0, at))}</span></small>;
};

export function List({ state, online, run, setForm, setNotice, openTree, page, items, chosen, last, select, query, setQuery }) {
  const kind = page === 'Folders' ? 'folder' : 'device';
  const [menu, setMenu] = useState(null); // { id, x, y }
  const all = page === 'Folders' ? state.folders : state.devices;
  const browse = (id) => ask('files.open', { id, path: '' }).catch((failed) => setNotice(failed.message));
  // A click shows the details. The name, a double click and Return lead to the
  // files of a folder, and all of them with Ctrl to the file browser.
  const control = (event) => event.ctrlKey || event.metaKey;
  const press = (one, event) => (kind === 'folder' && control(event) ? browse(one.id) : select(one.id, event));
  const into = ({ label }, how) => `${label}:\n${how}, Return: show the files\nCtrl with click, Return: open in the file browser`;
  const enter = (one, event) => { if (!event.shiftKey && !control(event)) openTree(one.id); };
  const current = useRef();
  useEffect(() => current.current?.scrollIntoView({ block: 'nearest' }), [last]);
  const stop = items.some(({ id }) => id === last) ? last : items[0]?.id; // where Tab stops
  // The first picture has the rows that can be seen. All others follow at once,
  // but they would hold it up.
  const [complete, setComplete] = useState(false);
  useEffect(() => { requestAnimationFrame(() => setTimeout(() => setComplete(true))); }, []);
  const rows = complete ? items : items.slice(0, Math.max(30, items.findIndex(({ id }) => id === last) + 1));
  return (
    <section class="list">
      <Divider name="list" />
      <header>
        <h2>{page}</h2>
        <span class="tools">
          {all.some(({ paused }) => !paused) && <IconButton kind="square" icon={Pause} label={`Pause All ${page}`} disabled={!online}
            onClick={() => run(`${kind}s.pause`, { paused: true })} />}
          {all.some(({ paused }) => paused) && <IconButton kind="square" icon={Play} label={`Resume All ${page}`} disabled={!online}
            onClick={() => run(`${kind}s.pause`, { paused: false })} />}
          {kind === 'folder' && <IconButton kind="square" icon={RefreshCw} label="Rescan All Folders" disabled={!online || !all.length}
            onClick={() => run('folders.rescan')} />}
          <Button disabled={!online} onClick={() => setForm({ kind, add: true, key: 'add' })}>Add</Button>
        </span>
      </header>
      <div class="find"><SearchField label={`Search ${page.toLowerCase()}`} value={query} set={setQuery} /></div>
      <div class="rows" role="listbox" aria-label={page} aria-multiselectable="true">
        {rows.map((one) => (
          <>
            <button key={one.id} class="row" role="option" aria-selected={chosen.includes(one.id)}
              tabIndex={one.id === stop ? 0 : -1} data-id={one.id}
              title={kind === 'folder' ? into(one, 'Double click') : one.name}
              onContextMenu={kind === 'folder' ? (event) => {
                event.preventDefault();
                setMenu({ id: one.id, x: event.clientX, y: event.clientY });
              } : undefined}
              onKeyDown={(event) => {
                if (kind !== 'folder' || event.key !== 'Enter') return;
                event.preventDefault();
                control(event) ? browse(one.id) : openTree(one.id);
              }}
              onDblClick={kind === 'folder' ? (event) => enter(one, event) : undefined}
              ref={one.id === last ? current : null} {...onPress((event) => press(one, event))}>
              {kind === 'folder'
                ? <span class="name"><span class="into" title={into(one, 'Click')} onClick={(event) => enter(one, event)}>{one.label}</span></span>
                : <span class="name">{one.name}</span>}
              <State {...one} />
              {kind === 'folder' && <Place path={one.short} />}
              <small>{one.own ? 'You are here' : one.need ? (kind === 'folder' && one.status.text === 'Out of Sync' ? one.need : `${one.need} out of sync`) : one.size ?? (one.lastSeen && `Seen ${one.lastSeen}`)}</small>
              <Progress of={one} />
            </button>
            {one.own && <hr />}
          </>
        ))}
        {state.self.id && items.length === 0 && (
          <p class="empty">{query.trim() ? `No ${kind} like this.` : `No ${page.toLowerCase()} yet.`}</p>
        )}
      </div>
      {menu && (
        <RowMenu {...menu} close={() => setMenu(null)} entries={[
          ['Open in Syncshell', 'Double Click', () => openTree(menu.id)],
          ['Open in File Browser', 'Ctrl+Click', () => browse(menu.id)],
        ]} />
      )}
    </section>
  );
}

function RowMenu({ x, y, entries, close }) {
  const box = useRef();
  useEffect(() => {
    const buttons = [...box.current.querySelectorAll('button')];
    buttons[0].focus();
    const onMouse = (event) => { if (!box.current.contains(event.target)) close(); };
    const onKeyDown = (event) => {
      const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
      if (step) buttons.at((buttons.indexOf(document.activeElement) + step) % buttons.length).focus();
      else if (event.key === 'Escape') close();
      else return;
      event.preventDefault();
      event.stopPropagation();
    };
    addEventListener('mousedown', onMouse);
    addEventListener('keydown', onKeyDown, true); // before the list gets it
    return () => {
      removeEventListener('mousedown', onMouse);
      removeEventListener('keydown', onKeyDown, true);
    };
  }, []);
  return (
    <div class="menu at" role="menu" ref={box} style={{ left: x, top: y }}>
      {entries.map(([label, keys, go]) => (
        <button key={label} role="menuitem" aria-label={label} onClick={() => { close(); go(); }}>{label}<small>{keys}</small></button>
      ))}
    </div>
  );
}

function Facts({ rows }) {
  return (
    <dl>
      {rows.filter(([, value]) => value).map(([name, value]) => (
        <div key={name}><dt>{name}</dt><dd>{value}</dd></div>
      ))}
    </dl>
  );
}

// Who takes part. Each name leads to the folder or device.
function Shares({ title, shares, none, kind, open, folds }) {
  const [unfolded, setUnfolded] = useState(true);
  const behind = shares.filter(({ status }) => status.role === 'warning' || status.role === 'error').length;
  return (
    <section class="shares">
      {folds ? (
        <button class="fold" aria-expanded={unfolded} onClick={() => setUnfolded(!unfolded)}>
          <ChevronRight size={14} class={unfolded ? 'down' : ''} />
          <span>{title}</span><small>{shares.length}</small>
          {behind > 0 && <small class="warning">{behind} not up to date</small>}
        </button>
      ) : <h3>{title}</h3>}
      {unfolded && shares.length === 0 && <p class="empty">{none}</p>}
      {unfolded && shares.map((share) => (
        <div class="share" key={share.id}>
          <Button kind="link name" title={`Go to ${kind}: ${share.name}`} onClick={() => open(share.id)}>{share.name}</Button>
          <State status={share.status} />
          <Progress of={share} />
        </div>
      ))}
    </section>
  );
}

const Nothing = ({ some, kind, todo }) => (
  <p class="empty">{some ? `Choose a ${kind} from the list.` : `Add a ${kind} to ${todo}.`}</p>
);

export function Details({ state, page, items, form, ...props }) {
  if (form) return <Form key={form.key} form={form} state={state} {...props} />;
  if (!state.self.id) return null; // nothing is known yet
  const folders = page === 'Folders';
  if (items.length === 0) {
    return folders
      ? <Nothing some={state.folders.length} kind="folder" todo="start syncing" />
      : <Nothing some kind="device" />;
  }
  return items.map((one) => (
    <article class="one" key={one.id}>
      {folders ? <FolderDetails folder={one} {...props} />
        : one.own ? <OwnDetails own={one} />
          : <DeviceDetails device={one} {...props} />}
    </article>
  ));
}

function FolderDetails({ folder, online, run, setForm, openDevice, setDialog, setNotice, openTree }) {
  const { id, paused } = folder;
  return (
    <>
      <header>
        <h2><Button kind="link title" title="Open in the file browser"
          onClick={() => ask('files.open', { id, path: '' }).catch((failed) => setNotice(failed.message))}>
          <Folder size={16} />{folder.label}
        </Button></h2><State {...folder} />
      </header>
      <div class="actions">
        <Button disabled={!online} onClick={() => run('folder.pause', { id, paused: !paused })}>
          {paused ? 'Resume' : 'Pause'}
        </Button>
        <Button disabled={!online || paused} onClick={() => run('folder.rescan', { id })}>Rescan</Button>
        <Button onClick={() => openTree(id)}>Files</Button>
        <Button disabled={!online} onClick={() => setForm({ kind: 'folder', id, key: id })}>Edit</Button>
        <Button kind="danger" disabled={!online}
          onClick={() => setDialog({ name: 'removeFolder', of: folder })}>Remove</Button>
        {folder.settle && (
          <Button disabled={!online} onClick={() => setDialog({ name: folder.settle, of: folder })}>
            {folder.settle === 'override' ? 'Override Changes' : 'Revert Local Changes'}
          </Button>
        )}
      </div>
      {folder.error && <p class="error">{folder.error}</p>}
      {folder.errors.length > 0 && (
        <Button kind="link error" onClick={() => setDialog({ name: 'problems' })}>
          {folder.errors.length === 1 ? '1 file' : `${folder.errors.length} files`} failed: {folder.errors[0].error}
        </Button>
      )}
      <Facts rows={[
        ['Location', <Path path={folder.path} />], ['Content', folder.size], ['Out of Sync Items', folder.need],
        ['Type', folder.type], ['Last scan', folder.lastScan], ['Folder ID', id],
      ]} />
      <Shares title="Shared With" shares={folder.shares} none="Only on this device." kind="device" open={openDevice} />
    </>
  );
}

const OwnDetails = ({ own }) => (
  <>
    <header><h2>{own.name}</h2><State status={own.status} /></header>
    <Facts rows={[['Device ID', <ID id={own.id} />], ['Download', own.down], ['Upload', own.up]]} />
  </>
);

function DeviceDetails({ device, online, run, setForm, setDialog, openFolder }) {
  const { id, paused } = device;
  return (
    <>
      <header><h2>{device.name}</h2><State status={device.status} /></header>
      <div class="actions">
        <Button disabled={!online} onClick={() => run('device.pause', { id, paused: !paused })}>
          {paused ? 'Resume' : 'Pause'}
        </Button>
        <Button disabled={!online} onClick={() => setForm({ kind: 'device', id, key: id })}>Rename</Button>
        <Button kind="danger" disabled={!online}
          onClick={() => setDialog({ name: 'removeDevice', of: device })}>Remove</Button>
      </div>
      <Facts rows={[
        ['Last seen', device.lastSeen], ['Out of Sync Items', device.need], ['Address', device.address],
        ['Download', device.down], ['Upload', device.up], ['Version', device.version],
        ['Device ID', <ID id={id} />],
      ]} />
      <Shares title="Shared Folders" shares={device.shares} none="No folders shared yet." kind="folder" open={openFolder} folds />
    </>
  );
}

function Form({ form, state, online, run, setForm }) {
  const saving = useRef(false); // a double click must not add it twice
  const save = async (action, args) => {
    if (saving.current) return;
    saving.current = true;
    // The user may have gone on to another form meanwhile.
    if (await run(action, args)) setForm((open) => (open === form ? null : open));
    saving.current = false;
  };
  const props = { form, state, online, save, close: () => setForm(null) };
  const known = state[`${form.kind}s`].some(({ id }) => id === form.id);
  if (!form.add && !known) return <p class="empty">It was removed in the meantime.</p>;
  return form.kind === 'folder' ? <FolderForm {...props} /> : <DeviceForm {...props} />;
}
