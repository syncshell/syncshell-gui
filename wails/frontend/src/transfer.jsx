// How much of the latest version of a file is here, and where it came from. It
// goes from the local to the global box above it.
import { useLayoutEffect, useRef, useState } from 'preact/hooks';

import { t } from './i18n.js';

export function TransferBar({ of }) {
  const [over, setOver] = useState(false);
  const bar = useRef();
  const legend = useRef();
  // Not one of the usual tips: those close when their text changes, and this one
  // counts while it is open.
  useLayoutEffect(() => {
    if (!over) return;
    legend.current.showPopover();
    const at = bar.current.getBoundingClientRect();
    const { width, height } = legend.current.getBoundingClientRect();
    const below = at.bottom + 8 + height < innerHeight; // above, it would cover the boxes
    legend.current.style.left = `${Math.max(6, Math.min(at.left + (at.width - width) / 2, innerWidth - width - 6))}px`;
    legend.current.style.top = `${below ? at.bottom + 8 : at.top - height - 8}px`;
  }, [over, of.parts.length]);
  return (
    <>
      <div class="transfer-bar" ref={bar} role="progressbar" tabIndex={0} aria-label={t('Syncing')} aria-valuetext={t(of.text)}
        aria-valuemin={0} aria-valuemax={100} aria-valuenow={of.percent}
        onPointerEnter={() => setOver(true)} onPointerLeave={() => setOver(false)} onFocus={() => setOver(true)} onBlur={() => setOver(false)}>
        {of.parts.map(({ kind, percent }) => <span key={kind} class={kind} style={{ width: `${percent}%` }} />)}
      </div>
      {over && (
        <div class="tip parts" popover="manual" ref={legend} role="tooltip">
          {of.parts.map(({ kind, label, percent }) => (
            <p key={kind}><span><i class={kind} />{t(label)}</span><span>{Math.round(percent)}%</span></p>
          ))}
          <p><span>{t('Syncing')}</span><span>{t(of.text)}</span></p>
        </div>
      )}
    </>
  );
}
