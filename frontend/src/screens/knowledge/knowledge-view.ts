/** Where the person is within the knowledge sets. */
export type KnowledgeView = { name: 'list' } | { name: 'set'; id: string };

export const KNOWLEDGE_LIST: KnowledgeView = { name: 'list' };
