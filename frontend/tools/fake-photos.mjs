// Photos for the fake Go side. They lie in tools/photos and are not in git: a plain picture stands in for one that this computer does not have.
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const PHOTOS = join(import.meta.dirname, 'photos');
const PLAIN = `data:image/svg+xml,${encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024"><rect width="1024" height="1024" fill="#b9a48c"/></svg>')}`;

export const photo = (file, type) => {
  const path = join(PHOTOS, file);
  return existsSync(path) ? `data:${type};base64,${readFileSync(path).toString('base64')}` : PLAIN;
};
