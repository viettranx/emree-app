import { SettingsService } from '../api/localai/internal/api';
import { unwrap } from '../lib/call';
import { language, LANGUAGE_NAMES, reloadIn, type Language } from '../lib/language';
import { t } from '../lib/translate';
import { useAction } from '../lib/use-action';
import { Flag } from './flag';
import { Segmented } from './segmented';

const LANGUAGES = Object.keys(LANGUAGE_NAMES) as Language[];
const FULL = LANGUAGES.map((value) => ({ value, label: LANGUAGE_NAMES[value], icon: <Flag of={value} /> }));
const SHORT = FULL.map(({ value, label, icon }) => ({ value, label: value.toUpperCase(), icon, full: label }));

type Props = { /** Asked before the page is loaded again, which loses what is typed. */ ask?: () => Promise<boolean>; /** Where the person is, to be there again afterwards. */ step?: number; small?: boolean };

/** Vietnamese or English. */
export function LanguageSwitch({ ask, step, small }: Props) {
  const { busy, run } = useAction();
  const change = async (to: Language) => {
    if (busy || (ask && !(await ask()))) return;
    await run(async () => {
      await unwrap(SettingsService.Set('app.language', to), false);
      reloadIn(to, step);
    });
  };
  return <Segmented label={t('general.language')} small={small} options={small ? SHORT : FULL} value={language()} onChange={(to) => void change(to)} />;
}
