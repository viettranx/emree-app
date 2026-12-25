import icon from '../../../internal/brand/icon.svg?no-inline';
import { cn } from '../lib/class-names';

const SIZE = { sm: 'size-7 rounded-lg', lg: 'size-14 rounded-2xl' };

/** The app's own icon, the same file as in the Dock. */
export function BrandMark({ size }: { size: keyof typeof SIZE }) {
  return (
    <span className={cn('block shrink-0 overflow-hidden', SIZE[size])}>
      {/* The file has the empty edge that macOS wants; here the picture fills its place. */}
      <img src={icon} alt="" draggable={false} className="size-full scale-[1.143]" />
    </span>
  );
}
