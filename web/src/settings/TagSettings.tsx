import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notify, showDialog } from "../actions";
import { api, type TagSummary } from "../api";
import ColorPicker from "../ColorPicker";
import { t } from "../i18n";
import { Failure } from "../parts";
import { tagsQuery } from "../queries";
import { leave } from "../router";
import { queryClient } from "../session";
import { reloadTags, standardTags } from "../tags.ts";
import { nextColor } from "../themes/data.ts";
import { Button } from "../ui/Button";
import { Dot } from "../ui/Dot";
import { Field, Input } from "../ui/Field";
import { IconButton } from "../ui/IconButton";
import { Menu } from "../ui/Menu";
import { useSorting } from "../ui/useSorting";
import { useAskFirst } from "../unsaved";
import { card, Section } from "./Section";

/** The names and colours of the tags, and their order. */
export default function TagSettings() {
  const query = useQuery(tagsQuery);
  const { tags = [], found = [] } = query.data ?? {};
  const [open, setOpen] = useState<number | "new">();
  const close = () => setOpen(undefined);
  const sort = useMutation({ mutationFn: (ids: number[]) => api.sortTags({ ids }), onSettled: reloadTags });
  const sorting = useSorting(tags.map((x) => x.id), (ids) => {
    // The page does not wait for the server, and a request from before must not turn it back.
    void queryClient.cancelQueries({ queryKey: tagsQuery.queryKey });
    queryClient.setQueryData(tagsQuery.queryKey, (old) => old && { ...old, tags: ids.flatMap((id) => old.tags.find((x) => x.id === id) ?? []) });
    sort.mutate(ids);
  });
  const remove = useMutation({
    mutationFn: ({ id, everywhere }: { id: number; everywhere: boolean }) => api.deleteTag(id, { messages: everywhere }),
    onSuccess: ({ left }) => left > 0 && notify(t.tags.notEverywhere({ n: left }), true),
    onSettled: reloadTags,
  });
  const add = useMutation({
    mutationFn: (keyword: string) => {
      const known = Object.hasOwn(standardTags, keyword) ? standardTags[keyword] : undefined;
      return api.createTag({ keyword, name: known?.name() ?? keyword, color: known?.color ?? nextColor(tags.map((x) => x.color)) });
    },
    onSettled: reloadTags,
  });
  const askToRemove = (x: TagSummary) =>
    showDialog({
      kind: "choose",
      title: t.tags.deleteTitle({ name: x.name }),
      options: [
        { label: t.tags.onlyHere, run: () => remove.mutate({ id: x.id, everywhere: false }) },
        { label: t.tags.everywhere, run: () => remove.mutate({ id: x.id, everywhere: true }) },
      ],
    });
  const error = query.error ?? remove.error ?? sort.error ?? add.error;
  return (
    <Section title={t.tags.title} about={t.tags.about}>
      {error && <Failure>{t.thatFailed({ reason: error.message })}</Failure>}
      {tags.length > 0 && (
        <ul aria-label={t.tags.title} className="divide-y divide-line-soft rounded-card border border-line">
          {sorting.order.flatMap((id) => {
            const x = tags.find((x) => x.id === id);
            if (!x) {
              return [];
            }
            return open === x.id ? (
              <li key={id} className="p-4">
                <TagForm tag={x} onClose={close} />
              </li>
            ) : (
              <li key={id} {...sorting.item(id)} className="relative flex items-center gap-3 bg-surface-read py-1 pr-1 pl-4 first:rounded-t-card last:rounded-b-card data-held:z-10 data-held:rounded-card data-held:shadow-float data-held:ring-2 data-held:ring-accent">
                <Dot color={x.color} size={12} />
                <span className="min-w-0 flex-1 truncate font-medium">{x.name}</span>
                <span className="flex shrink-0">
                  <IconButton icon="drafts" tone="plain" iconSize={18} label={t.tags.edit({ name: x.name })} onClick={() => leave(() => setOpen(id))} />
                  <IconButton icon="trash" tone="danger" iconSize={18} label={t.tags.remove({ name: x.name })} disabled={remove.isPending} onClick={() => askToRemove(x)} />
                  {tags.length > 1 && (
                    <Menu
                      label={t.tags.orderOf({ name: x.name })}
                      items={[
                        { label: t.rules.up, disabled: sorting.order[0] === id, onSelect: () => sorting.move(id, -1) },
                        { label: t.rules.down, disabled: sorting.order.at(-1) === id, onSelect: () => sorting.move(id, 1) },
                      ]}
                    >
                      {(trigger) => <IconButton {...sorting.handle(id)} {...trigger} icon="grip" tone="plain" label={t.tags.orderOf({ name: x.name })} className="cursor-grab touch-none" />}
                    </Menu>
                  )}
                </span>
              </li>
            );
          })}
        </ul>
      )}
      {open === "new" ? (
        <div className={card}>
          <TagForm color={nextColor(tags.map((x) => x.color))} onClose={close} />
        </div>
      ) : (
        <Button icon="add" onClick={() => leave(() => setOpen("new"))}>
          {t.tags.create}
        </Button>
      )}
      {found.length > 0 && (
        <div className="space-y-2">
          <p className="text-muted">{t.tags.found}</p>
          <div className="flex flex-wrap gap-2">
            {found.map((k) => {
              const name = Object.hasOwn(standardTags, k) ? standardTags[k].name() : k;
              return (
                <Button key={k} icon="add" aria-label={t.tags.addFound({ name })} disabled={add.isPending} onClick={() => add.mutate(k)} className="max-w-full">
                  <span className="truncate">{name}</span>
                </Button>
              );
            })}
          </div>
        </div>
      )}
    </Section>
  );
}

function TagForm({ tag, color = "", onClose }: { tag?: TagSummary; /** For a new one. */ color?: string; onClose: () => void }) {
  const [before] = useState({ name: tag?.name ?? "", color: tag?.color ?? color });
  const [look, setLook] = useState(before);
  const saved = useAskFirst(look.name !== before.name || look.color !== before.color, t.tags.discardText);
  const save = useMutation({
    mutationFn: async () => void (tag ? await api.updateTag(tag.id, look) : await api.createTag(look)),
    onSuccess: async () => {
      await reloadTags();
      saved();
      onClose();
    },
  });
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t.tags.name}>
        <Input required autoFocus={!tag} maxLength={40} value={look.name} onChange={(e) => setLook({ ...look, name: e.target.value })} className="max-w-80" />
      </Field>
      <ColorPicker value={look.color} onChange={(next) => setLook({ ...look, color: next })} />
      {save.isError && <Failure>{save.error.message}</Failure>}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" kind="main" disabled={save.isPending || !look.name.trim()}>
          {t.save}
        </Button>
        <Button onClick={onClose}>{t.cancel}</Button>
      </div>
    </form>
  );
}
