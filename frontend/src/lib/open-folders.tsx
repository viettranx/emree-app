import { createContext } from 'react';

/** Leads to the allowed folders in the settings, from any depth. */
export const OpenFolders = createContext<() => void>(() => {});
