import { pictureOf } from './faces';

const SIZE = { xs: 'size-[18px] rounded-[5px]', sm: 'size-[26px] rounded-lg', md: 'size-9 rounded-[10px]', lg: 'size-14 rounded-2xl' };

/** Only for the eye: the name always stands beside it or in the label round it. */
export function BotAvatar({ face, size }: { face: string; size: keyof typeof SIZE }) {
  return <img src={pictureOf(face)} alt="" draggable={false} className={`shrink-0 bg-[#e9e4da] object-cover ${SIZE[size]}`} />;
}
