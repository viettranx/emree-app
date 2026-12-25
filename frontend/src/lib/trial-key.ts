/** Names an answer that belongs to no conversation, so that nobody takes its pieces for one. */
const START = 'trial-';

export const newTrialKey = () => START + crypto.randomUUID();
export const isTrialKey = (session: string) => session.startsWith(START);
