import { createContext } from 'react';

/** Leads to the models page, from any depth. */
export const OpenModels = createContext<() => void>(() => {});

/** Leads to the page that fetches the models for a kind of pictures. */
export const OpenPictures = createContext<(need: string) => void>(() => {});
