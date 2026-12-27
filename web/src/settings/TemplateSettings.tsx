import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api, type Template, type TemplateContent } from "../api";
import { t } from "../i18n";
import { Failure } from "../parts";
import { reloadTemplates, templatesQuery } from "../queries";
import { leave } from "../router";
import RichEditor from "../RichEditor";
import { paragraph } from "../richText.ts";
import { Button } from "../ui/Button";
import { useAskFirst } from "../unsaved";
import { Check, Field, Input, TextArea } from "../ui/Field";
import { IconButton } from "../ui/IconButton";
import { card, Section } from "./Section";

/** Texts that are needed again and again. */
export default function TemplateSettings({ formatting }: { /** Whether new ones are formatted. */ formatting: boolean }) {
  const query = useQuery(templatesQuery);
  const [open, setOpen] = useState<number | "new">();
  const list = query.data ?? [];
  const remove = useMutation({ mutationFn: (id: number) => api.deleteTemplate(id), onSettled: reloadTemplates });
  const askToRemove = (x: Template) =>
    showDialog({ kind: "confirm", title: t.templates.deleteTitle({ name: x.name }), text: t.actions.noUndo, button: t.delete, run: () => remove.mutate(x.id) });
  const close = () => setOpen(undefined);
  return (
    <Section title={t.templates.title} about={t.templates.about}>
      {query.isError && <Failure>{query.error.message}</Failure>}
      {remove.isError && <Failure>{t.thatFailed({ reason: remove.error.message })}</Failure>}
      {list.length > 0 && (
        <ul aria-label={t.templates.title} className="divide-y divide-line-soft rounded-card border border-line">
          {list.map((x) =>
            open === x.id ? (
              <li key={x.id} className="p-4">
                <TemplateForm template={x} onClose={close} />
              </li>
            ) : (
              <li key={x.id} className="flex items-center gap-2 py-1 pr-1 pl-4">
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium">{x.name}</span>
                  {x.subject && <span className="block truncate text-muted">{x.subject}</span>}
                </span>
                <IconButton icon="drafts" tone="plain" iconSize={18} label={t.templates.edit({ name: x.name })} onClick={() => leave(() => setOpen(x.id))} />
                <IconButton icon="trash" tone="danger" iconSize={18} label={t.templates.remove({ name: x.name })} disabled={remove.isPending} onClick={() => askToRemove(x)} />
              </li>
            ),
          )}
        </ul>
      )}
      {open === "new" ? (
        <div className={card}>
          <TemplateForm formatting={formatting} onClose={close} />
        </div>
      ) : (
        <Button icon="add" onClick={() => leave(() => setOpen("new"))}>
          {t.templates.create}
        </Button>
      )}
    </Section>
  );
}

function TemplateForm({ template, formatting = false, onClose }: { template?: Template; formatting?: boolean; onClose: () => void }) {
  const [content, setContent] = useState<TemplateContent>(() => template ?? { name: "", subject: "", text: "", rich: formatting ? [paragraph()] : null });
  const [before] = useState(content);
  const saved = useAskFirst(JSON.stringify(content) !== JSON.stringify(before), t.templates.discardText);
  const [bar, setBar] = useState<HTMLElement | null>(null);
  const change = (patch: Partial<TemplateContent>) => setContent((old) => ({ ...old, ...patch }));
  const { name, subject, text, rich } = content;
  const save = useMutation({
    mutationFn: async () => void (template ? await api.updateTemplate(template.id, { name, subject, text, rich }) : await api.createTemplate({ name, subject, text, rich })),
    onSuccess: () => {
      reloadTemplates();
      saved();
      onClose();
    },
  });
  // The other form of the text comes from the server, as in a message.
  const convert = useMutation({
    mutationFn: () => api.convertText(rich ? { rich } : { text }),
    onSuccess: (other) => change(rich ? { text: other.text, rich: null } : { rich: other.rich }),
  });
  const error = save.error ?? convert.error;
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t.templates.name}>
        <Input required autoFocus={!template} maxLength={100} value={name} onChange={(e) => change({ name: e.target.value })} />
      </Field>
      <Field label={t.compose.subject}>
        <Input maxLength={1000} value={subject} onChange={(e) => change({ subject: e.target.value })} />
      </Field>
      <div className="space-y-1">
        <Check checked={!!rich} disabled={convert.isPending} onChange={() => convert.mutate()}>
          {t.templates.formatted}
        </Check>
        {rich ? (
          <>
            <div ref={setBar} />
            <RichEditor label={t.compose.text} bar={bar} value={rich} autoFocus={false} onChange={(next) => change({ rich: next })} />
          </>
        ) : (
          <TextArea aria-label={t.compose.text} rows={8} value={text} onChange={(e) => change({ text: e.target.value })} />
        )}
      </div>
      {error && <Failure>{error.message}</Failure>}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" kind="main" disabled={save.isPending || convert.isPending || !name.trim()}>
          {t.save}
        </Button>
        <Button onClick={onClose}>{t.cancel}</Button>
      </div>
    </form>
  );
}
