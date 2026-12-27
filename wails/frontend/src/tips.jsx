// Shows every title in our own look, because the system's has no colors and no
// columns. The attribute stays the source, so screen readers know it, too.
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';

export function Tips() {
  const [tip, setTip] = useState(null); // { text, x, y }
  const box = useRef();

  useEffect(() => {
    let over, timer; // the element, without its title while the mouse is on it
    const leave = () => {
      clearTimeout(timer);
      if (over && !over.title) over.title = over.dataset.tip;
      over = null;
      setTip(null);
    };
    const enter = (event) => {
      const next = event.target.closest?.('[title], [data-tip]');
      if (next === over) return;
      leave();
      if (!next?.title) return;
      over = next;
      over.dataset.tip = over.title;
      over.removeAttribute('title');
      const text = over.dataset.tip;
      const at = { x: event.clientX, y: event.clientY };
      const move = ({ clientX, clientY }) => Object.assign(at, { x: clientX, y: clientY });
      next.addEventListener('pointermove', move);
      timer = setTimeout(() => { next.removeEventListener('pointermove', move); setTip({ text, ...at }); }, 500);
    };
    const hide = ['pointerdown', 'keydown', 'wheel', 'blur'];
    addEventListener('pointerover', enter);
    document.documentElement.addEventListener('pointerleave', leave);
    hide.forEach((name) => addEventListener(name, leave, true));
    return () => {
      removeEventListener('pointerover', enter);
      document.documentElement.removeEventListener('pointerleave', leave);
      hide.forEach((name) => removeEventListener(name, leave, true));
    };
  }, []);

  useLayoutEffect(() => {
    if (!tip) return;
    box.current.showPopover(); // also above an open dialog
    const { width, height } = box.current.getBoundingClientRect();
    const below = tip.y + 18 + height < innerHeight;
    box.current.style.left = `${Math.max(6, Math.min(tip.x + 10, innerWidth - width - 6))}px`;
    box.current.style.top = `${below ? tip.y + 18 : Math.max(6, tip.y - height - 8)}px`;
  }, [tip]);

  if (!tip) return null;
  // "Name:" and then "Keys: what they do" become a heading and two columns.
  const [head, ...rest] = tip.text.split('\n');
  const keys = rest.length > 0 && head.endsWith(':') && rest.every((line) => /^[^:]*[Cc]lick[^:]*: /.test(line));
  return (
    <div class="tip" popover="manual" ref={box} aria-hidden="true">
      {!keys ? tip.text : (
        <>
          <strong>{head}</strong>
          {rest.map((line) => {
            const at = line.indexOf(': ') + 1;
            return <p key={line}><span>{line.slice(0, at)}</span><span>{line.slice(at)}</span></p>;
          })}
        </>
      )}
    </div>
  );
}
