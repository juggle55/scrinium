import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { closeDialog, notify, showDialog } from "./actions";
import ColorPicker from "./ColorPicker";
import { t, type CollectionTexts } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { Failure } from "./parts";
import type { ShareTarget } from "./sharing";
import { Button } from "./ui/Button";
import { Check, Field, Input, Select } from "./ui/Field";

type Look = { name: string; color?: string; readOnly: boolean };

type Props = {
  texts: CollectionTexts;
  /** What it looks like now. Without a colour, there is none to choose. */
  before: Look;
  /** The server lets the user change nothing. */
  serverReadOnly?: boolean;
  /** Why nothing in its account can change now. */
  locked?: string;
  /** Where a new one can go. */
  accounts?: { id: number; name: string }[];
  /** What else ends if it becomes read-only. */
  readOnlyEnds?: string;
  /** Gets what has changed, too. */
  onSave: (now: Look, changed: Partial<Look>, accountId: number) => Promise<unknown>;
  /** Missing for a new one. */
  onRemove?: (name: string) => Promise<unknown>;
  /** What to share. */
  share?: ShareTarget;
  /** Where to save it as a file. */
  exportUrl?: string;
  /** Called after each change. */
  onChanged: () => void;
  /** Leads to another dialog. */
  instead?: { label: string; run: () => void };
};

/** Creates a calendar or an address book, or changes and deletes one. */
export default function CollectionDialog({ texts, before, serverReadOnly = false, locked, accounts = [], readOnlyEnds, onSave, onRemove, share, exportUrl, onChanged, instead }: Props) {
  const [name, setName] = useState(before.name);
  const [color, setColor] = useState(before.color);
  const [readOnly, setReadOnly] = useState(before.readOnly);
  const [removing, setRemoving] = useState(false);
  const [account, setAccount] = useState(accounts[0]?.id ?? 0);
  const done = () => {
    onChanged();
    closeDialog();
  };
  // Name and colour can change together with the switch, but not while it stays on.
  const fixed = readOnly && before.readOnly;
  const now: Look = fixed ? before : { name: name.trim(), color, readOnly };
  const changed: Partial<Look> = {
    ...(now.name !== before.name && { name: now.name }),
    ...(now.color !== before.color && { color: now.color }),
    ...(now.readOnly !== before.readOnly && { readOnly: now.readOnly }),
  };
  const save = useMutation({ mutationFn: () => onSave(now, changed, account), onSuccess: done });
  const unchanged = !!onRemove && Object.keys(changed).length === 0;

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
        <Field label={texts.name}>
          <Input autoFocus required maxLength={100} disabled={fixed} value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        {accounts.length > 1 && (
          <Field label={t.collections.account}>
            <Select value={account} onChange={(e) => setAccount(Number(e.target.value))}>
              {accounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </Select>
          </Field>
        )}
        {color !== undefined && !fixed && <ColorPicker value={color} onChange={setColor} />}
        {onRemove && (
          <div>
            <Check checked={readOnly} disabled={serverReadOnly || !!locked} note={locked ?? (serverReadOnly ? texts.serverReadOnly : texts.readOnlyNote)} onChange={(e) => setReadOnly(e.target.checked)}>
              {texts.readOnly}
            </Check>
            {readOnly && !before.readOnly && readOnlyEnds && (
              <p role="status" className="pl-6.5 text-13 text-warning">
                {readOnlyEnds}
              </p>
            )}
          </div>
        )}
        {save.isError && <Failure>{save.error.message}</Failure>}
        {share && (
          <button
            type="button"
            onClick={() => {
              closeDialog();
              showDialog({ kind: "share", target: share });
            }}
            className="block text-14 font-medium text-accent hover:underline"
          >
            {t.sharing.share}
          </button>
        )}
        {exportUrl && (
          <p>
            <a href={exportUrl} download className="text-14 font-medium text-accent hover:underline">
              {t.transfer.saveOne}
            </a>
          </p>
        )}
        {onRemove && !before.readOnly && !readOnly && (
          <button
            type="button"
            onClick={() => setRemoving(true)}
            className="text-14 font-medium text-danger hover:underline"
          >
            {texts.remove}
          </button>
        )}
        {instead && (
          <button
            type="button"
            onClick={() => {
              closeDialog();
              instead.run();
            }}
            className="block min-h-11 text-left text-14 font-medium text-accent hover:underline"
          >
            {instead.label}
          </button>
        )}
        <Buttons>
          <Button kind="main" type="submit" disabled={save.isPending}>
            {onRemove ? texts.save : texts.create}
          </Button>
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
        <p className="text-14 break-words">{texts.removeText({ name })}</p>
        <Field label={texts.typeName}>
          <Input autoFocus autoComplete="off" value={typed} onChange={(e) => setTyped(e.target.value)} />
        </Field>
        {remove.isError && <Failure>{remove.error.message}</Failure>}
        <Buttons>
          <Button kind="danger" type="submit" disabled={remove.isPending || typed.trim() !== name}>
            {texts.removeForGood}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}
