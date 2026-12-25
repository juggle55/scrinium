import { useEffect, useRef, type ReactNode } from "react";

type Props = {
  /** Without one, the name of Scrinium is the heading. */
  title?: string;
  children: ReactNode;
};

/** The pages in front of Scrinium, for someone who is not in it yet: the login, and an invitation. */
export function Front({ title, children }: Props) {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    // What comes next is read out, unless there is a field to go on with.
    if (document.activeElement === document.body) {
      heading.current?.focus({ preventScroll: true });
    }
  }, [title]);
  const Name = title ? "p" : "h1";
  return (
    <main className="flex h-full overflow-y-auto p-6">
      <div className={`m-auto w-full space-y-4 break-words ${title ? "max-w-sm" : "max-w-xs"}`}>
        <div className="flex items-center gap-2">
          <img src="/favicon.svg" alt="" className="h-8 w-8" />
          <Name className="text-18 font-semibold tracking-tight">Scrinium</Name>
        </div>
        {title && (
          <h1 ref={heading} tabIndex={-1} className="text-20 font-bold outline-none">
            {title}
          </h1>
        )}
        {children}
      </div>
    </main>
  );
}
