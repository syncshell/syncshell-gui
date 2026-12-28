// The file tree. Syncthing compares two versions of each file: the local one, on
// this computer, and the global one, the latest in the cluster.
import { ChevronRight, Equal, EqualNot, File, Folder, FolderOpen } from 'lucide-preact';
import { useEffect, useRef, useState } from 'preact/hooks';

import { ask } from './core.js';
import { Divider } from './divider.jsx';
import { above, baseName, Button, Lines, onPress, SearchField, State } from './parts.jsx';

const keyOf = (id, path) => `${id}\n${path}`;
const join = (path, name) => [path, name].filter(Boolean).join('/');

// The color says whether it is in sync, the shape what is on this computer.
const Dot = ({ local, sync, help }) => (
  <span class="local" title={help}>
    <i class={`dot ${sync} ${local === 'yes' ? 'full' : local === 'old' ? 'half' : ''}`} />
  </span>
);

// Changes when the names of files may have changed, or were read again.
export const news = ({ names, folders, connection }) => `${names} ${connection.online} ${folders.map(({ sequence }) => sequence)}`;

// Searches all files a moment after the last key.
export function useFileSearch(text, state) {
  const [found, setFound] = useState({ hits: [], text: '' });
  useEffect(() => { ask('files.search').catch(() => {}); }, []); // starts reading the names
  useEffect(() => {
    if (text.trim().length < 2) return setFound({ hits: [], text: '' });
    let current = true;
    const timer = setTimeout(() => ask('files.search', { text }).then(
      (hits) => current && setFound({ hits, text }),
      (error) => current && setFound({ hits: [], text, error: error.message }),
    ), 200);
    return () => { current = false; clearTimeout(timer); };
  }, [text, news(state)]);
  return { ...found, waiting: text.trim().length >= 2 && found.text !== text };
}

export const searching = 'Searching. The first time, all file names are read, which can take a while.';

// What is unfolded and chosen, kept while another page shows.
export const useTree = () => {
  const [open, setOpen] = useState(new Set());
  const [chosen, setChosen] = useState(null); // { id, path, dir }
  const [show, setShow] = useState(null); // { id, path } to go to
  return { open, setOpen, chosen, setChosen, show, setShow };
};

