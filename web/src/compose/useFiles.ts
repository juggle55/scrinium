import { useCallback, useState, type RefObject } from "react";
import { useQuery } from "@tanstack/react-query";
import { notify } from "../actions";
import { api, type Upload } from "../api";
import { addImage, attachFiles, changeFiles, originalOf, uploads } from "../drafts";
import { fileSize } from "../format";
import { t } from "../i18n";
import { statusQuery } from "../queries";
import type { Images } from "../RichEditor";

/** Attaches files to a draft, and puts images into its text. open is false when the form has gone. */
export function useFiles(id: number, files: RefObject<Upload[]>, own: Upload[], open: RefObject<boolean>) {
  const limit = useQuery(statusQuery).data?.maxUploadBytes ?? Infinity;
  const uploading = uploads.use().filter((u) => u.draftId === id);
  const [uploadError, setUploadError] = useState("");
  const attach = useCallback(
    (chosen: File[]) => {
      setUploadError("");
      const total = [...files.current, ...uploads.get().filter((u) => u.draftId === id), ...chosen].reduce((sum, f) => sum + f.size, 0);
      if (total > limit) {
        setUploadError(t.compose.tooLarge({ limit: fileSize(limit), total: fileSize(total) }));
      } else if (chosen.length > 0) {
        void attachFiles(id, chosen, (error) => (open.current ? setUploadError(error) : notify(error, true)));
      }
    },
    [id, limit],
  );
  async function detach(file: number) {
    setUploadError("");
    try {
      await api.deleteUpload(file);
      changeFiles(id, (old) => old.filter((f) => f.id !== file));
    } catch (err) {
      setUploadError((err as Error).message);
    }
  }
  /** Something is over the text that would go into it. */
  const [intoText, setIntoText] = useState(false);
  const images: Images = {
    own,
    add: (file) => {
      setUploadError("");
      return addImage(id, file, (error) => (open.current ? setUploadError(error) : notify(error, true)));
    },
    original: (upload) => {
      const file = originalOf(upload);
      return file && (() => attach([file]));
    },
    onDrag: setIntoText,
  };
  return { attach, detach, uploading, uploadError, images, intoText };
}
