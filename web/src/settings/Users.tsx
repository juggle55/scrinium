import { useQuery } from "@tanstack/react-query";
import type { User, UserEntry } from "../api";
import { dateTime, fileSize } from "../format";
import { say, t } from "../i18n";
import { Marked } from "../parts";
import { backupsQuery, usersQuery } from "../queries";
import { Avatar } from "../ui/Avatar";
import { Button } from "../ui/Button";
import { errorBox } from "../ui/classes";
import { EntryRow } from "../ui/EntryRow";
import { userPath } from "./areas.ts";
import { openBelow } from "./leave";
import { Section } from "./Section";

/** Everyone who can use this Scrinium. What can be done with them is on their pages. */
export default function Users({ user: me }: { user: User }) {
  const list = useQuery(usersQuery);
  if (!list.data) {
    return list.isError && <p className={errorBox}>{t.users.failed({ reason: list.error.message })}</p>;
  }
  return (
    <div className="space-y-4">
      <p className="text-muted">{t.users.about}</p>
      <ul className="overflow-hidden rounded-card border border-line">
        {list.data.users.map((u) => (
          <li key={u.id} className="group">
            <EntryRow
              data-entry={userPath(u.id)}
              icon={<UserAvatar user={u} />}
              name={u.name}
              detail={describe(u, me)}
              onClick={() => openBelow(userPath(u.id))}
              className="group-last:border-b-0"
            />
          </li>
        ))}
      </ul>
      <Button kind="main" icon="add" data-entry={userPath("new")} onClick={() => openBelow(userPath("new"))}>
        {t.users.add}
      </Button>
      <div className="pt-4">
        <Backups />
      </div>
    </div>
  );
}

/** Whether the database is copied every night. Making and restoring backups needs a terminal. */
function Backups() {
  const { data, error } = useQuery(backupsQuery);
  if (!data) {
    return error && <p className={errorBox}>{t.backups.failed({ reason: error.message })}</p>;
  }
  return (
    <Section title={t.backups.title} about={<Marked text={data.enabled ? t.backups.about : t.backups.off} />}>
      {data.enabled && (
        <>
          <p data-last-backup>{data.lastAt ? t.backups.last({ date: dateTime(data.lastAt), size: fileSize(data.size) }) : t.backups.none}</p>
          {data.error && (
            <p role="alert" className={errorBox}>
              <Marked text={say(data.error)} />
            </p>
          )}
        </>
      )}
    </Section>
  );
}

/** A name starts with a letter or a digit. */
export const UserAvatar = ({ user: u }: { user: UserEntry }) => (
  <Avatar initials={u.name[0].toUpperCase()} name={u.name} className={u.locked ? "opacity-50" : ""} />
);

/** What there is to know about someone, in one line. */
export function describe(u: UserEntry, me: User): string {
  return [
    u.id === me.id && t.users.you,
    u.admin && t.users.admin,
    u.locked && t.users.locked,
    u.secondFactor && t.users.twoSteps,
    u.invitedUntil && t.users.invited({ date: dateTime(u.invitedUntil) }),
    u.lastSeenAt ? t.users.lastSeen({ date: dateTime(u.lastSeenAt) }) : !u.invitedUntil && !u.locked && t.users.notSeen,
  ]
    .filter(Boolean)
    .join(" · ");
}