export function FileTree({ state, tree, openFile, openFolder, openDevice }) {
  const { open, setOpen, chosen, setChosen, show, setShow } = tree;
  const [listings, setListings] = useState({}); // key -> what the core said
  const [query, setQuery] = useState('');
  const { hits, waiting, error } = useFileSearch(query, state);
  const current = useRef();

  const load = (id, path) => ask('files.list', { id, path }).then(
    (listing) => setListings((old) => ({ ...old, [keyOf(id, path)]: listing })),
    (failed) => setListings((old) => ({ ...old, [keyOf(id, path)]: { entries: [], note: failed.message } })),
  );
  const unfold = (id, path) => { setOpen((old) => new Set(old).add(keyOf(id, path))); return load(id, path); };
  const fold = (id, path) => setOpen((old) => { const next = new Set(old); next.delete(keyOf(id, path)); return next; });
  const toggle = (row) => (open.has(keyOf(row.id, row.path)) ? fold : unfold)(row.id, row.path);

  // Opens all directories above a file and chooses it.
  const reveal = async (id, path, dir = !path) => {
    setQuery('');
    await unfold(id, '');
    for (let at = path.indexOf('/'); at > 0; at = path.indexOf('/', at + 1)) await unfold(id, path.slice(0, at));
    setChosen({ id, path, dir });
    if (!path) setTimeout(() => current.current?.scrollIntoView({ block: 'start' })); // to see what is in it
  };
  useEffect(() => {
    if (!show) return;
    reveal(show.id, show.path);
    setShow(null);
    document.querySelector('.tree').focus();
  }, [show]);
  useEffect(() => { for (const key of open) load(...key.split('\n')); }, []);

  // A folder with another number has other files now.
  const totals = state.folders.map((one) => `${one.id}|${state.transfers.filter(({ folderID }) => folderID === one.id).length}|${one.sequence}|${one.need}|${one.status.text}`);
  const before = useRef(totals);
  useEffect(() => {
    const changed = state.folders.filter((one, index) => before.current[index] !== totals[index]).map(({ id }) => id);
    before.current = totals;
    for (const key of open) {
      const [id, path] = key.split('\n');
      if (changed.includes(id)) load(id, path);
    }
  }, [totals.join()]);
  useEffect(() => current.current?.scrollIntoView({ block: 'nearest' }), [chosen]);

  const rows = [];
  const add = (id, path, depth) => {
    const listing = listings[keyOf(id, path)];
    if (!listing) return rows.push({ key: `${id} ${path} wait`, depth, note: 'Reading' });
    if (listing.note) rows.push({ key: `${id} ${path} note`, depth, note: listing.note });
    for (const entry of listing.entries) {
      const file = join(path, entry.name);
      const moving = state.transfers.find((one) => one.path === file && one.folderID === id);
      const status = moving && entry.sync === 'warning' ? { text: `Syncing ${moving.percent}%`, role: 'warning' } : entry.status;
      const row = { ...entry, status, key: keyOf(id, join(path, entry.name)), id, path: join(path, entry.name), depth };
      rows.push(row);
      if (row.dir && open.has(row.key)) add(id, row.path, depth + 1);
    }
    if (listing.more > 0) rows.push({ key: `${id} ${path} more`, depth, note: `${listing.more} more are not shown. Search finds them.` });
  };
  if (query.trim().length >= 2) {
    const labels = Object.fromEntries(state.folders.map((one) => [one.id, one.label]));
    for (const hit of hits) {
      rows.push({
        key: keyOf(hit.folder, hit.path), id: hit.folder, path: hit.path, depth: 0, name: baseName(hit.path),
        where: join(labels[hit.folder], hit.path.slice(0, -baseName(hit.path).length - 1)),
      });
    }
  } else {
    for (const folder of state.folders) {
      const key = keyOf(folder.id, '');
      rows.push({ key, id: folder.id, path: '', depth: 0, name: folder.label, dir: true, top: true,
        files: folder.files, size: folder.bytes, status: folder.status, help: folder.help, local: folder.local, sync: folder.sync });
      if (open.has(key)) add(folder.id, '', 1);
    }
  }

  // A directory can become a file, and then the search can hide its row.
  const shown = chosen && rows.find((row) => row.key === keyOf(chosen.id, chosen.path));
  useEffect(() => { if (shown && !!shown.dir !== !!chosen.dir) setChosen({ ...chosen, dir: !!shown.dir }); });

  const latest = useRef(); // a held key is faster than the state
  latest.current = chosen;
  const choose = (row) => {
    latest.current = { id: row.id, path: row.path, dir: !!row.dir };
    setChosen(latest.current);
  };
  const browse = ({ id, path, dir }) => openFile(id, dir ? path : above(path));
  const onKeyDown = (event) => {
    const real = rows.filter((row) => !row.note);
    const at = latest.current;
    const index = real.findIndex((row) => at && row.key === keyOf(at.id, at.path));
    const row = real[index];
    const end = real.length - 1;
    const to = { ArrowDown: index + 1, ArrowUp: index - 1, Home: 0, End: end,
      PageDown: Math.min(end, index + 12), PageUp: Math.max(0, index - 12) }[event.key];
    if (to !== undefined) { if (real[to]) choose(real[to]); }
    else if (!row) return;
    else if (event.key === 'ArrowRight') {
      if (!row.dir) return; // on to the details
      if (!open.has(row.key)) unfold(row.id, row.path);
      else if (real[index + 1]?.depth > row.depth) choose(real[index + 1]);
    } else if (event.key === 'ArrowLeft') {
      if (row.dir && open.has(row.key)) fold(row.id, row.path);
      else if (!row.path || row.where !== undefined) return; // on to the sidebar
      else setChosen({ id: row.id, path: above(row.path), dir: true });
    } else if (event.key === 'Enter') {
      if (event.ctrlKey || event.metaKey) browse(row);
      else row.dir ? toggle(row) : openFile(row.id, row.path);
    }
    else return;
    event.preventDefault();
    event.stopPropagation();
  };

  return (
    <>
      <main class="files">
        <Divider name="about" right />
        <div class="finder"><SearchField label="Search all files" value={query} set={setQuery} /></div>
        {waiting && <p class="empty">{searching}</p>}
        {error && <p class="error">{error}</p>}
        {!waiting && query.trim().length >= 2 && hits.length === 0 && !error && <p class="empty">No file has a name like this.</p>}
        <div class="scroll">
        <div class="columns" aria-hidden="true">
          <span class="name">Name</span><span class="count">Files</span><span class="size">Size</span><span class="local">State</span>
        </div>
        <div class="tree" role="tree" aria-label="Files" tabIndex={0} onKeyDown={onKeyDown}>
          {rows.map((row) => (row.note ? (
            // With anything but tree items in it, WebKit takes it for no tree.
            <p class="empty" role="treeitem" aria-level={row.depth + 1} key={row.key} style={{ paddingLeft: 30 + row.depth * 18 }}>{row.note}</p>
          ) : (
            <div key={row.key} class="file" role="treeitem" aria-label={row.name} aria-level={row.depth + 1}
              aria-expanded={row.dir ? open.has(row.key) : undefined}
              aria-selected={!!chosen && row.key === keyOf(chosen.id, chosen.path)}
              ref={chosen && row.key === keyOf(chosen.id, chosen.path) ? current : null}
              style={{ paddingLeft: 8 + row.depth * 18 }}
              onMouseDown={(event) => { choose(row); if (event.ctrlKey || event.metaKey) browse(row); }} onDblClick={() => (row.dir ? toggle(row) : openFile(row.id, row.path))}>
              <button class="fold" tabIndex={-1} aria-hidden={!row.dir} aria-label={`Unfold ${row.name}`}
                style={{ visibility: row.dir ? 'visible' : 'hidden' }} onClick={() => toggle(row)}
                onDblClick={(event) => event.stopPropagation()}>
                <ChevronRight size={14} class={open.has(row.key) ? 'down' : ''} />
              </button>
              {row.dir ? (open.has(row.key) ? <FolderOpen size={16} /> : <Folder size={16} />) : <File size={16} />}
              <span class="name">{row.name}{row.where && <small> {row.where}</small>}</span>
              {row.status?.text && !(row.top && row.status.role === 'success') && <State {...row} />}
              <small class="count">{row.files}</small>
              <small class="size">{row.size}</small>
              {row.sync ? <Dot {...row} /> : <span class="local" />}
            </div>
          )))}
        </div>
        </div>
      </main>
      <aside class="about">
        {chosen ? <FileDetails key={keyOf(chosen.id, chosen.path)} {...{ chosen, state, openFile, openFolder, openDevice, reveal }}
          row={shown} inSearch={query.trim().length >= 2} />
          : <Legend />}
      </aside>
    </>
  );
}

