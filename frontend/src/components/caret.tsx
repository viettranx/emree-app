/** Stands after text that is being written. It takes no room of its own, so it never pushes a word or itself to the next line. */
export function Caret() {
  return (
    <i className="relative inline-block h-4 w-0 align-[-2px]" aria-hidden data-caret>
      <i className="absolute inset-y-0 left-1 w-[7px] animate-caret rounded-sm bg-accent" />
    </i>
  );
}
