import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type SharePermission, type Sharing } from "./api";
import { dateTime } from "./format";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { Failure } from "./parts";
import { othersQuery, reloadShares, sharesQuery } from "./queries";
import { describeEntry, type ShareTarget } from "./sharing";
import { Button } from "./ui/Button";
import { warningBox } from "./ui/classes";
import { Field, Select } from "./ui/Field";
import { Icon } from "./ui/Icon";
import { IconButton } from "./ui/IconButton";

const permissions: SharePermission[] = ["read", "write"];

/** With whom something is shared, and what they have changed. Every change counts at once. */
export default function ShareDialog({ target }: { target: ShareTarget }) {
  const sharing = useQuery(sharesQuery(target.kind, target.id));
  return (
    <Modal title={t.sharing.title({ name: target.name })}>
      <p className="text-14">{t.sharing.means[target.kind]}</p>
      <p className="text-14 text-muted">{t.sharing.write[target.kind]}</p>
      {sharing.isError && <Failure>{sharing.error.message}</Failure>}
      {sharing.data && <People target={target} sharing={sharing.data} />}
      {sharing.data && <Log target={target} sharing={sharing.data} />}
      <Buttons close={t.close} />
    </Modal>
  );
}

function People({ target, sharing: { shares, onlyRead } }: { target: ShareTarget; sharing: Sharing }) {
  const others = useQuery(othersQuery);
  const [person, setPerson] = useState("");
  const [permission, setPermission] = useState<SharePermission>("read");
  const change = useMutation({
    mutationFn: ({ user, to }: { user: number; to?: SharePermission }) =>
      to ? api.putShare(target.kind, target.id, user, { permission: to }) : api.endShare(target.kind, target.id, user),
    onSettled: reloadShares,
  });
  const options = (now?: SharePermission) =>
    permissions.map((p) => (
      <option key={p} value={p} disabled={p === "write" && onlyRead && now !== "write"}>
        {t.sharing.permissions[p]}
      </option>
    ));
  const left = others.data?.filter((o) => !shares.some((s) => s.id === o.id)) ?? [];
  return (
    <>
      {onlyRead && <p className={warningBox}>{t.sharing.onlyRead}</p>}
      <section aria-label={t.sharing.withWhom} className="space-y-2">
        <h3 className="text-14 font-semibold">{t.sharing.withWhom}</h3>
        {shares.length === 0 && <p className="text-14 text-muted">{t.sharing.nobodyYet}</p>}
        <ul className="space-y-2">
          {shares.map((s) => (
            <li key={s.id} className="flex items-center gap-x-2 text-14 max-md:flex-wrap">
              <span className="min-w-0 flex-1 truncate font-medium max-md:mb-1 max-md:basis-full" title={s.name}>
                {s.name}
                {s.locked && <span className="font-normal text-muted"> · {t.sharing.locked}</span>}
              </span>
              <div className="w-44 shrink-0 max-md:w-auto max-md:min-w-0 max-md:flex-1">
                <Select
                  aria-label={t.sharing.permissionOf({ name: s.name })}
                  disabled={change.isPending}
                  value={s.permission}
                  onChange={(e) => change.mutate({ user: s.id, to: e.target.value as SharePermission })}
                >
                  {options(s.permission)}
                </Select>
              </div>
              <IconButton icon="close" label={t.sharing.endOne({ name: s.name })} disabled={change.isPending} onClick={() => change.mutate({ user: s.id })} />
            </li>
          ))}
        </ul>
      </section>
      {others.data && left.length === 0 && <p className="text-14 text-muted">{others.data.length === 0 ? t.sharing.noOthers : t.sharing.allHave}</p>}
      {left.length > 0 && (
        <form
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            change.mutate({ user: Number(person), to: permission }, { onSuccess: () => setPerson("") });
          }}
          className="flex flex-wrap items-end gap-2"
        >
          <Field label={t.sharing.person} className="min-w-36 flex-1">
            <Select required value={person} onChange={(e) => setPerson(e.target.value)}>
              <option value="">{t.sharing.choose}</option>
              {left.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t.sharing.permission} className="min-w-36 flex-1">
            <Select value={onlyRead ? "read" : permission} onChange={(e) => setPermission(e.target.value as SharePermission)}>
              {options()}
            </Select>
          </Field>
          <Button kind="main" type="submit" disabled={change.isPending}>
            {t.sharing.share}
          </Button>
        </form>
      )}
      {change.isError && <Failure>{t.thatFailed({ reason: change.error.message })}</Failure>}
    </>
  );
}

function Log({ target, sharing: { log } }: { target: ShareTarget; sharing: Sharing }) {
  return (
    <details className="group text-14">
      <summary className="flex min-h-11 cursor-pointer items-center gap-1.5 font-semibold max-md:min-h-12">
        <Icon name="chevronRight" size={16} className="text-muted group-open:rotate-90" />
        {t.sharing.log}
      </summary>
      {log.length === 0 ? (
        <p className="text-muted">{t.sharing.logEmpty}</p>
      ) : (
        <ul className="max-h-60 space-y-1.5 overflow-y-auto">
          {log.map((entry, i) => (
            <li key={i} className="break-words">
              {describeEntry(target.kind, entry)} <span className="text-13 text-muted">· {dateTime(entry.at)}</span>
            </li>
          ))}
        </ul>
      )}
      <p className="mt-2 text-13 text-muted">{t.sharing.logNote}</p>
    </details>
  );
}
