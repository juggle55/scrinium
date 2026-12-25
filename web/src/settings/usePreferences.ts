import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Preferences } from "../api";
import { t } from "../i18n";
import { preferencesQuery, updateNow } from "../queries";

/** The preferences, and how to change them: at once, and back again if they could not be stored. */
export function usePreferences() {
  const { data: preferences } = useQuery(preferencesQuery);
  const { mutate: save, error } = useMutation({
    mutationFn: (change: Partial<Preferences>) =>
      updateNow(preferencesQuery.queryKey, (old) => ({ ...old, ...change }), () => api.updatePreferences(change)),
  });
  return { preferences, save, failure: error && t.notSaved({ reason: error.message }) };
}
