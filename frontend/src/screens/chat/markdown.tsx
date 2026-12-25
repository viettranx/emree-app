import { Square, SquareCheckBig } from 'lucide-react';
import { Lexer, type Token, type Tokens } from 'marked';
import { Fragment, memo, useMemo, type ReactNode } from 'react';
import { Caret } from '../../components/caret';
import { withCitations } from './cite';
import { CodeBlock } from './code-block';

/*
 * What a model writes is untrusted. Only the tokens named here become elements, always through React:
 * A new line stays a new line, as in the address under a letter.
 * HTML is shown as the characters it is made of, links and pictures as text, and nothing is ever loaded.
 */

export function Markdown({ text, writing = false }: { text: string; writing?: boolean }) {
  const blocks = useMemo(() => {
    try {
      return new Lexer({ gfm: true, breaks: true }).lex(text).filter((token) => token.type !== 'space');
    } catch {
      return null; // nested deeper than the parser can follow
    }
  }, [text]);
  if (!blocks) return <p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{text}</p>;
  if (blocks.length === 0) return writing ? <Caret /> : null;
  return (
    <div className="flex min-w-0 flex-col gap-2.5 text-wrap leading-[1.65] [overflow-wrap:anywhere]">
      {/* Text is only ever added at the end, so the position is a safe key. */}
      {blocks.map((token, i) => <Block key={i} token={token} tail={writing && i === blocks.length - 1} />)}
    </div>
  );
}

/** Finished blocks are not drawn again while the answer goes on below them. */
const Block = memo(
  ({ token, tail }: { token: Token; tail: boolean }) => block(token, tail),
  (before, now) => before.token.raw === now.token.raw && before.token.type === now.token.type && before.tail === now.tail,
);

const HEADING = ['text-[17px]', 'text-[16px]', 'text-[15px]'];

/** tail: the text is still being written and ends in this block. */
function block(token: Token, tail: boolean): ReactNode {
  switch (token.type) {
    case 'heading':
      // The page has its own heading levels; these only look like headings to the eye and say so to a screen reader.
      return <p role="heading" aria-level={Math.min(token.depth + 2, 6)} className={`mt-1 font-semibold ${HEADING[token.depth - 1] ?? 'text-body'}`}>{inline(token, tail)}</p>;
    case 'paragraph':
      return <p>{inline(token, tail)}</p>;
    case 'text': // the content of a tight list item
      return <span>{inline(token, tail)}</span>;
    case 'code':
      return <CodeBlock code={token.text} language={token.lang ?? ''} caret={tail && <Caret />} />;
    case 'blockquote':
      return <blockquote className="flex flex-col gap-2 border-l-2 border-accent/35 pl-3.5 text-text-secondary">{blocks(token.tokens, tail)}</blockquote>;
    case 'list':
      return <List list={token as Tokens.List} tail={tail} />;
    case 'table':
      return <Table table={token as Tokens.Table} tail={tail} />;
    case 'hr':
      return <hr className="border-border" />;
    case 'space':
    case 'checkbox':
      return null;
    default:
      return <p className="whitespace-pre-wrap">{token.raw.trim()}{tail && <Caret />}</p>;
  }
}

const blocks = (tokens: Token[] = [], tail: boolean) => {
  const shown = tokens.filter((token) => token.type !== 'space');
  if (shown.length === 0 && tail) return <Caret />;
  return shown.map((token, i) => <Fragment key={i}>{block(token, tail && i === shown.length - 1)}</Fragment>);
};

function List({ list, tail }: { list: Tokens.List; tail: boolean }) {
  const Tag = list.ordered ? 'ol' : 'ul';
  const first = list.ordered && list.start ? list.start : 1;
  return (
    <Tag className="flex flex-col gap-1">
      {list.items.map((item, i) => (
        <li key={i} className="flex gap-2">
          {item.task ? (
            <Task done={item.checked ?? false} />
          ) : list.ordered ? (
            <span className="shrink-0 tabular-nums text-text-secondary">{first + i}.</span>
          ) : (
            <span aria-hidden className="mt-[9px] size-[5px] shrink-0 rounded-full bg-accent" />
          )}
          <div className="flex min-w-0 flex-1 flex-col gap-1">{blocks(item.tokens, tail && i === list.items.length - 1)}</div>
        </li>
      ))}
    </Tag>
  );
}

function Task({ done }: { done: boolean }) {
  const Icon = done ? SquareCheckBig : Square;
  return <Icon aria-hidden className={`mt-1 size-4 shrink-0 ${done ? 'text-accent' : 'text-text-muted'}`} />;
}

function Table({ table, tail }: { table: Tokens.Table; tail: boolean }) {
  const align = (cell: Tokens.TableCell) => (cell.align === 'right' ? 'text-right tabular-nums' : cell.align === 'center' ? 'text-center' : 'text-left');
  return (
    <div data-may-scroll tabIndex={0} className="overflow-x-auto rounded-xl border border-border bg-surface-primary">
      <table className="w-full border-collapse text-[13px] [overflow-wrap:normal]">
        <thead>
          <tr>
            {table.header.map((cell, i) => <th key={i} className={`border-b border-border px-3 py-2 font-semibold text-text-secondary ${align(cell)}`}>{inline(cell)}</th>)}
          </tr>
        </thead>
        <tbody className="[&>tr:last-child>td]:border-b-0">
          {table.rows.map((row, r) => (
            <tr key={r}>
              {row.map((cell, i) => (
                <td key={i} className={`border-b border-border px-3 py-2 align-top ${align(cell)}`}>
                  {inline(cell, tail && r === table.rows.length - 1 && i === row.length - 1)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const ENTITIES: Record<string, string> = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'", '&nbsp;': '\u00a0' };
const plain = (text: string) => text.replace(/&(?:amp|lt|gt|quot|#39|nbsp);/g, (entity) => ENTITIES[entity] ?? entity);

function inline(from: { tokens?: Token[]; text?: string }, tail = false): ReactNode {
  return (
    <>
      {from.tokens ? from.tokens.map((token, i) => <Fragment key={i}>{piece(token)}</Fragment>) : withCitations(plain(from.text ?? ''))}
      {tail && <Caret />}
    </>
  );
}

function piece(token: Token): ReactNode {
  switch (token.type) {
    case 'strong':
      return <b className="font-semibold">{inline(token)}</b>;
    case 'em':
      return <em>{inline(token)}</em>;
    case 'del':
      return <del>{inline(token)}</del>;
    case 'codespan':
      return <code className="rounded bg-surface-tertiary px-1 py-0.5 font-mono text-[12.5px]">{token.text}</code>;
    case 'br':
      return <br />;
    case 'link': {
      // A model may write its sources as a list of addresses, which would make a link of each [1].
      if (/^(\[\d{1,2}\])+$/.test(token.raw)) return withCitations(token.raw);
      // The address is written out: the person sees where it leads and can copy it.
      const shown = plain(token.text);
      return <>{inline(token)}{shown !== token.href && <span className="text-text-muted"> ({token.href})</span>}</>;
    }
    case 'image':
      return token.text;
    case 'html':
      return /^<br\s*\/?>$/i.test(token.raw.trim()) ? <br /> : token.raw;
    case 'escape':
      return token.text;
    case 'text':
      return inline(token);
    default:
      return token.raw;
  }
}
