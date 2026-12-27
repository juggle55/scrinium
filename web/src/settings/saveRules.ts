import { useIsMutating, useMutation } from "@tanstack/react-query";
import { ApiError, api, type RulesChange, type RulesContent, type RulesPage } from "../api";
import { t } from "../i18n";
import { rulesQuery, savingRules } from "../queries";
import { contentOf } from "../rules.ts";
import { queryClient } from "../session";

type Save = Pick<RulesChange, "replaceByHand" | "replaceOther"> & {
  change?: (content: RulesContent) => RulesContent;
  /** Shows the change before the mail server has it. Not for forms, which wait. */
  atOnce?: boolean;
};

const keyOf = (account: number) => [...savingRules, account];

/**
 * Stores the rules of an account. The mail server has one script with all of them, so there is one
 * request after the other, each with what the one before has left.
 */
export function useSaveRules(account: number) {
  const { queryKey } = rulesQuery(account);
  const mutationKey = keyOf(account);
  /** Whether there are more on their way than this one. */
  const others = () => queryClient.isMutating({ mutationKey }) > 1;
  return useMutation({
    mutationKey,
    scope: { id: `rules ${account}` },
    onMutate: async ({ change, atOnce }: Save) => {
      await queryClient.cancelQueries({ queryKey });
      if (change && atOnce) {
        queryClient.setQueryData<RulesPage>(queryKey, (page) => page && { ...page, ...change(contentOf(page)) });
      }
    },
    mutationFn: ({ change, atOnce, ...agreed }: Save) => {
      const page = queryClient.getQueryData(queryKey)!;
      const content = contentOf(page);
      return api.putRules(account, { ...(change && !atOnce ? change(content) : content), version: page.version, ...agreed });
    },
    onSuccess: (saved) => {
      // What was changed while this one was on its way goes next, and stays on the page.
      const more = others();
      queryClient.setQueryData<RulesPage>(queryKey, (page) => (more && page ? { ...saved, ...contentOf(page) } : saved));
    },
    // The next one has this change in it, too, and says how that went.
    onError: () => (others() ? undefined : queryClient.invalidateQueries({ queryKey })),
  });
}

/** Whether a form is being stored. Until the mail server has it, nothing else can change: it would not know of it. */
export const useStoring = (account: number) =>
  useIsMutating({ mutationKey: keyOf(account), predicate: ({ state }) => state.status === "pending" && !(state.variables as Save | undefined)?.atOnce }) > 0;

/** Why something was not stored. The page has loaded the rules of others by itself. */
export const whyNot = (error: Error) => (error instanceof ApiError && error.code === "rulesChanged" ? t.rules.changed : error.message);
