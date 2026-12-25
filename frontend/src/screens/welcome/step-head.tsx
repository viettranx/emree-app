import { useEffect, useRef } from 'react';

/** The title of a step. It takes the focus, so that a screen reader reads the new step. */
export function StepHead({ title, text }: { title: string; text: string }) {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => heading.current?.focus(), []);
  return (
    <div>
      <h1 ref={heading} tabIndex={-1} className="text-[26px] font-bold leading-tight tracking-tight outline-none">{title}</h1>
      <p className="mt-1.5 text-[15px] leading-relaxed text-text-secondary">{text}</p>
    </div>
  );
}
