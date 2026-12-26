import type { Ref } from "react";

type Props = { ref: Ref<HTMLTextAreaElement>; label: string; value: string; onChange: (text: string) => void; /** Files that are pasted, such as a picture. */ onFiles: (files: File[]) => void };

/** Plain text in a field that is as high as the text, so that all of the form scrolls. The hidden copy makes room, see also caret.ts. */
export function PlainText({ ref, label, value, onChange, onFiles }: Props) {
  const look = "[grid-area:1/1] w-full rounded-control border border-line-strong px-3 py-2.5 text-16 whitespace-pre-wrap break-words md:text-14";
  return (
    <div className="grid min-h-40 flex-1 grid-cols-[minmax(0,1fr)]">
      <div aria-hidden className={`${look} invisible`}>
        {`${value}\u200b`}
      </div>
      <textarea ref={ref} aria-label={label} className={`${look} block resize-none overflow-hidden bg-surface-raised text-text`} value={value} onChange={(e) => onChange(e.target.value)} onPaste={(e) => {
        const files = [...e.clipboardData.files];
        if (files.length > 0 && !e.clipboardData.getData("text/plain").trim()) {
          e.preventDefault();
          onFiles(files);
        }
      }} />
    </div>
  );
}
