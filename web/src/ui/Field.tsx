import type { ComponentProps, ReactNode } from "react";

// Fields have 16 px text on phones, because iOS zooms in on anything smaller.
const look = "w-full rounded-control border border-line-strong bg-surface-raised px-3 text-16 text-text disabled:opacity-60 md:text-14";
/** The height of a line. */
export const fieldClass = `${look} h-11 max-md:h-12`;

/** The name of a field, and the field below it. */
export function Field({ label, children, className = "" }: { label: string; children: ReactNode; className?: string }) {
  return (
    <label className={`block text-14 font-medium *:font-normal ${className}`}>
      <span className="mb-1 block !font-medium">{label}</span>
      {children}
    </label>
  );
}

export const Input = ({ className = "", ...rest }: ComponentProps<"input">) => <input className={`${fieldClass} ${className}`} {...rest} />;
export const Select = ({ className = "", ...rest }: ComponentProps<"select">) => <select className={`${fieldClass} ${className}`} {...rest} />;
export const TextArea = ({ className = "", ...rest }: ComponentProps<"textarea">) => <textarea className={`${look} block py-2.5 ${className}`} {...rest} />;

type CheckProps = Omit<ComponentProps<"input">, "type" | "children"> & { children: ReactNode };

/** Something that is on or off, with its name. All of it can be clicked. */
export function Check({ children, className = "", ...rest }: CheckProps) {
  return (
    <label className={`flex min-h-11 min-w-0 cursor-pointer items-center gap-2.5 text-14 max-md:min-h-12 max-md:text-15 ${className}`}>
      <input type="checkbox" className="size-4 shrink-0" {...rest} />
      {children}
    </label>
  );
}
