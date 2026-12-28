import type { Token, Tokens } from 'marked';
import type { Source } from '../../api/localai/internal/agent';
import { t } from '../../lib/translate';
import { plainMath } from './plain-math';
import { decoded, readMarkdown } from './read-markdown';
import { plain } from './step-text';

/*
 * An answer as a file. Go makes Word, PDF and CSV of a simple page, so that a file has the same form as the bubble.
 * As there, only known tokens become elements, and links and pictures are words.
 */

const escaped = (text: string) => decoded(text).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

/** The whole answer in Markdown. The pages it refers to as [1] stand below it, because a file has no buttons. */
export function answerText(text: string, sources: Source[]): string {
  const words = plainMath(text).trim();
  if (sources.length === 0) return words;
  const list = sources.map(({ n, title, host, url }) => `- [${n}] ${plain(title || host).replace(/\s+/g, ' ')}: ${url}`);
  return `${words}\n\n## ${t('web.sources')}\n\n${list.join('\n')}`;
}

export function answerPage(text: string): string {
  const tokens = readMarkdown(text);
  return tokens ? tokens.map(block).join('\n') : `<pre>${escaped(text)}</pre>`;
}

/** Also finds a table inside a list or a quote. */
export function hasTable(text: string): boolean {
  if (!text.includes('|')) return false;
  const within = (tokens: Token[]): boolean =>
    tokens.some((token) => token.type === 'table' || (token.type === 'list' ? (token as Tokens.List).items.some((item) => within(item.tokens)) : token.type === 'blockquote' && within(token.tokens ?? [])));
  return within(readMarkdown(text) ?? []);
}

const LONGEST_NAME = 60;

/** The first heading, or else the first words. */
export function answerName(text: string): string {
  const tokens = readMarkdown(text) ?? [];
  const from = tokens.find(({ type }) => type === 'heading') ?? tokens.find(({ type }) => type === 'paragraph');
  const words = wordsOf(from).replace(/\[\d{1,2}\]/g, '').replace(/\s+/g, ' ').trim();
  const short = words.length <= LONGEST_NAME ? words : words.slice(0, LONGEST_NAME + 1).replace(/\s+\S*$/, '').slice(0, LONGEST_NAME);
  // A dot at the end would stand beside the one of the ending.
  return short.replace(/[\s.,:;!?…-]+$/, '') || t('chat.file_name');
}

const wordsOf = (token?: Token): string => {
  if (!token) return '';
  if (token.type === 'br') return ' ';
  const inside = 'tokens' in token ? token.tokens : undefined;
  return inside ? inside.map(wordsOf).join('') : decoded('text' in token ? String(token.text) : token.raw);
};

function block(token: Token): string {
  switch (token.type) {
    case 'heading':
      return `<h${token.depth}>${inline(token)}</h${token.depth}>`;
    case 'paragraph':
      return `<p>${inline(token)}</p>`;
    case 'text': // the content of a tight list item
      return inline(token);
    case 'code':
      return `<pre><code>${literal(token.text)}</code></pre>`;
    case 'blockquote':
      return `<blockquote>${(token.tokens ?? []).map(block).join('')}</blockquote>`;
    case 'list': {
      const { ordered, start, items } = token as Tokens.List;
      const inside = items.map((item) => `<li>${item.task ? (item.checked ? '☑ ' : '☐ ') : ''}${item.tokens.map(block).join('')}</li>`).join('');
      return ordered ? `<ol start="${Number(start) || 1}">${inside}</ol>` : `<ul>${inside}</ul>`;
    }
    case 'table': {
      const { header, rows } = token as Tokens.Table;
      const line = (cells: Tokens.TableCell[], tag: string) => `<tr>${cells.map((cell) => `<${tag}${cell.align ? ` align="${cell.align}"` : ''}>${inline(cell)}</${tag}>`).join('')}</tr>`;
      return `<table><thead>${line(header, 'th')}</thead><tbody>${rows.map((row) => line(row, 'td')).join('')}</tbody></table>`;
    }
    case 'hr':
      return '<hr>';
    case 'space':
    case 'checkbox':
      return '';
    default:
      return `<p>${literal(token.raw.trim())}</p>`;
  }
}

/** What was written stays as it is, also "&lt;". */
const literal = (text: string) => text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

const inline = (from: { tokens?: Token[]; text?: string }): string => (from.tokens ? from.tokens.map(piece).join('') : escaped(from.text ?? ''));

function piece(token: Token): string {
  switch (token.type) {
    case 'strong':
      return `<b>${inline(token)}</b>`;
    case 'em':
      return `<i>${inline(token)}</i>`;
    case 'del':
      return `<s>${inline(token)}</s>`;
    case 'codespan':
      return `<code>${literal(token.text)}</code>`;
    case 'br':
      return '<br>';
    case 'link':
      return inline(token) + (decoded(token.text) === token.href || /^(\[\d{1,2}\])+$/.test(token.raw) ? '' : ` (${escaped(token.href)})`);
    case 'html':
      return /^<br\s*\/?>$/i.test(token.raw.trim()) ? '<br>' : literal(token.raw);
    case 'text':
      return inline(token);
    case 'image':
    case 'escape':
      return literal(token.text);
    default:
      return literal(token.raw);
  }
}
