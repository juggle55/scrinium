import { useEffect, useState, type DragEvent } from "react";

const hasFiles = (e: { dataTransfer: DataTransfer | null }) => !!e.dataTransfer?.types.includes("Files");

/** Files can be dropped anywhere on the form. Next to it, nothing happens: browsers would open them in the place of Scrinium. */
export function useDrop(onFiles: ((files: File[]) => void) | undefined) {
  const [over, setOver] = useState(false);
  useEffect(() => {
    const ignore = (e: globalThis.DragEvent) => {
      if (hasFiles(e) && !e.defaultPrevented) {
        e.preventDefault();
        e.dataTransfer!.dropEffect = "none";
      }
    };
    window.addEventListener("dragover", ignore);
    window.addEventListener("drop", ignore);
    return () => {
      window.removeEventListener("dragover", ignore);
      window.removeEventListener("drop", ignore);
    };
  }, []);
  const handlers = {
    onDragEnter: (e: DragEvent) => hasFiles(e) && onFiles && setOver(true),
    onDragLeave: (e: DragEvent) => !e.currentTarget.contains(e.relatedTarget as Node | null) && setOver(false),
    onDragOver: (e: DragEvent) => hasFiles(e) && onFiles && e.preventDefault(),
    onDrop: (e: DragEvent) => {
      setOver(false);
      if (hasFiles(e) && onFiles && !e.defaultPrevented) { // otherwise the text has taken them
        e.preventDefault();
        onFiles([...e.dataTransfer.files]);
      }
    },
  };
  return { over: over && !!onFiles, handlers };
}
