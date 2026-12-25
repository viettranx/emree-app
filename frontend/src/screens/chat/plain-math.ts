/*
 * Models write small sums as LaTeX, which nobody in an office can read. This turns it into the signs people use.
 * Anything it does not know completely stays exactly as it was written.
 */

const SIGNS: Record<string, string> = {
  times: '×', cdot: '·', div: '÷', pm: '±', approx: '≈', neq: '≠', ne: '≠', leq: '≤', le: '≤', geq: '≥', ge: '≥', equiv: '≡',
  rightarrow: '→', to: '→', leftarrow: '←', leftrightarrow: '↔', Rightarrow: '⇒', implies: '⇒', uparrow: '↑', downarrow: '↓',
  sum: '∑', infty: '∞', degree: '°', circ: '°', dots: '…', ldots: '…', cdots: '…', checkmark: '✓', bullet: '•',
  alpha: 'α', beta: 'β', delta: 'δ', Delta: 'Δ', lambda: 'λ', mu: 'μ', pi: 'π', sigma: 'σ', Sigma: 'Σ', omega: 'ω',
  left: '', right: '', quad: ' ', qquad: ' ',
};
const RAISED = '⁰¹²³⁴⁵⁶⁷⁸⁹';
const together = (part: string) => (/^[\p{L}\d.,]+$/u.test(part.trim()) ? part.trim() : `(${part.trim()})`);

function toSigns(math: string): string | null {
  let out = math;
  // From the inside out, so that a fraction may hold a text or another fraction.
  for (let before = ''; before !== out; ) {
    before = out;
    out = out
      .replace(/\\(?:text|textbf|mathrm|mathbf|operatorname)\s*\{([^{}]*)\}/g, '$1')
      .replace(/\\[dt]?frac\s*\{([^{}]*)\}\s*\{([^{}]*)\}/g, (_, top: string, under: string) => `${together(top)}/${together(under)}`)
      .replace(/\\sqrt\s*\{([^{}]*)\}/g, (_, inside: string) => `√${together(inside)}`)
      .replace(/\^(?:\{(\d+)\}|(\d))/g, (_, many?: string, single?: string) => [...(many ?? single ?? '')].map((digit) => RAISED[Number(digit)]).join(''));
  }
  out = out.replace(/\\([A-Za-z]+)/g, (raw, name: string) => SIGNS[name] ?? raw).replace(/\\([%$&#_{}])/g, '$1').replace(/\\[,;:! ]/g, ' ');
  return /\\|[{}^]/.test(out) ? null : out.replace(/ {2,}/g, ' ').trim();
}

// Between two dollar signs only what cannot be two prices: no space at the inside, no digit behind, and a sign of a sum in between.
const MATH = /\$\$([^$]+)\$\$|\\\[([\s\S]+?)\\\]|\\\((.+?)\\\)|\$(?=\S)([^$\n]*[^$\s])\$(?!\d)/g;
const CODE = /(```[\s\S]*?(?:```|$)|`[^`\n]*`)/;

export function plainMath(text: string): string {
  if (!/[$\\]/.test(text)) return text;
  return text
    .split(CODE)
    .map((part, i) =>
      i % 2 === 1
        ? part
        : part.replace(MATH, (raw: string, a?: string, b?: string, c?: string, single?: string) => {
            const math = a ?? b ?? c ?? single ?? '';
            if (single !== undefined && !/[\\=+<>^]|\d\s*[-*/]\s*\d/.test(single)) return raw;
            return toSigns(math) ?? raw;
          }),
    )
    .join('');
}
