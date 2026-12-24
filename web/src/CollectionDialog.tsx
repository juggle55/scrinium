import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { closeDialog, notify } from "./actions";
import ColorPicker from "./ColorPicker";
import { t, type CollectionTexts } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { Failure, Labelled } from "./parts";
import { field, primaryButton } from "./ui";

type Look = { name: string; color?: string };

type Props = {
  texts: CollectionTexts;
  /** What it looks like now. Without a colour, there is none to choose. */
  before: Look;
  onSave: (now: Look) => Promise<unknown>;
  /** Missing for a new one. */
  onRemove?: (name: string) => Promise<unknown>;
  /** Where to save it as a file. */
  exportUrl?: string;
  /** Called after each change. */
  onChanged: () => void;
};

/** Creates a calendar or an address book, or changes and deletes one. */
export default function CollectionDialog({ texts, before, onSave, onRemove, exportUrl, onChanged }: Props) {
  const [name, setName] = useState(before.name);
  const [color, setColor] = useState(before.color);
  const [removing, setRemoving] = useState(false);
  const done = () => {
    onChanged();
    closeDialog();
  };
  const save = useMutation({ mutationFn: () => onSave({ name: name.trim(), color }), onSuccess: done });
  const unchanged = !!onRemove && name.trim() === before.name && color === before.color;

  if (onRemove && removing) {
    return <Removal texts={texts} name={before.name} onRemove={onRemove} onDone={done} />;
  }
  const title = onRemove ? texts.change : texts.create;
  return (
    <Modal title={title}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (unchanged) {
            closeDialog();
          } else if (!save.isPending) {
            save.mutate();
          }
        }}
      >
        <Labelled label={texts.name}>
          <input autoFocus required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} className={field} />
        </Labelled>
        {color !== undefined && <ColorPicker value={color} onChange={setColor} />}
        {save.isError && <Failure>{save.error.message}</Failure>}
        {exportUrl && (
          <p>
            <a href={exportUrl} download className="text-sm font-medium text-brand hover:underline dark:text-blue-300">
              {t.transfer.saveOne}
            </a>
          </p>
        )}
        {onRemove && (
          <button
            type="button"
            onClick={() => setRemoving(true)}
            className="text-sm font-medium text-red-700 hover:underline dark:text-red-300"
          >
            {texts.remove}
          </button>
        )}
        <Buttons>
          <button type="submit" disabled={save.isPending} className={primaryButton}>
            {onRemove ? texts.save : texts.create}
          </button>
        </Buttons>
      </form>
    </Modal>
  );
}

type RemovalProps = { texts: CollectionTexts; name: string; onRemove: (name: string) => Promise<unknown>; onDone: () => void };

/** Deleting cannot be undone, so the name has to be typed. */
function Removal({ texts, name, onRemove, onDone }: RemovalProps) {
  const [typed, setTyped] = useState("");
  const remove = useMutation({
    mutationFn: () => onRemove(typed),
    onSuccess: () => {
      onDone();
      notify(texts.removed({ name }));
    },
  });
  return (
    <Modal title={texts.remove}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          remove.mutate();
        }}
      >
        <p className="text-sm break-words">{texts.removeText({ name })}</p>
        <Labelled label={texts.typeName}>
          <input autoFocus autoComplete="off" value={typed} onChange={(e) => setTyped(e.target.value)} className={field} />
        </Labelled>
        {remove.isError && <Failure>{remove.error.message}</Failure>}
        <Buttons>
          <button
            type="submit"
            disabled={remove.isPending || typed.trim() !== name}
            className="rounded-md bg-red-700 px-3 py-2 text-sm font-medium text-white disabled:opacity-60"
          >
            {texts.removeForGood}
          </button>
        </Buttons>
      </form>
    </Modal>
  );
}
