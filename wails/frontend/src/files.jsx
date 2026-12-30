// The file tree. Syncthing compares two versions of each file: the local one, on
// this device, and the global one, the latest in the cluster.
import { ChevronRight, Equal, EqualNot, File, Folder, FolderOpen } from 'lucide-preact';
import { useEffect, useRef, useState } from 'preact/hooks';

import { ask } from './core.js';
import { Divider } from './divider.jsx';
import { leftward, rich, t } from './i18n.js';
import { above, baseName, Button, Lines, onPress, SearchField, State, told } from './parts.jsx';
import { TransferBar } from './transfer.jsx';

const keyOf = (id, path) => `${id}\n${path}`;
const join = (path, name) => [path, name].filter(Boolean).join('/');

// The color says whether it is in sync, the shape what is on this device.
const Dot = ({ local, sync, help }) => (
  <span class="local" title={told(help)}>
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

  const wanted = useRef(); // what is chosen is listed, however many there are
  wanted.current = chosen;
  const onTheWay = (id, path) => { // also the directories above it
    const inside = path && `${path}/`;
    return wanted.current?.id === id && wanted.current.path.startsWith(inside) ? wanted.current.path.slice(inside.length).split('/')[0] : '';
  };
  const load = (id, path, name = '') => {
    const text = name || onTheWay(id, path);
    return ask('files.list', { id, path, text }).then(
      (listing) => setListings((old) => ({ ...old, [keyOf(id, path)]: listing })),
      (failed) => setListings((old) => ({ ...old, [keyOf(id, path)]: { entries: [], note: failed.message } })),
    );
  };
  const unfold = (id, path, name) => { setOpen((old) => new Set(old).add(keyOf(id, path))); return load(id, path, name); };
  const fold = (id, path) => setOpen((old) => { const next = new Set(old); next.delete(keyOf(id, path)); return next; });
  const toggle = (row) => (open.has(keyOf(row.id, row.path)) ? fold : unfold)(row.id, row.path);

  // Opens all directories above a file and chooses it.
  const reveal = async (id, path, dir = !path) => {
    setQuery('');
    const names = path ? path.split('/') : [];
    for (let at = 0; at <= Math.max(0, names.length - 1); at++) await unfold(id, names.slice(0, at).join('/'), names[at]);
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
    if (!listing) return rows.push({ key: `${id} ${path} wait`, depth, note: t('Reading') });
    if (listing.note) rows.push({ key: `${id} ${path} note`, depth, note: t(listing.note) });
    for (const entry of listing.entries) {
      const file = join(path, entry.name);
      const moving = state.transfers.find((one) => one.path === file && one.folderID === id);
      const status = moving && entry.sync === 'warning' ? { text: `Syncing ${moving.percent}%`, role: 'warning' } : entry.status;
      const row = { ...entry, status, key: keyOf(id, join(path, entry.name)), id, path: join(path, entry.name), depth };
      rows.push(row);
      if (row.dir && open.has(row.key)) add(id, row.path, depth + 1);
    }
    if (listing.more > 0) rows.push({ key: `${id} ${path} more`, depth, note: t('{n} more are not shown. Search finds them.', { n: listing.more }) });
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

  const itsRow = rows.find((row) => chosen && row.key === keyOf(chosen.id, chosen.path) && row.dir !== undefined);
  useEffect(() => { if (itsRow && !!itsRow.dir !== !!chosen.dir) setChosen({ ...chosen, dir: !!itsRow.dir }); }, [itsRow?.dir]);

  const latest = useRef(); // a held key is faster than the state
  latest.current = chosen;
  const choose = (row) => {
    latest.current = { id: row.id, path: row.path, dir: !!row.dir };
    setChosen(latest.current);
  };
  const browse = ({ id, path, dir }) => openFile(id, dir ? path : above(path), true);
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
    else if (event.key === (leftward() ? 'ArrowLeft' : 'ArrowRight')) {
      if (!row.dir) return; // on to the details
      if (!open.has(row.key)) unfold(row.id, row.path);
      else if (real[index + 1]?.depth > row.depth) choose(real[index + 1]);
    } else if (event.key === (leftward() ? 'ArrowRight' : 'ArrowLeft')) {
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
        <div class="finder"><SearchField label={t('Search all files')} value={query} set={setQuery} /></div>
        {waiting && <p class="empty">{t(searching)}</p>}
        {error && <p class="error">{t(error)}</p>}
        {!waiting && query.trim().length >= 2 && hits.length === 0 && !error && <p class="empty">{t('No file has a name like this.')}</p>}
        <div class="scroll">
        <div class="columns" aria-hidden="true">
          <span class="name">{t('Name')}</span><span class="count">{t('Files')}</span><span class="size">{t('Size')}</span><span class="local">{t('State')}</span>
        </div>
        <div class="tree" role="tree" aria-label={t('Files')} tabIndex={0} onKeyDown={onKeyDown}>
          {rows.map((row) => (row.note ? (
            // With anything but tree items in it, WebKit takes it for no tree.
            <p class="empty" role="treeitem" aria-level={row.depth + 1} key={row.key} style={{ paddingInlineStart: 30 + row.depth * 18 }}>{row.note}</p>
          ) : (
            <div key={row.key} class="file" role="treeitem" aria-label={row.name} aria-level={row.depth + 1}
              aria-expanded={row.dir ? open.has(row.key) : undefined}
              aria-selected={!!chosen && row.key === keyOf(chosen.id, chosen.path)}
              ref={chosen && row.key === keyOf(chosen.id, chosen.path) ? current : null}
              style={{ paddingInlineStart: 8 + row.depth * 18 }}
              onMouseDown={(event) => { choose(row); if (event.ctrlKey || event.metaKey) browse(row); }} onDblClick={() => (row.dir ? toggle(row) : openFile(row.id, row.path))}>
              <button class="fold" tabIndex={-1} aria-hidden={!row.dir} aria-label={t('Unfold {name}', { name: row.name })}
                style={{ visibility: row.dir ? 'visible' : 'hidden' }} onClick={() => toggle(row)}
                onDblClick={(event) => event.stopPropagation()}>
                <ChevronRight size={14} class={open.has(row.key) ? 'down' : ''} />
              </button>
              {row.dir ? (open.has(row.key) ? <FolderOpen size={16} /> : <Folder size={16} />) : <File size={16} />}
              <span class="name">{row.name}{row.where && <small> {row.where}</small>}</span>
              {row.status?.text && !(row.top && row.status.role === 'success') && <State {...row} />}
              <small class="count">{t(row.files)}</small>
              <small class="size">{t(row.size)}</small>
              {row.sync ? <Dot {...row} /> : <span class="local" />}
            </div>
          )))}
        </div>
        </div>
      </main>
      <aside class="about">
        {chosen ? <FileDetails key={keyOf(chosen.id, chosen.path)} {...{ chosen, state, openFile, openFolder, openDevice, reveal }}
          row={rows.find((row) => row.key === keyOf(chosen.id, chosen.path))} inSearch={query.trim().length >= 2} />
          : <Legend />}
      </aside>
    </>
  );
}

const Legend = () => (
  <>
    <h2>{t('Local and global')}</h2>
    <p>{rich('<b>Local</b> is what this device has. <b>Global</b> is the latest version in the cluster, of all devices. Syncthing compares the two and gets what differs.',
      { b: (text) => <b>{text}</b> })}</p>
    <dl class="legend">
      <div><dt><Dot local="yes" sync="success" /></dt><dd>{t('Up to date')}</dd></div>
      <div><dt><Dot local="old" sync="warning" /></dt><dd>{t('Out of sync, another version is here')}</dd></div>
      <div><dt><Dot local="" sync="warning" /></dt><dd>{t('Out of sync, not here')}</dd></div>
      <div><dt><Dot local="yes" sync="error" /></dt><dd>{t('Failed or stopped')}</dd></div>
      <div><dt><Dot local="yes" sync="muted" /></dt><dd>{t('Not compared: ignored, paused, or not shared')}</dd></div>
    </dl>
    <p class="empty">{t('A folder shows what is wrong inside it. Hover over a dot to see more.')}</p>
  </>
);

function FileDetails({ chosen, row, state, openFile, openFolder, openDevice, reveal, inSearch }) {
  const { id, path } = chosen;
  const dir = row?.dir ?? chosen.dir;
  const folder = state.folders.find((one) => one.id === id);
  const [info, setInfo] = useState(null);
  const [error, setError] = useState('');
  useEffect(() => {
    if (dir) setInfo(null);
    else ask('files.info', { id, path }).then((next) => { setInfo(next); setError(''); }, (failed) => setError(failed.message));
  }, [folder?.sequence, folder?.need, folder?.status.text, dir]);
  const title = path ? baseName(path) : folder?.label;
  const moving = state.transfers.find((one) => one.path === path && one.folderID === id);
  return (
    <>
      <header class={inSearch ? 'wraps' : ''}>
        <h2 class="name" title={title}>{title}</h2>
        {!dir && <Button onClick={() => openFile(id, path)}>{t('Open')}</Button>}
        <Button onClick={() => openFile(id, dir ? path : above(path), true)}>{t('Open Folder')}</Button>
        {inSearch && <Button onClick={() => reveal(id, path, dir)}>{t('Show in Tree')}</Button>}
        {!path && <Button onClick={() => openFolder(id)}>{t('Details')}</Button>}
      </header>
      <p class="empty">{join(folder?.label ?? id, dir ? path : above(path))}</p>
      {error && <p class="error">{t(error)}</p>}
      {row?.status?.text && <State status={row.status} />}
      {(dir || row?.status?.text) && <div class="help"><Lines text={told(row?.help)} /></div>}
      {info && (
        <>
          {!row?.status?.text && <p>{t(info.text)}</p>}
          <div class="compare">
            <Version title={t('Local')} text={t('this device')} of={info.local} />
            {info.same ? <Equal class="success" size={26} aria-label={t('the same')} /> : <EqualNot class="warning" size={26} aria-label={t('different')} />}
            <Version title={t('Global')} text={t('all devices')} of={info.global} />
            {moving && !info.same && row?.sync !== 'error' && <TransferBar of={moving} />}
          </div>
          <h3>{t('Can be fetched from')}</h3>
          {info.available.map((one) => (
            <Button key={one.id} kind="link name" title={t('Go to device: {name}', { name: one.name })} onClick={() => openDevice(one.id)}>{one.name}</Button>
          ))}
          {info.available.length === 0 && <p class="empty">{t('No connected device has this version.')}</p>}
        </>
      )}
    </>
  );
}

const Version = ({ title, text, of }) => (
  <div class={of.exists ? 'version' : 'version missing'}>
    <span><strong>{title}</strong> <span class="empty">({text})</span></span>
    {of.exists ? <><span>{t(of.size)}</span><span>{t(of.when)}</span></> : <span>{t('Not there')}</span>}
    {of.by && <span title={t('The device where this version of the file was made')}>{t('last changed by: {name}', { name: of.by })}</span>}
  </div>
);
