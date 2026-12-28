import { createContext, useContext, useId, type ComponentProps, type ReactNode } from "react";

// Fields have 16 px text on phones, because iOS zooms in on anything smaller.
const look = "w-full rounded-control border border-line-strong bg-surface-raised px-3 text-16 text-text disabled:opacity-60 md:text-14";
/** The height of a line. */
export const fieldClass = `${look} h-11 max-md:h-12`;

/** The id of the note below a field, for the control in it. */
const NoteId = createContext<string | undefined>(undefined);

const Note = ({ id, className, children }: { id: string; className: string; children: ReactNode }) => (
  <p id={id} className={`text-13 text-muted ${className}`}>
    {children}
  </p>
);

type FieldProps = { label: string; /** Says more about it, below. Screen readers read it after the name. */ note?: ReactNode; children: ReactNode; className?: string };

/** The name of a field, and the field below it. */
export function Field({ label, note, children, className = "" }: FieldProps) {
  const id = useId();
  const field = (
    <label className={`block text-14 font-medium *:font-normal ${note ? "" : className}`}>
      <span className="mb-1 block !font-medium">{label}</span>
      {children}
    </label>
  );
  return note ? (
    <div className={className}>
      <NoteId value={id}>{field}</NoteId>
      <Note id={id} className="mt-1.5">
        {note}
      </Note>
    </div>
  ) : (
    field
  );
}

/** The id of what went wrong with a form, for all the fields around which this is. */
export const ProblemId = createContext<string | undefined>(undefined);

/** What describes a control: what went wrong and the note of its field, unless it says something else. */
const useNote = () => ({ "aria-describedby": [useContext(ProblemId), useContext(NoteId)].filter(Boolean).join(" ") || undefined });

export const Input = ({ className = "", ...rest }: ComponentProps<"input">) => <input className={`${fieldClass} ${className}`} {...useNote()} {...rest} />;
export const Select = ({ className = "", ...rest }: ComponentProps<"select">) => <select className={`${fieldClass} ${className}`} {...useNote()} {...rest} />;
export const TextArea = ({ className = "", ...rest }: ComponentProps<"textarea">) => <textarea className={`${look} block py-2.5 ${className}`} {...useNote()} {...rest} />;

type CheckProps = Omit<ComponentProps<"input">, "children"> & {
  /** One of several, of which one is chosen. */
  type?: "checkbox" | "radio";
  /** Says more about it, below. */
  note?: ReactNode;
  children: ReactNode;
};

/** Something that is on or off, with its name. All of it can be clicked. */
export function Check({ children, type = "checkbox", note, className = "", ...rest }: CheckProps) {
  const id = useId();
  const check = (
    <label className={`flex min-h-11 min-w-0 cursor-pointer items-center gap-2.5 py-2 text-14 max-md:min-h-12 max-md:text-15 ${className}`}>
      <input type={type} className="size-4 shrink-0" aria-describedby={note ? id : undefined} {...rest} />
      {children}
    </label>
  );
  return note ? (
    <div>
      {check}
      <Note id={id} className="-mt-1 pl-6.5">
        {note}
      </Note>
    </div>
  ) : (
    check
  );
}
