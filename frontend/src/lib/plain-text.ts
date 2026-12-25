/** Makes words comparable whatever way they are typed: "bao gia" also finds "Báo giá". Go does the same in internal/parsers/fold.go. */
export const plainText = (text: string) => text.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '').replaceAll('đ', 'd');
