import { createContext } from 'react';

/** Leads to the websites in the settings, from any depth. */
export const OpenWebSites = createContext<() => void>(() => {});
