import { Briefcase, ChartColumn, GraduationCap, Headset, Languages, Megaphone, NotebookPen, NotebookText, Pencil, type LucideIcon } from 'lucide-react';

const ICONS: Record<string, LucideIcon> = {
  office: Briefcase,
  translator: Languages,
  minutes: NotebookPen,
  numbers: ChartColumn,
  support: Headset,
  writer: Megaphone,
  tutor: GraduationCap,
  '': Pencil, // no template at all
};

export function TemplateIcon({ id, className }: { id: string; className: string }) {
  const Icon = ICONS[id] ?? NotebookText;
  return <Icon className={`shrink-0 ${className}`} aria-hidden />;
}
