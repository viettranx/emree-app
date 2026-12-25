import { cleanup } from '@testing-library/react';
import { afterEach, vi } from 'vitest';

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

vi.mock('@wailsio/runtime', async (original) => ({ ...(await original<object>()), Events: { On: () => () => {} } }));

afterEach(cleanup);
