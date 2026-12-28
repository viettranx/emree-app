import { Lexer, type Token } from 'marked';

/** The blocks of what a model wrote, or null when they are nested deeper than the parser can follow. */
export function readMarkdown(text: string): Token[] | null {
  try {
    return new Lexer({ gfm: true, breaks: true }).lex(text).filter((token) => token.type !== 'space');
  } catch {
    return null;
  }
}

const ENTITIES: Record<string, string> = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'", '&nbsp;': '\u00a0' };

/** The parser leaves these as they were written. */
export const decoded = (text: string) => text.replace(/&(?:amp|lt|gt|quot|#39|nbsp);/g, (entity) => ENTITIES[entity] ?? entity);
