import type { Value } from '../../api/localai/internal/flow';
import { Checkbox } from '../../components/checkbox';
import { cn } from '../../lib/class-names';
import { t } from '../../lib/translate';
import { PictureTile } from './picture-tile';
import { filesOf } from './value-parts';

/** Pictures side by side, each with a box to go on without it. left holds the places of those that stay behind. */
export function PickPictures({ items, left, onChange }: { items: Value[]; left: number[]; onChange: (left: number[]) => void }) {
  return (
    <div className="flex flex-col gap-2.5">
      <p className="text-[13px] text-text-secondary">{t('flow.pick_say')}</p>
      <ul className="grid max-h-[520px] grid-cols-3 gap-3.5 overflow-y-auto p-0.5">
        {items.map((one, i) => {
          const [file] = filesOf(one);
          if (!file) return null;
          const kept = !left.includes(i);
          return (
            <li key={i} className="min-w-0">
              <div className={cn('transition-opacity duration-150', !kept && 'opacity-45')}><PictureTile file={file} clip={one.kind === 'video'} /></div>
              <Checkbox label={<>{t('flow.pick_one')}<span className="block truncate text-caption text-text-muted" title={file.name}>{file.name}</span></>} checked={kept} onChange={(on) => onChange(on ? left.filter((other) => other !== i) : [...left, i])} />
            </li>
          );
        })}
      </ul>
    </div>
  );
}
