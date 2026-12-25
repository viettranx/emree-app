const COLOUR: Record<string, string> = { DOCX: 'bg-[#2b579a]', XLSX: 'bg-[#1d6f42]', XLSM: 'bg-[#1d6f42]', CSV: 'bg-[#1d6f42]', TSV: 'bg-[#1d6f42]', HTML: 'bg-[#c2410c]', HTM: 'bg-[#c2410c]', PDF: 'bg-[#b3261e]', JPG: 'bg-[#6b4fa0]', JPEG: 'bg-[#6b4fa0]', PNG: 'bg-[#6b4fa0]', WEBP: 'bg-[#6b4fa0]' };

/** A small sheet with the kind of a file on it. */
export function FileBadge({ name }: { name: string }) {
  const kind = name.slice(name.lastIndexOf('.') + 1).toUpperCase().slice(0, 4);
  return (
    <span className={`grid h-10 w-10 shrink-0 place-items-end justify-center rounded-md pb-1 text-[12px] font-bold leading-4 tracking-tight text-white ${COLOUR[kind] ?? 'bg-[#5e646c]'}`} aria-hidden>
      {kind}
    </span>
  );
}
