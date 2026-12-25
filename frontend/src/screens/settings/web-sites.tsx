import { Ban, Globe, Plus, RotateCcw, X } from 'lucide-react';
import { useRef } from 'react';
import { WebService, type WebAccess } from '../../api/localai/internal/api';
import type { Site } from '../../api/localai/internal/web';
import { Button } from '../../components/button';
import { Card } from '../../components/card';
import { useConfirm } from '../../components/confirm-dialog';
import { useToast } from '../../components/toast';
import { messageOf, unwrap } from '../../lib/call';
import { FOCUS } from '../../lib/class-names';
import { t, type TextKey } from '../../lib/translate';
import { useAction } from '../../lib/use-action';

const GROUP: Record<string, TextKey> = { government: 'sites.group_government', reference: 'sites.group_reference', news: 'sites.group_news', mine: 'sites.group_mine' };

/** The websites that open without a question, and those that never open. */
export function WebSites({ access: { groups, blocked }, asks }: { access: WebAccess; /** A website that is on no list is asked about, and not simply left closed. */ asks: boolean }) {
  const confirm = useConfirm();
  const toast = useToast();
  const { run } = useAction();
  const add = useRef<HTMLButtonElement>(null);
  const block = useRef<HTMLButtonElement>(null);

  const enter = async (kind: 'add' | 'block') => {
    const save = kind === 'add' ? WebService.AllowSite : WebService.BlockSite;
    const yes = await confirm({
      title: t(`sites.${kind}_title`),
      text: t(`sites.${kind}_text`),
      field: {
        label: t('sites.address'),
        placeholder: t('sites.address_example'),
        submit: async (host, subdomains) => {
          try {
            await unwrap(save(host, subdomains), false);
            return null;
          } catch (error) {
            return messageOf(error);
          }
        },
      },
      also: { label: t(`sites.${kind}_subdomains`), hint: t('sites.subdomains_example'), checked: true },
      confirmLabel: t(`sites.${kind}_yes`),
    });
    if (yes) toast(t(`sites.${kind}_done`));
  };

  const remove = async ({ host, subdomains }: Site, kind: 'remove' | 'unblock') => {
    const yes = await confirm({
      title: t(`sites.${kind}_title`),
      text: t(kind === 'remove' && !asks ? 'sites.remove_text_refuse' : `sites.${kind}_text`),
      thing: { icon: Globe, title: host, detail: t(subdomains ? 'sites.with_subdomains' : 'sites.only_this') },
      confirmLabel: t(`sites.${kind}_yes`),
    });
    if (!yes) return;
    // The button is gone with its website; the keyboard goes on from the one of the same list.
    if (await run(async () => void (await unwrap(WebService.RemoveSite(host), false)), t(`sites.${kind}_done`, { host }))) (kind === 'remove' ? add : block).current?.focus();
  };

  const reset = async () => {
    const yes = await confirm({ title: t('sites.reset_title'), text: t('sites.reset_text'), confirmLabel: t('sites.reset_yes') });
    if (yes) await run(async () => void (await unwrap(WebService.ResetSites(), false)), t('sites.reset_done'));
  };

  const filled = groups.filter(({ sites }) => sites.length > 0);
  return (
    <>
      <Card
        title={t('sites.allowed')}
        actions={
          <>
            <Button size="sm" variant="ghost" icon={RotateCcw} onClick={() => void reset()}>{t('sites.reset')}</Button>
            <Button ref={add} size="sm" icon={Plus} onClick={() => void enter('add')}>{t('sites.add')}</Button>
          </>
        }
      >
        <p className="mb-3 text-[13px] text-text-secondary">{t('sites.allowed_text')}</p>
        <div className="flex flex-col gap-3">
          {filled.map(({ id, sites }) => <SiteChips key={id} title={t(GROUP[id] ?? 'sites.group_mine')} sites={sites} removeLabel="sites.remove" onRemove={(site) => void remove(site, 'remove')} />)}
          {filled.length === 0 && <p className="text-[13px]">{t('sites.allowed_none')}</p>}
        </div>
      </Card>
      <Card title={t('sites.blocked')} actions={<Button ref={block} size="sm" icon={Ban} onClick={() => void enter('block')}>{t('sites.block')}</Button>}>
        <p className="mb-3 text-[13px] text-text-secondary">{t('sites.blocked_text')}</p>
        {blocked.length > 0 ? <SiteChips sites={blocked} removeLabel="sites.unblock" onRemove={(site) => void remove(site, 'unblock')} /> : <p className="text-[13px]">{t('sites.blocked_none')}</p>}
      </Card>
    </>
  );
}

type ChipsProps = { title?: string; sites: Site[]; removeLabel: 'sites.remove' | 'sites.unblock'; onRemove: (site: Site) => void };

function SiteChips({ title, sites, removeLabel, onRemove }: ChipsProps) {
  return (
    <div>
      {title && <h4 className="mb-1.5 text-caption font-medium text-text-secondary">{title}</h4>}
      <ul aria-label={title} className="flex flex-wrap gap-1.5">
        {sites.map((site) => {
          const { host, subdomains } = site;
          // An ending such as gov.vn is not a website itself.
          const name = host === 'gov.vn' && subdomains ? t('sites.all_below', { host }) : host;
          return (
            <li key={host} className="inline-flex h-8 min-w-0 max-w-full items-center gap-1 rounded-full border border-border bg-surface-secondary pl-3 pr-1 text-[13px] dark:bg-surface-tertiary">
              <span data-tip={`${name}. ${t(subdomains ? 'sites.with_subdomains' : 'sites.only_this')}`} className="min-w-0 truncate">{name}</span>
              <button
                type="button"
                aria-label={t(removeLabel, { host: name })}
                data-tip={t(removeLabel, { host: name })}
                onClick={() => onRemove(site)}
                className={`grid size-6 shrink-0 cursor-pointer place-items-center rounded-full text-text-secondary transition-colors hover:bg-error/10 hover:text-error ${FOCUS}`}
              >
                <X className="size-3" aria-hidden />
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
