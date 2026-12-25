import { FileText, Image, TriangleAlert, type LucideIcon } from 'lucide-react';
import type { Bot } from '../../api/localai/internal/bots';
import { Select } from '../../components/select';
import { StateIcon } from '../../components/state-icon';
import { t } from '../../lib/translate';
import { shortLevel } from '../models/families';
import { useModels } from '../models/models-context';
import { EditorCard } from './editor-card';
import { FilesAccess } from './files-access';

const NOW = [['bots.can_files', FileText], ['bots.can_pictures', Image]] as const satisfies (readonly [string, LucideIcon])[];

/** The app holds it to what is chosen here, whatever its instructions say. */
export function AbilitiesCard({ bot, onEdit }: { bot: Bot; onEdit: (change: Partial<Bot>) => void }) {
  const { model } = bot;
  const known = useModels(({ view }) => (view.status === 'ready' ? view.data.models : null));
  const here = known?.filter(({ installed, roles }) => installed && roles.includes('chat')) ?? [];
  const options = [{ value: '', label: t('bots.model_usual') }, ...here.map(({ id, name, quant }) => ({ value: id, label: `${name} · ${shortLevel(quant)}` }))];
  const listed = options.some(({ value }) => value === model);
  if (!listed) options.push({ value: model, label: known?.find(({ id }) => id === model)?.name ?? t('bots.model_other') });
  return (
    <EditorCard n={3} title={t('bots.abilities')} text={t('bots.abilities_text')}>
      <div className="grid grid-cols-2 gap-x-6 gap-y-4">
        <div className="flex items-end gap-2 self-start">
          <Select label={t('bots.model')} options={options} value={model} onChange={(value) => onEdit({ model: value })} />
          {known && !listed && <span className="grid h-9 place-items-center"><StateIcon icon={TriangleAlert} tone="slow" label={t('bots.model_gone')} /></span>}
        </div>
        <div>
          <p className="mb-1.5 text-[13px] font-medium text-text-secondary">{t('bots.can')}</p>
          <ul className="flex flex-col gap-2 text-[13px] leading-5">
            {NOW.map(([text, Icon]) => (
              <li key={text} className="flex items-start gap-2"><Icon className="mt-0.5 size-4 shrink-0 text-accent" aria-hidden />{t(text)}</li>
            ))}
          </ul>
        </div>
      </div>
      <FilesAccess bot={bot} onEdit={onEdit} />
    </EditorCard>
  );
}
