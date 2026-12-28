import { useMutation, useQuery } from "@tanstack/react-query";
import { notify, showDialog } from "../actions";
import { api } from "../api";
import { t } from "../i18n";
import { preferencesQuery, taskListsQuery, updateNow } from "../queries";
import { Button } from "../ui/Button";
import { Check } from "../ui/Field";
import { useCanCreate } from "../useShares";
import { Section } from "./Section";

/** The first list, with which tasks become a part of their own, and whether the calendar shows them. */
export default function TaskSettings() {
  const { data } = useQuery(taskListsQuery);
  const preferences = useQuery(preferencesQuery).data;
  const canCreate = useCanCreate();
  const save = useMutation({
    mutationFn: (tasksInCalendar: boolean) => updateNow(preferencesQuery.queryKey, (old) => ({ ...old, tasksInCalendar }), () => api.updatePreferences({ tasksInCalendar })),
    onError: (err) => notify(t.notSaved({ reason: err.message }), true),
  });
  if (!data || !preferences || (!canCreate && data.lists.length === 0)) {
    return null;
  }
  return (
    <Section title={t.tasks.title} about={t.tasks.settingsAbout}>
      {data.lists.length === 0 ? (
        <Button icon="add" onClick={() => showDialog({ kind: "taskList" })}>
          {t.tasks.createFirst}
        </Button>
      ) : (
        <Check checked={preferences.tasksInCalendar} onChange={(e) => save.mutate(e.target.checked)}>
          {t.tasks.inCalendar}
        </Check>
      )}
    </Section>
  );
}