const Legend = () => (
  <>
    <h2>Local and global</h2>
    <p><b>Local</b> is what this computer has. <b>Global</b> is the latest version in the cluster, of all devices.
      Syncthing compares the two and gets what differs.</p>
    <dl class="legend">
      <div><dt><Dot local="yes" sync="success" /></dt><dd>Up to date</dd></div>
      <div><dt><Dot local="old" sync="warning" /></dt><dd>Out of sync, another version is here</dd></div>
      <div><dt><Dot local="" sync="warning" /></dt><dd>Out of sync, not here</dd></div>
      <div><dt><Dot local="yes" sync="error" /></dt><dd>Failed or stopped</dd></div>
      <div><dt><Dot local="yes" sync="muted" /></dt><dd>Not compared: ignored, paused, or not shared</dd></div>
    </dl>
    <p class="empty">A folder shows what is wrong inside it. Hover over a dot to see more.</p>
  </>
);

function FileDetails({ chosen, row, state, openFile, openFolder, openDevice, reveal, inSearch }) {
  const { id, path, dir } = chosen;
  const folder = state.folders.find((one) => one.id === id);
  const [info, setInfo] = useState(null);
  const [error, setError] = useState('');
  useEffect(() => {
    if (dir) setInfo(null);
    else ask('files.info', { id, path }).then(setInfo, (failed) => setError(failed.message));
  }, [folder?.sequence, folder?.need, folder?.status.text, dir]);
  const title = path ? baseName(path) : folder?.label;
  return (
    <>
      <header class={inSearch ? 'wraps' : ''}>
        <h2 class="name" title={title}>{title}</h2>
        {!dir && <Button onClick={() => openFile(id, path)}>Open</Button>}
        <Button onClick={() => openFile(id, dir ? path : above(path))}>Open Folder</Button>
        {inSearch && <Button onClick={() => reveal(id, path, dir)}>Show in Tree</Button>}
        {!path && <Button onClick={() => openFolder(id)}>Details</Button>}
      </header>
      <p class="empty">{join(folder?.label ?? id, dir ? path : above(path))}</p>
      {error && <p class="error">{error}</p>}
      {row?.status?.text && <State status={row.status} />}
      {(dir || row?.status?.text) && <div class="help"><Lines text={row?.help} /></div>}
      {info && (
        <>
          {!row?.status?.text && <p>{info.text}</p>}
          <div class="compare">
            <Version title="Local" text="this computer" of={info.local} />
            {info.same ? <Equal class="success" size={26} aria-label="the same" /> : <EqualNot class="warning" size={26} aria-label="different" />}
            <Version title="Global" text="all devices" of={info.global} />
          </div>
          <h3>Can be fetched from</h3>
          {info.available.map((one) => (
            <Button key={one.id} kind="link name" title={`Go to device: ${one.name}`} onClick={() => openDevice(one.id)}>{one.name}</Button>
          ))}
          {info.available.length === 0 && <p class="empty">No connected device has this version.</p>}
        </>
      )}
    </>
  );
}

const Version = ({ title, text, of }) => (
  <div class={of.exists ? 'version' : 'version missing'}>
    <span><strong>{title}</strong> <span class="empty">({text})</span></span>
    {of.exists ? <><span>{of.size}</span><span>{of.when}</span></> : <span>Not there</span>}
    {of.by && <span title="The device where this version of the file was made">last changed by: {of.by}</span>}
  </div>
);
