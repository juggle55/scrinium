import { useState } from "react";
import type { Remind } from "./api";
import { pickedTime } from "./format";
import { t } from "./i18n";
import { PickTime } from "./PickTime";
import { afterDays, awayPresets, sendPresets, tomorrowMorning, waitDays } from "./sendLater.ts";

type Pick = { onPick: (at: string) => void };

/** Asks when to send a message. */
export function SendLater({ onPick }: Pick) {
  const [now] = useState(() => new Date());
  const presets = sendPresets(now).map(({ name, date }) => ({ label: t.later[name], detail: pickedTime(date), pick: () => onPick(date.toISOString()) }));
  return <PickTime title={t.later.title} presets={presets} start={tomorrowMorning(now)} submit={t.later.schedule} note={t.later.server} onPick={onPick} />;
}

/** Asks until when to put messages away. */
export function PutAway({ onPick }: Pick) {
  const [now] = useState(() => new Date());
  const presets = awayPresets(now).map(({ name, date }) => ({ label: t.putAway[name], detail: pickedTime(date), pick: () => onPick(date.toISOString()) }));
  return <PickTime title={t.putAway.title} presets={presets} start={tomorrowMorning(now)} submit={t.putAway.untilThen} note={t.putAway.note} onPick={onPick} />;
}

/** Asks when to remind the user if nobody answers. */
export function RemindMe({ onPick }: { onPick: (remind: Remind) => void }) {
  const [now] = useState(() => new Date());
  const presets = waitDays.map((n) => ({ label: t.awaiting.after({ n }), pick: () => onPick(afterDays(n)) }));
  return <PickTime title={t.awaiting.title} presets={presets} start={tomorrowMorning(now)} submit={t.awaiting.remindThen} note={t.awaiting.note} onPick={(at) => onPick({ at })} />;
}
