import { FileText, ShieldCheck } from 'lucide-react';
import { useState } from 'react';
import { PrivacyService } from '../../api/localai/internal/api';
import { SupportFile } from '../../api/localai/internal/privacy';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { Note } from '../../components/note';
import { SettingRow } from '../../components/setting-row';
import { useToast } from '../../components/toast';
import { messageOf, unwrap } from '../../lib/call';
import { formatBytes } from '../../lib/format';
import { t } from '../../lib/translate';

/** Makes the file that helps with a problem, and shows what is in it before anyone sends it. */
export function DataSupportFile({ place }: { place: string }) {
  const toast = useToast();
  const [creating, setCreating] = useState(false);
  const [file, setFile] = useState<SupportFile | null>(null);

  const create = async () => {
    setCreating(true);
    try {
      setFile(await unwrap(PrivacyService.CreateSupportFile(), new SupportFile()));
    } catch (error) {
      toast(messageOf(error), 'err');
    }
    setCreating(false);
  };

  return (
    <Card>
      <SettingRow title={t('data.support_title')} hint={t('data.support_text')}>
        <Button size="sm" loading={creating} onClick={create}>{t('data.support_create')}</Button>
      </SettingRow>
      {file && (
        <div role="status" className="flex flex-col gap-3 border-t border-border pt-3.5">
          <p>
            {t('data.support_done')}
            {/* Go gives the path inside the data folder; written the way the folder itself is shown. */}
            <b className="block select-text font-semibold [overflow-wrap:anywhere]">{[place, ...file.path.split('/')].join(' › ')}</b>
          </p>
          <div>
            <p className="mb-1.5 text-[13px] font-semibold text-text-secondary">{t('data.support_holds')}</p>
            <ul className="flex flex-col gap-1.5 text-[13px]">
              {file.items.map(({ name, bytes }) => (
                <li key={name} className="flex items-center gap-2.5">
                  <FileText className="size-4 shrink-0 text-text-muted" aria-hidden />
                  <span className="min-w-0 flex-1">
                    {name}
                    <span className="block text-caption text-text-muted">{t(name === 'about.json' ? 'data.support_about' : 'data.support_log')}</span>
                  </span>
                  <span className="tabular-nums">{formatBytes(bytes)}</span>
                </li>
              ))}
            </ul>
          </div>
          <Note tone="ok" icon={ShieldCheck}>{t('data.support_privacy')}</Note>
        </div>
      )}
    </Card>
  );
}
