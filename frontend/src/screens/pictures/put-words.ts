/** Words that the app writes on a picture. The models for pictures cannot spell Vietnamese. Lengths are parts of the picture, so that they hold for any size of it. */
export type Words = {
  text: string;
  /** The middle of the box. */
  x: number;
  y: number;
  /** Of a letter, in parts of the shorter side. */
  size: number;
  /** How wide the box may get before a new line begins. */
  wide: number;
  /** In degrees, clockwise. */
  turn: number;
  plate: 'light' | 'dark' | 'none';
};
/** How large the drawn box is, in parts of the picture. */
export type Box = { wide: number; high: number };

export const SMALLEST = 0.02;
export const LARGEST = 0.3;
const LOOK = { light: { plate: 'rgba(255,255,255,.86)', ink: '#3a2214' }, dark: { plate: 'rgba(0,0,0,.66)', ink: '#fff' }, none: { plate: '', ink: '#fff' } };
const PADDING = 1.4; // letters, both sides together

function wrap(pen: CanvasRenderingContext2D, text: string, widest: number): string[] {
  return text.split('\n').flatMap((line) => {
    const lines: string[] = [];
    for (const word of line.split(/\s+/).filter(Boolean)) {
      const longer = lines.length ? `${lines.at(-1)} ${word}` : word;
      if (lines.length && pen.measureText(longer).width <= widest) lines[lines.length - 1] = longer;
      else lines.push(word);
    }
    return lines;
  });
}

/** Draws the words, and nothing else, on a canvas of the size of the picture. Answers the box they take. */
export function putWords(canvas: HTMLCanvasElement, { text, x, y, size, wide, turn, plate }: Words, font: string): Box | null {
  const pen = canvas.getContext('2d');
  if (!pen) return null;
  const { width, height } = canvas;
  pen.clearRect(0, 0, width, height);
  if (!text.trim()) return null;
  let letter = Math.min(width, height) * size;
  let lines: string[] = [];
  let widest = 0;
  // Smaller letters until everything fits on the picture, also one long word.
  for (; letter > 8; letter *= 0.95) {
    pen.font = `700 ${letter}px ${font}`;
    lines = wrap(pen, text, width * wide - PADDING * letter);
    widest = Math.max(...lines.map((line) => pen.measureText(line).width));
    if (widest + PADDING * letter <= width && lines.length * letter * 1.3 + letter * 0.7 <= height) break;
  }
  // Lines of about the same length look better than one word alone in the last.
  for (let narrower = widest * 0.97; ; narrower *= 0.97) {
    const other = wrap(pen, text, narrower);
    const longest = Math.max(...other.map((one) => pen.measureText(one).width));
    if (other.length > lines.length || longest > narrower) break;
    [lines, widest] = [other, longest];
  }
  const line = letter * 1.3;
  const box = { wide: widest + letter * PADDING, high: lines.length * line + letter * 0.7 };
  const look = LOOK[plate];
  pen.save();
  pen.translate(x * width, y * height);
  pen.rotate((turn * Math.PI) / 180);
  if (look.plate) {
    pen.fillStyle = look.plate;
    pen.beginPath();
    pen.roundRect(-box.wide / 2, -box.high / 2, box.wide, box.high, letter * 0.35);
    pen.fill();
  }
  pen.textAlign = 'center';
  pen.textBaseline = 'middle';
  pen.fillStyle = look.ink;
  pen.shadowColor = look.plate ? 'transparent' : 'rgba(0,0,0,.75)';
  pen.shadowBlur = letter * 0.25;
  lines.forEach((one, i) => pen.fillText(one, 0, -box.high / 2 + letter * 0.35 + (i + 0.54) * line));
  pen.restore();
  return { wide: box.wide / width, high: box.high / height };
}
