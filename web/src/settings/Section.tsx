import { useId, type ReactNode } from "react";

type Props = {
  title: string;
  /** One short sentence, where it is needed. */
  about?: ReactNode;
  children?: ReactNode;
};

/** A part of an area: a heading, what it is about, and its controls. */
export function Section({ title, about, children }: Props) {
  const id = useId();
  return (
    <section aria-labelledby={id} className="space-y-3">
      <div className="space-y-1">
        <h2 id={id} className="text-16 font-semibold">
          {title}
        </h2>
        {about && <p className="text-muted">{about}</p>}
      </div>
      {children}
    </section>
  );
}

/** What is below the bar, with the sections of an area. */
export const Content = ({ children }: { children: ReactNode }) => (
  <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5 md:px-6 md:py-6 wide:px-10">
    <div className="@container max-w-180 space-y-8 break-words">{children}</div>
  </div>
);

/** A box for something that has several settings or buttons of its own. */
export const card = "rounded-card border border-line p-4";
