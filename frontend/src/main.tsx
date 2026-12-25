import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './api/events';
import './app.css';
import { blockFileDrop } from './lib/block-file-drop';
import { startLanguage } from './lib/language';

blockFileDrop();

async function start() {
  await startLanguage();
  const { App } = await import('./app');
  const root = document.getElementById('win');
  if (root) createRoot(root).render(<StrictMode><App /></StrictMode>);
}

void start();
