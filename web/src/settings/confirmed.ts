import { useMutation } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { needsConfirmation } from "../api";
import { reloadLogins } from "../queries";

type Options<Result> = {
  onSuccess?: (result: Result) => void;
  /** Loads again what may have changed, also after an error. */
  reload?: () => void;
};

/**
 * Does something that needs a confirmation. If there is none, it asks who is there and tries
 * again. Nothing of it is kept when the page is left: it can have a password or a link.
 */
export function useConfirmed<Args, Result>(action: (args: Args) => Promise<Result>, { onSuccess, reload = reloadLogins }: Options<Result> = {}) {
  const mutation = useMutation({
    mutationFn: action,
    onSuccess,
    onError: (err, args) => {
      if (needsConfirmation(err)) {
        showDialog({ kind: "identity", run: () => mutation.mutate(args) });
      }
    },
    onSettled: reload,
    gcTime: 0,
  });
  return { ...mutation, error: needsConfirmation(mutation.error) ? null : mutation.error };
}
