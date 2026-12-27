// The only file that knows about Wails.
import { Call, Clipboard, Events } from '@wailsio/runtime';

export function follow(onState) {
  Events.On('state', (event) => onState(event.data));
  Call.ByName('main.Service.State').then(onState);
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
