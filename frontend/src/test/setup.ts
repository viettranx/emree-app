import { cleanup } from '@testing-library/react';
import { afterAll, afterEach, vi } from 'vitest';

// jsdom has no media queries: a wide window on a light system.
window.matchMedia = (query) =>
  Object.assign(new EventTarget(), { matches: query.includes('min-width'), media: query, onchange: null, addListener: () => {}, removeListener: () => {} });

// jsdom does no layout, so nothing ever changes its size.
window.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.scrollTo = () => {};

// The library of the window looks for its page every 50 ms for 5 s. Without this it still does so after a test file has ended, when there is no page.
const started: number[] = [];
const setInterval = window.setInterval;
window.setInterval = ((...how: Parameters<typeof setInterval>) => {
  const id = setInterval(...how);
  started.push(id);
  return id;
}) as typeof window.setInterval;
afterAll(() => started.forEach((id) => window.clearInterval(id)));

vi.mock('@wailsio/runtime', async (original) => ({ ...(await original<object>()), Events: { On: () => () => {} } }));

afterEach(cleanup);
