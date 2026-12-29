// The window in the language of its user. English is the source: the core and
// the page only know English, and compare it, so a text is translated when it is
// shown and never before. What is not in a language stays English. Names of
// folders, files and devices never come here.
const files = import.meta.glob(['./languages/*.json', '!./languages/en.json']);

// Each in its own words, for the settings.
export const languages = {
  en: 'English', ar: 'العربية', be: 'Беларуская', bn: 'বাংলা', de: 'Deutsch', es: 'Español', fr: 'Français', hi: 'हिन्दी',
  id: 'Bahasa Indonesia', it: 'Italiano', 'pt-BR': 'Português (Brasil)', ru: 'Русский', tr: 'Türkçe', uk: 'Українська',
  ur: 'اردو', 'zh-CN': '简体中文', 'zh-TW': '繁體中文',
};

let language = 'en', messages = {}, patterns = [], plural, whole, tenths;

// The language of the system, or the closest one there is.
function fitting(wanted) {
  for (const one of wanted) {
    const [short, region = ''] = one.split(/[-_]/);
    if (short === 'zh') return /^(TW|HK|MO|Hant)$/.test(region) || /Hant/.test(one) ? 'zh-TW' : 'zh-CN';
    const found = [one, short, `${short}-BR`].find((name) => languages[name]);
    if (found) return found;
  }
  return 'en';
}

// Resolves when t speaks it. chosen is empty for the first of the system.
export async function speak(chosen, system = []) {
  const next = languages[chosen] ? chosen : fitting(system.length ? system : navigator.languages);
  const loaded = next === 'en' ? {} : (await files[`./languages/${next}.json`]()).default;
  language = next;
  messages = loaded;
  plural = new Intl.PluralRules(next);
  whole = new Intl.NumberFormat(next, { numberingSystem: 'latn' });
  tenths = new Intl.NumberFormat(next, { numberingSystem: 'latn', minimumFractionDigits: 1 });
  // The longest first, as it says the most about what it fits.
  patterns = Object.keys(loaded).filter((key) => key.includes('{')).sort((a, b) => b.length - a.length).map((key) => ({
    key, names: [...key.matchAll(/{(\w+)}/g)].map(([, name]) => name),
    fits: new RegExp(`^${key.split(/{\w+}/).map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
      .reduce((all, part, at) => `${all}${kinds[[...key.matchAll(/{(\w+)}/g)][at - 1][1]] ?? '(.+)'}${part}`)}$`),
  }));
  document.documentElement.lang = next;
  document.documentElement.dir = leftward() ? 'rtl' : 'ltr';
}

// Whether somebody who speaks the language has read it all.
export const checked = () => ['en', 'de'].includes(language);

// Whether it is written to the left. Then the whole window is mirrored.
export const leftward = () => language === 'ar' || language === 'ur';

// Something in another script, which must not take its surroundings along.
const apart = (text, mark = '\u2068') => (leftward() ? `${mark}${text}\u2069` : text);

// What a placeholder stands for. {n} is a number and chooses the plural, {size}
// has a unit. The nested ones are texts of their own. All others are names or
// words of Syncthing, which stay as they are.
const amount = String.raw`[\d,.]+ (?:B|KiB|MiB|GiB|TiB)(?:/s)?`;
const integer = String.raw`([\d,]+)`;
const kinds = { n: integer, hours: integer, size: `(${amount})`, total: `(${amount})` };
const nested = ['part', 'more', 'paused', 'when', 'error'];
const digits = (text) => (/\./.test(text) ? tenths : whole).format(Number(String(text).replaceAll(',', '')));
const shown = (name, value) => {
  if (name === 'n' || name === 'hours') return digits(value);
  if (name === 'size' || name === 'total') return apart(String(value).replace(/^[\d,.]+/, digits), '\u2066');
  const said = nested.includes(name) ? t(value) : value;
  return said === value ? apart(value) : said;
};

// In a text that is written to the left, "-1" would become "1-". Placeholders and
// marks are only in it to be left out.
const latin = /{\w+}|<\/?\w>|[-%/]?[A-Za-z0-9][\w.:/@%=+-]*(?: [A-Za-z0-9][\w.:/@%=+-]*)*/g;

const fill = (entry, key, values) => {
  const text = typeof entry === 'object' ? entry[plural.select(Number(String(values.n).replaceAll(',', '')))] ?? entry.other : entry;
  return (leftward() ? text.replace(latin, (one) => (/^[{<]/.test(one) ? one : apart(one, '\u2066'))) : text)
    .replace(/{(\w+)}/g, (all, name) => (name in values ? shown(name, values[name]) : all));
};

// With values, text is a template: t('Remove {name}?', { name }). Without, it can
// also be a finished sentence of the core, which finds its template by itself.
export function t(text, values) {
  if (!text) return text;
  if (language === 'en') return values ? text.replace(/{(\w+)}/g, (all, name) => values[name] ?? all) : text;
  if (messages[text] !== undefined) return fill(messages[text], text, values ?? {});
  if (values) return text.replace(/{(\w+)}/g, (all, name) => (name in values ? shown(name, values[name]) : all));
  if (text.includes('\n')) return text.split('\n').map((line) => t(line)).join('\n');
  if (new RegExp(`^${amount}$`).test(text)) return shown('size', text);
  if (/^\d{4}-\d\d-\d\d/.test(text)) return apart(text, '\u2066');
  for (const { key, names, fits } of patterns) {
    const found = fits.exec(text);
    if (found) return fill(messages[key], key, Object.fromEntries(names.map((name, at) => [name, found[at + 1]])));
  }
  return text;
}

// A text with marks in it, like "see <a>the site</a>". marks says what each becomes.
export const rich = (text, marks) => t(text).split(/(<(\w)>.*?<\/\2>)/).flatMap((part, at, all) => (
  at % 3 === 1 ? [marks[all[at + 1]](part.slice(3, -4))] : at % 3 === 0 ? [part] : []));
