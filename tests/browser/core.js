// Stands in for core.js in a browser: the real core behind tests/browser/main.go.
const post = async (path, body) => (await fetch(path, { method: 'POST', body: JSON.stringify(body) })).json();

export function follow(onState) {
  new EventSource('/state').onmessage = (event) => onState(JSON.parse(event.data));
}

export const act = async (action, args = {}) => (await post('/do', { name: action, args })).error;

export async function ask(name, args = {}) {
  const { value, error } = await post('/ask', { name, args });
  if (error) throw new Error(error);
  return value;
}

export const copy = async () => {};
export const zoom = () => {};
