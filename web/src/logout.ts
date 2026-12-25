import { useMutation } from "@tanstack/react-query";
import { notify } from "./actions";
import { api } from "./api";
import { storing, uploads } from "./drafts";
import { t } from "./i18n";
import { leave } from "./router";
import { setUser } from "./session";

/** Stores everything that was written, before a session ends or someone else logs in. Fails if that does not work. */
export async function storeWritten() {
  storing.resume(); // also what this window has kept over a reload
  try {
    await storing.storeAll();
  } catch (err) {
    throw new Error(t.compose.stillUnsaved({ reason: (err as Error).message }));
  }
}

/** Logs out, once everything that was written is stored. */
export function useLogout() {
  const { mutate, ...logout } = useMutation({
    mutationFn: async () => {
      await storeWritten();
      await api.logout();
    },
    onSuccess: () => setUser(null),
    onError: (err) => notify(err.message, true),
  });
  return {
    ...logout,
    logOut: () => {
      if (uploads.get().length > 0) {
        notify(t.compose.stillUploading, true);
      } else {
        leave(() => mutate());
      }
    },
  };
}
