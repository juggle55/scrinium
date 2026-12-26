import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { closeDialog, notify, showDialog } from "../actions";
import { api, type Calendar, type CalendarPreview } from "../api";
import ColorPicker from "../ColorPicker";
import { fullDateTime } from "../format";
import { say, t } from "../i18n";
import { Buttons, Modal } from "../Modal";
import { Failure } from "../parts";
import { reloadCalendar } from "../queries";
import { filled, palette } from "../themes/data.ts";
import { Button } from "../ui/Button";
import { Check, Field, Input } from "../ui/Field";

/** Subscribes to a calendar at an address, or changes such a subscription. */
export default function SubscriptionDialog({ calendar }: { calendar?: Calendar }) {
  return calendar ? <Change calendar={calendar} /> : <Subscribe />;
}

/** First the address, and then what is there. */
function Subscribe() {
  const [address, setAddress] = useState("");
  const look = useMutation({ mutationFn: () => api.lookAtAddress({ address }) });
  if (look.data) {
    return <Found address={address} preview={look.data} />;
  }
  return (
    <Modal title={t.subscription.create}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!look.isPending) {
            look.mutate();
          }
        }}
      >
        <Field label={t.subscription.address} note={t.subscription.addressNote}>
          {/* Not type="url": people also paste webcal: addresses, and the server says what is wrong. */}
          <Input autoFocus required inputMode="url" autoComplete="off" autoCapitalize="none" spellCheck={false} maxLength={2000} value={address} onChange={(e) => setAddress(e.target.value)} />
        </Field>
        {look.isError && <Failure>{look.error.message}</Failure>}
        <Buttons>
          <Button kind="main" type="submit" disabled={look.isPending}>
            {look.isPending ? t.loading : t.subscription.look}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}

function Found({ address, preview }: { address: string; preview: CalendarPreview }) {
  const [name, setName] = useState(preview.name);
  const [color, setColor] = useState(preview.color || palette[5]);
  const save = useMutation({
    mutationFn: () => api.subscribe({ address, name, color }),
    onSuccess: () => {
      reloadCalendar();
      closeDialog();
      notify(t.subscription.created({ name }));
    },
  });
  return (
    <Modal title={t.subscription.create}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!save.isPending) {
            save.mutate();
          }
        }}
      >
        <p role="status" className="text-14 break-words">
          {t.subscription.found({ host: preview.host, n: preview.events })} {preview.leftOut > 0 && t.subscription.leftOut({ n: preview.leftOut })}
        </p>
        <Field label={t.calendar.name}>
          <Input autoFocus required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <ColorPicker value={color} onChange={setColor} />
        <p className="text-13 text-muted">{t.subscription.note}</p>
        {save.isError && <Failure>{save.error.message}</Failure>}
        <Buttons>
          <Button kind="main" type="submit" disabled={save.isPending}>
            {save.isPending ? t.loading : t.subscription.subscribe}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}

function Change({ calendar }: { calendar: Calendar }) {
  const from = calendar.subscription!;
  const before = { name: calendar.name, color: filled(calendar.color).backgroundColor, remind: from.remind };
  const [now, setNow] = useState(before);
  const done = () => {
    reloadCalendar();
    closeDialog();
  };
  const save = useMutation({
    mutationFn: () =>
      api.updateSubscription(calendar.id, {
        ...(now.name.trim() !== before.name && { name: now.name }),
        ...(now.color !== before.color && { color: now.color }),
        ...(now.remind !== before.remind && { remind: now.remind }),
      }),
    onSuccess: done,
  });
  const askToEnd = () => {
    closeDialog();
    showDialog({
      kind: "confirm",
      title: t.subscription.endTitle({ name: calendar.name }),
      text: t.subscription.endText,
      button: t.subscription.end,
      run: () =>
        void api.endSubscription(calendar.id).then(
          () => notify(t.subscription.ended({ name: calendar.name })),
          (err: Error) => notify(err.message, true),
        ).finally(reloadCalendar),
    });
  };
  return (
    <Modal title={t.calendar.change}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (JSON.stringify({ ...now, name: now.name.trim() }) === JSON.stringify(before)) {
            closeDialog();
          } else if (!save.isPending) {
            save.mutate();
          }
        }}
      >
        <SubscriptionState calendar={calendar} />
        <Field label={t.calendar.name}>
          <Input autoFocus required maxLength={100} value={now.name} onChange={(e) => setNow({ ...now, name: e.target.value })} />
        </Field>
        <ColorPicker value={now.color} onChange={(color) => setNow({ ...now, color })} />
        <Check checked={now.remind} note={t.subscription.remindNote} onChange={(e) => setNow({ ...now, remind: e.target.checked })}>
          {t.subscription.remind}
        </Check>
        {save.isError && <Failure>{save.error.message}</Failure>}
        <button
          type="button"
          onClick={() => {
            closeDialog();
            showDialog({ kind: "share", target: { kind: "calendar", id: calendar.id, name: calendar.name } });
          }}
          className="block min-h-11 text-14 font-medium text-accent hover:underline"
        >
          {t.sharing.share}
        </button>
        <button type="button" onClick={askToEnd} className="block min-h-11 text-14 font-medium text-danger hover:underline">
          {t.subscription.end}
        </button>
        <Buttons>
          <Button kind="main" type="submit" disabled={save.isPending}>
            {t.calendar.save}
          </Button>
        </Buttons>
      </form>
    </Modal>
  );
}

/** Where a calendar comes from, since when it is as it is, and what is wrong. */
export function SubscriptionState({ calendar: { subscription, unreadable } }: { calendar: Calendar }) {
  if (!subscription) {
    return null;
  }
  const { host, lastError, lastSuccess } = subscription;
  const loaded = t.subscription.loaded({ time: fullDateTime(lastSuccess) });
  return (
    <div className="text-13 text-muted">
      <p className="break-words">
        {t.subscription.from({ host })} {!lastError && loaded} {unreadable > 0 && t.subscription.leftOut({ n: unreadable })}
      </p>
      {lastError && (
        <Failure className="mt-1">
          {say(lastError)} {loaded}
        </Failure>
      )}
    </div>
  );
}
