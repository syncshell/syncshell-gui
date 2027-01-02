// The only file that knows about Wails.
import { Call, Clipboard, Events, Window } from '@wailsio/runtime';

export function follow(onState) {
  const newest = () => Call.ByName('main.Service.State').then(onState);
  Events.On('state', (event) => onState(event.data));
  // No states come while nobody sees the window, and nothing may move, see
  // hidden_linux.go.
  Events.On('hidden', ({ data }) => {
    document.documentElement.classList.toggle('hidden', data);
    if (!data) newest();
  });
  newest();
}

// Resolves to why it failed, or ''.
export function act(action, args = {}) {
  return Call.ByName('main.Service.Do', action, args).catch(String);
}

// Resolves to the answer or throws why there is none.
export async function ask(name, args = {}) {
  const { value, error } = await Call.ByName('main.Service.Ask', name, args);
  if (error) throw new Error(error);
  return value;
}

export const copy = (text) => Clipboard.SetText(text);

// Everything larger (1), smaller (-1) or as usual (0). It stays for the next start.
const sizes = [0.7, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2];
let size = Number(localStorage.getItem('zoom')) || 1;
if (size !== 1) Window.SetZoom(size);
export function zoom(step) {
  const next = step ? sizes[sizes.indexOf(size) + step] ?? size : 1;
  const left = size / next; // less room for everything
  if (step > 0 && (innerWidth * left < 620 || innerHeight * left < 380)) return;
  size = next;
  localStorage.setItem('zoom', size);
  Window.SetZoom(size);
}
