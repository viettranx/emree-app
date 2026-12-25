/** The faces that come with the app: public/avatars/<name>.webp. */
const people = (kind: string) => Array.from({ length: 25 }, (_, i) => `person-${kind}-${String(i + 1).padStart(2, '0')}`);

export const BUILT_IN_FACE = 'assistant';

export const FACES = {
  women: people('f'),
  men: people('m'),
  // orca-e1 is the same picture as the built-in one.
  mascots: [BUILT_IN_FACE, ...['a1', 'b1', 'd1', 'f1', 'g1', 'h1', 'h2', 'i1', 'j1', 'k2', 'l2', 'm1', 'n1', 'o1', 'p3', 'q1', 'r3', 's2', 't1'].map((name) => `orca-${name}`)],
};
export type FaceGroup = keyof typeof FACES;
export const FACE_GROUPS = ['women', 'men', 'mascots'] as const satisfies FaceGroup[];

export const groupOf = (face: string): FaceGroup => FACE_GROUPS.find((group) => FACES[group].includes(face)) ?? 'mascots';

/** An assistant from a file of a newer version may have a face this one does not know. */
export const pictureOf = (face: string) => `/avatars/${FACE_GROUPS.some((group) => FACES[group].includes(face)) ? face : BUILT_IN_FACE}.webp`;
