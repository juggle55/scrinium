import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { closeDialog, notify } from "./actions";
import { api, type Template, type TemplateContent } from "./api";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { reloadTemplates, templatesQuery } from "./queries";
import { navigate } from "./router";
import { areaPath } from "./settings/areas.ts";
import { Button } from "./ui/Button";
import { errorBox } from "./ui/classes";
import { Field, Input } from "./ui/Field";

/** Asks which template to use. */
export function PickTemplate({ onPick }: { onPick: (template: Template) => void }) {
  const query = useQuery(templatesQuery);
  const [filter, setFilter] = useState("");
  const wanted = filter.trim().toLowerCase();
  const list = (query.data ?? []).filter((x) => `${x.name}\n${x.subject}`.toLowerCase().includes(wanted));
  const pick = (template: Template) => {
    closeDialog();
    setTimeout(() => onPick(template)); // once the dialog has given the focus back
  };
  return (
    <Modal title={t.templates.insert}>
      {query.isError && <p className={errorBox}>{query.error.message}</p>}
      {query.data?.length === 0 ? (
        <p className="text-14">{t.templates.none}</p>
      ) : (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (filter && list.length > 0) {
              pick(list[0]);
            }
          }}
        >
          <Input autoFocus aria-label={t.templates.find} placeholder={t.templates.find} value={filter} onChange={(e) => setFilter(e.target.value)} />
          <ul className="mt-2 max-h-72 overflow-y-auto">
            {list.map((x) => (
              <li key={x.id}>
                <button type="button" onClick={() => pick(x)} className="block min-h-11 w-full rounded-control px-3 py-1.5 text-left text-14 hover:bg-selected/50 max-md:min-h-12">
                  <span className="block truncate">{x.name}</span>
                  <span className="block truncate text-13 text-muted">{x.subject || x.text.replaceAll("\n", " ").slice(0, 200)}</span>
                </button>
              </li>
            ))}
          </ul>
        </form>
      )}
      <Buttons>
        <Button
          className="order-first mr-auto"
          onClick={() => {
            closeDialog();
            navigate(areaPath("mail"));
          }}
        >
          {t.templates.manage}
        </Button>
      </Buttons>
    </Modal>
  );
}

/** Keeps what is written in a message as a template. */
export function SaveTemplate({ content }: { content: Omit<TemplateContent, "name"> }) {
  const [name, setName] = useState(content.subject);
  const save = useMutation({
    mutationFn: () => api.createTemplate({ ...content, name, fromMessage: true }),
    onSuccess: ({ name }) => {
      closeDialog();
      reloadTemplates();
      notify(t.templates.saved({ name }));
    },
  });
  return (
    <Modal title={t.templates.save}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <Field label={t.templates.name} note={t.templates.saveNote}>
          <Input required autoFocus maxLength={100} value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        {save.isError && (
          <p role="alert" className={errorBox}>
            {save.error.message}
          </p>
        )}
        <Buttons>
          <Button type="submit" kind="main" disabled={save.isPending || !name.trim()}>
            {t.save}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}
