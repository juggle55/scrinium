import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { tagMessages, type Target } from "./actions";
import { api, type Tag } from "./api";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { Failure } from "./parts";
import { haveTag } from "./tagRules.ts";
import { reloadTags, useTags, useTagsOf } from "./tags.ts";
import { nextColor } from "./themes/data.ts";
import { Button } from "./ui/Button";
import { ColorCheck } from "./ui/ColorCheck";
import { Input } from "./ui/Field";
import { Tag as TagMark } from "./ui/Tag";

/** The tags of the open message, or of all in its conversation. A click changes them. */
export function TagLine({ messages, onChange }: { messages: Target[]; onChange?: () => void }) {
  const tagsOf = useTagsOf();
  const tags = tagsOf({ keywords: messages.flatMap((m) => m.keywords ?? []) });
  if (tags.length === 0) {
    return null;
  }
  const marks = tags.map((x) => (
    <TagMark key={x.id} color={x.color}>
      {x.name}
    </TagMark>
  ));
  const names = tags.map((x) => x.name).join(", ");
  const look = "flex min-h-11 w-full flex-wrap items-center gap-1.5 px-5 py-1.5 text-left max-md:min-h-12 md:px-6 wide:px-10";
  return onChange ? (
    <button type="button" data-tags aria-label={t.tags.change({ names })} onClick={onChange} className={`${look} hover:bg-selected/40 focus-visible:-outline-offset-2`}>
      {marks}
    </button>
  ) : (
    <div data-tags className={look}>
      {marks}
    </div>
  );
}

/** Which tags messages have. Each click counts at once. */
export function TagDialog({ messages }: { messages: Target[] }) {
  const tags = useTags();
  /** What was changed here, by the keyword. The messages are as they were when the dialog opened. */
  const [changed, setChanged] = useState<Record<string, boolean>>({});
  const [name, setName] = useState("");
  const change = (tag: Tag, on: boolean) => {
    const now = messages.map((m) => {
      const others = (m.keywords ?? []).filter((k) => k !== tag.keyword);
      const has = changed[tag.keyword] ?? !!m.keywords?.includes(tag.keyword);
      return { ...m, keywords: has ? [...others, tag.keyword] : others };
    });
    setChanged((old) => ({ ...old, [tag.keyword]: on }));
    void tagMessages(now, tag, on);
  };
  const create = useMutation({
    mutationFn: () => api.createTag({ name, color: nextColor(tags.map((x) => x.color)) }),
    onSuccess: async (tag) => {
      setName("");
      await reloadTags();
      change(tag, true);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const known = tags.find((x) => x.name.toLowerCase() === name.trim().toLowerCase());
    if (known) {
      change(known, true);
      setName("");
    } else if (name.trim()) {
      create.mutate();
    }
  };
  return (
    <Modal title={t.tags.choose({ n: messages.length })}>
      {tags.length === 0 && <p className="text-muted">{t.tags.none}</p>}
      <ul className="max-h-72 overflow-y-auto">
        {tags.map((tag, i) => {
          const have = haveTag(messages, tag.keyword);
          const on = changed[tag.keyword] ?? have === "all";
          return (
            <li key={tag.id}>
              <ColorCheck color={tag.color} checked={on} mixed={changed[tag.keyword] === undefined && have === "some"} autoFocus={i === 0} onChange={(next) => change(tag, next)} className="px-1">
                <span className="truncate">{tag.name}</span>
              </ColorCheck>
            </li>
          );
        })}
      </ul>
      <form onSubmit={submit} className="mt-3 flex gap-2">
        <Input aria-label={t.tags.new} placeholder={t.tags.new} autoFocus={tags.length === 0} maxLength={40} value={name} onChange={(e) => setName(e.target.value)} className="min-w-0 flex-1" />
        <Button type="submit" disabled={!name.trim() || create.isPending}>
          {t.tags.add}
        </Button>
      </form>
      {create.isError && <Failure className="mt-2">{create.error.message}</Failure>}
      <Buttons close={t.close} />
    </Modal>
  );
}
