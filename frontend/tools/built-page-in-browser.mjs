// Serves the built page and opens it in one headless browser, with a stand-in for the Go side.
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { homedir } from 'node:os';
import { extname, join, normalize } from 'node:path';
import { chromium, webkit } from 'playwright-core';


const PAGE = join(import.meta.dirname, '../page');
const TYPES = { '.svg': 'image/svg+xml', '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.woff2': 'font/woff2' };

function browserPath() {
  if (process.env.CHROMIUM_PATH) return process.env.CHROMIUM_PATH;
  const cache = join(homedir(), 'Library/Caches/ms-playwright');
  return readdirSync(cache)
    .filter((name) => name.startsWith('chromium_headless_shell'))
    .map((name) => join(cache, name, 'chrome-headless-shell-mac-arm64/chrome-headless-shell'))
    .filter(existsSync)
    .pop();
}

const webkitFolder = () => readdirSync(join(homedir(), 'Library/Caches/ms-playwright')).filter((name) => name.startsWith('webkit')).pop() ?? 'webkit';

/** Runs `work(browser, address)`, then always closes the browser and the server. `kind`: WebKit draws the app on a Mac. */
export async function withBuiltPage(work, kind = 'chromium') {
  const server = createServer((request, response) => {
    const path = normalize(new URL(request.url, 'http://x').pathname);
    const file = join(PAGE, path === '/' ? 'index.html' : path);
    if (!existsSync(file)) return response.writeHead(404).end();
    response.writeHead(200, { 'content-type': TYPES[extname(file)] ?? 'application/octet-stream' }).end(readFileSync(file));
  });
  await new Promise((ready) => server.listen(0, '127.0.0.1', ready));
  const launch = kind === 'webkit' ? webkit.launch({ executablePath: join(homedir(), 'Library/Caches/ms-playwright', webkitFolder(), 'pw_run.sh') }) : chromium.launch({
    executablePath: browserPath(),
    args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream'], // a microphone that beeps once a second
  });
  const browser = await launch;
  try {
    await work(browser, `http://127.0.0.1:${server.address().port}/`);
  } finally {
    await browser.close();
    server.close();
  }
}
