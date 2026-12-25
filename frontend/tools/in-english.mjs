// With --lang=en the tools show the app in English, although every script finds things by their Vietnamese names.
// The names are looked up in the texts of the page and of the Go side, so nothing is written twice.
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

export const ENGLISH = process.argv.includes('--lang=en');
const read = (path) => JSON.parse(readFileSync(join(import.meta.dirname, path), 'utf8'));
const GO = '../../internal/lang/en';

const vi = read('../src/i18n/vi.json');
const en = read('../src/i18n/en.json');
const go = ENGLISH ? Object.assign({}, ...readdirSync(join(import.meta.dirname, GO)).filter((name) => name.endsWith('.json')).map((name) => read(`${GO}/${name}`))) : {};
/** Names that a script gives only in part, across the borders of a {part}. */
const PIECES = [['Nguồn 3', 'Source 3'], ['Mô hình:', 'Model:'], ['ẩn “Tỷ trọng theo kênh”', `select to hide “${said('Tỷ trọng theo kênh')}”`], ['hiện “Tỷ trọng theo kênh”', `select to show “${said('Tỷ trọng theo kênh')}”`], ['Đổi Biên bản tiếng Việt', `Changed ${said('Biên bản tiếng Việt')}`]];
const PAIRS = [...PIECES, ...Object.keys(vi).map((key) => [vi[key], en[key]]), ...Object.entries(go)];

const escaped = (text) => text.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&');
const PART = /\{(\w+)(?:\|([^{}|]*)\|([^{}|]*))?\}/g;
/** A text with parts as a pattern: each {part} becomes what `part` gives for it. */
const pattern = (text, part) => {
  let out = '';
  let at = 0;
  for (const found of text.matchAll(PART)) {
    out += escaped(text.slice(at, found.index)) + part(found);
    at = found.index + found[0].length;
  }
  return out + escaped(text.slice(at));
};
const anything = ([, , one, many]) => (one === undefined ? '.*' : `(?:${escaped(one)}|${escaped(many)})`);

/** Numbers are written the other way round in English. */
const itself = (name) => escaped(name).replace(/(\d)(?:,|\\\.)(?=\d)/g, '$1[.,]');
/**
 * What a Vietnamese name may be called in English, as patterns. Always with the name itself: much of what the fake Go side says is what a person wrote.
 * whole: not as a piece of a longer text. first: only as its beginning.
 */
function patternsOf(name, whole, first) {
  const out = new Set([itself(name), itself(name.split(/(: ?)/).map(said).join(''))]); // "Column: value" is said by the Go side, each half by itself
  const low = name.toLowerCase();
  for (const [text, english] of PAIRS) {
    if (text === name || (!whole && low.length > 2 && (first ? text.toLowerCase().startsWith(low) : text.toLowerCase().includes(low)))) out.add(pattern(english, anything));
    if (!text.includes('{') || !text.replace(PART, '').trim()) continue;
    const names = [];
    const found = new RegExp(`^${pattern(text, ([, part]) => (names.push(part), '(.+)'))}$`).exec(name);
    if (!found) continue;
    const values = Object.fromEntries(names.map((part, i) => [part, found[i + 1]]));
    out.add(pattern(english, (part) => (part[2] !== undefined ? anything(part) : `(?:${patternsOf(values[part[1]], true).join('|')})`)));
  }
  return [...out].filter((one) => one && one !== '.*');
}

/** "^A|B$" and "^(A|B)$" in English: the anchors stay round each name. */
function inEnglish({ source }) {
  const [, start = '', group, rest = '', end = ''] = /^(\^?)\((.*)\)(.*?)(\$?)$/.exec(source) ?? [];
  const pieces = group ? group.split('|').map((one) => `${start}${one}${rest}${end}`) : source.split('|');
  return new RegExp(pieces.map((piece) => {
    const [, first, name, last] = /^(\^?)(.*?)(\$?)$/.exec(piece);
    return `${first}(?:${patternsOf(name, !!first && !!last, !!first).join('|')})${last}`;
  }).join('|'), 'i');
}

/** What Playwright takes as a name, in English. A plain text is part of the name in any case, an exact one the whole of it. */
function named(name, exact) {
  if (name instanceof RegExp) return inEnglish(name);
  if (typeof name !== 'string' || !name) return name;
  const all = `(?:${patternsOf(name, !!exact).join('|')})`;
  return exact ? new RegExp(`^\\s*${all}\\s*$`) : new RegExp(all, 'i');
}
const labelled = (selector) => selector.replace(/\[aria-label(\^?)="([^"]*)"\]/g, (whole, first, name) => {
  const others = PAIRS.filter(([text]) => (first ? text.startsWith(name) : text === name)).map(([, text]) => `[aria-label${first}="${text}"]`);
  return `:is(${[whole, ...others].join(',')})`;
});

let done = false;
/** From now on every page and every place in it is asked for by Vietnamese names and finds the English ones. */
export function findInEnglish(page) {
  if (done || !ENGLISH) return;
  done = true;
  for (const one of [Object.getPrototypeOf(page), Object.getPrototypeOf(page.locator('body'))]) {
    const { getByRole, getByText, getByLabel, locator, filter } = one;
    one.getByRole = function (role, options = {}) {
      return getByRole.call(this, role, { ...options, name: named(options.name, options.exact) });
    };
    for (const [key, was] of Object.entries({ getByText, getByLabel })) one[key] = function (text, options = {}) { return was.call(this, named(text, options.exact), options); };
    one.locator = function (selector, options) {
      return locator.call(this, typeof selector === 'string' ? labelled(selector) : selector, options);
    };
    if (filter) one.filter = function (options) { return filter.call(this, { ...options, ...(options.hasText && { hasText: named(options.hasText, false) }) }); };
  }
}

/** What the fake Go side answers, with every text that Go has in English. Like lang.Data in internal/lang. */
export function said(value) {
  if (!ENGLISH) return value;
  if (typeof value === 'string') return Object.hasOwn(go, value) ? go[value].split('|')[0] : value;
  if (Array.isArray(value)) return value.map(said);
  if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([key, one]) => [key, said(one)]));
  return value;
}
