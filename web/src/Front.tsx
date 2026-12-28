import { useEffect, useRef, type ReactNode } from "react";
import { t } from "./i18n";
import { compartments, onButton } from "./themes/data.ts";
import { errorBox } from "./ui/classes";
import { ProblemId } from "./ui/Field";
import { Icon } from "./ui/Icon";
import type { IconName } from "./ui/icons.ts";

type Props = {
  title: string;
  /** Below the title. */
  about?: string;
  /** Phones have it only for screen readers: the button says the same. */
  quiet?: boolean;
  /** Below the card. */
  note?: string;
  children: ReactNode;
};

/**
 * The pages in front of Scrinium, for someone who is not in it yet: the login, an invitation, and the first
 * user. From 1024 px on, the left half says what Scrinium is. Below that, a few words above the card do.
 */
export function Front({ title, about, quiet, note, children }: Props) {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    // What comes next is read out, unless there is a field to go on with.
    if (document.activeElement === document.body) {
      heading.current?.focus({ preventScroll: true });
    }
  }, [title]);
  const onlyWide = quiet ? "max-lg:sr-only" : "";
  return (
    <main className="flex h-full">
      <Brand />
      <div className="flex min-w-0 flex-1 overflow-y-auto bg-surface-side">
        <div className="mx-auto flex min-h-full w-full max-w-112 flex-col gap-6 px-6 py-10 lg:my-auto lg:min-h-0">
          <div className="flex flex-col items-center gap-1 pt-4 text-center lg:hidden">
            <img src="/icon.svg" alt="" className="mb-2 size-16" />
            <p className="text-26 font-bold">Scrinium</p>
            <p className="text-15 text-muted">{t.front.line}</p>
          </div>
          <div className="space-y-4 rounded-card border border-line bg-surface-read p-5 break-words lg:p-8">
            <div className={onlyWide}>
              <h1 ref={heading} tabIndex={-1} className="text-22 font-bold outline-none">
                {title}
              </h1>
              {about && <p className="text-14 text-muted">{about}</p>}
            </div>
            {children}
          </div>
          {note && <p className="text-center text-13 text-balance text-muted max-lg:mt-auto">{note}</p>}
        </div>
      </div>
    </main>
  );
}

const parts: { id: keyof typeof compartments; icon: IconName }[] = [
  { id: "mail", icon: "envelope" },
  { id: "calendar", icon: "calendar" },
  { id: "contacts", icon: "contacts" },
];

const Brand = () => (
  <div className="flex w-[44%] shrink-0 flex-col justify-between gap-10 overflow-y-auto bg-surface-brand px-16 py-14 text-on-brand max-lg:hidden">
    <div className="flex items-center gap-3.5">
      <img src="/icon.svg" alt="" className="size-12" />
      <p className="text-22 font-bold">Scrinium</p>
    </div>
    <div>
      <p className="max-w-104 text-36 font-bold text-balance">{t.front.line}</p>
      <p className="mt-5 max-w-116 text-16 leading-relaxed text-on-brand-muted">{t.front.about}</p>
      <ul className="mt-7 space-y-4">
        {parts.map(({ id, icon }) => (
          <li key={id} className="flex items-center gap-3.5">
            <span style={{ backgroundColor: compartments[id], color: onButton }} className="flex size-10 shrink-0 items-center justify-center rounded-rail">
              <Icon name={icon} />
            </span>
            <span>
              <span className="block text-15 font-semibold">{t.front.parts[id].name}</span>
              <span className="block text-13 text-on-brand-muted">{t.front.parts[id].about}</span>
            </span>
          </li>
        ))}
      </ul>
    </div>
    <p className="text-13 text-on-brand-muted">{t.front.foot}</p>
  </div>
);

const problem = "front-problem";

/** What went wrong, in a box above the button. */
export const Problem = ({ children }: { children: ReactNode }) => (
  <div id={problem} role="alert" className={`flex gap-2.5 ${errorBox}`}>
    <Icon name="junk" className="text-danger" />
    <p className="min-w-0">{children}</p>
  </div>
);

/** Around the fields of a form. While there is a problem, each of them points to it. */
export const Fields = ({ failed, children }: { failed: boolean; children: ReactNode }) => <ProblemId value={failed ? problem : undefined}>{children}</ProblemId>;
