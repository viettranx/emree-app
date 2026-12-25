// Runs inside the page: returns text that is cut, too small or too faint, and controls that are native.
export function findLayoutFaults() {
  const faults = new Set();
  const name = (e) => `<${e.tagName.toLowerCase()}> "${(e.textContent || e.getAttribute('aria-label') || '').trim().slice(0, 50)}"`;
  const canvas = new OffscreenCanvas(1, 1).getContext('2d', { willReadFrequently: true });
  const rgba = (colour) => {
    canvas.clearRect(0, 0, 1, 1);
    canvas.fillStyle = colour;
    canvas.fillRect(0, 0, 1, 1);
    const [r, g, b, a] = canvas.getImageData(0, 0, 1, 1).data;
    return [r, g, b, a / 255];
  };
  const light = (c) => c.slice(0, 3).map((v) => (v / 255 <= 0.03928 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4)).reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0);
  const ratio = (a, b) => (Math.max(light(a), light(b)) + 0.05) / (Math.min(light(a), light(b)) + 0.05);
  const base = document.documentElement.classList.contains('dark') ? [14, 15, 17] : [247, 247, 245];
  const background = (element) => {
    const layers = [];
    for (let e = element; e; e = e.parentElement) {
      const colour = rgba(getComputedStyle(e).backgroundColor);
      if (colour[3] > 0) layers.push(colour);
      if (colour[3] === 1) break;
    }
    return layers.reverse().reduce((under, c) => under.map((v, i) => v * (1 - c[3]) + c[i] * c[3]), base);
  };

  // One that is hidden behind a drawn control only serves the keyboard and screen readers.
  if (document.querySelector('select, input[type=checkbox]:not(.sr-only), input[type=radio]:not(.sr-only)')) faults.add('native control');
  for (const image of document.images) if (image.complete && !image.naturalWidth) faults.add(`broken picture ${image.src}`);
  const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let node = texts.nextNode(); node; node = texts.nextNode()) {
    const e = node.parentElement;
    if (!node.textContent.trim() || !e || /SCRIPT|STYLE|TITLE/.test(e.tagName)) continue;
    const style = getComputedStyle(e);
    const size = parseFloat(style.fontSize);
    if (size < (e.closest('[data-small]') ? 11 : 12)) faults.add(`small text ${size} ${name(e)}`);
    const behindDialog = e.closest('#win')?.inert;
    if (!behindDialog && !e.closest(':disabled')) {
      const seen = ratio(rgba(style.color), background(e));
      if (seen < (size >= 24 || (size >= 18.66 && style.fontWeight >= 700) ? 3 : 4.5)) faults.add(`low contrast ${seen.toFixed(2)} ${name(e)}`);
    }
    const range = document.createRange();
    range.selectNodeContents(node);
    // Of a shortened text only the part inside its own box is seen.
    const boxes = style.textOverflow === 'ellipsis' ? [e.getBoundingClientRect()] : range.getClientRects();
    for (const box of boxes) if (!e.closest('[data-may-scroll], .sr-only')) if (box.right > innerWidth + 1 || box.left < -1) faults.add(`outside the window ${name(e)}`);
  }
  for (const e of document.body.querySelectorAll('*')) {
    if (e.closest('svg, .sr-only') || !e.getBoundingClientRect().width || !e.textContent.trim()) continue;
    const style = getComputedStyle(e);
    // Tables and code may scroll sideways; a shortened title has its whole text in its tooltip.
    const meant = e.closest('[data-may-scroll]') || e.title || e.closest('[data-tip]');
    if (!meant && style.overflowX !== 'visible' && e.scrollWidth > e.clientWidth + 1) faults.add(`cut or scrolls sideways ${name(e)}`);
    // A canvas goes on beyond its window; what lies on it is looked at all the same.
    if (e.matches('.react-flow, :has(> .react-flow)')) continue;
    if (style.overflowY === 'hidden' && e.scrollHeight > e.clientHeight + 2) faults.add(`cut at the bottom ${name(e)}`);
  }
  for (const e of document.querySelectorAll('button')) if (!e.textContent.trim() && !e.getAttribute('aria-label')) faults.add('button without a name');
  return [...faults];
}
