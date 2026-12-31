import { useState, type FormEvent, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { notify, showDialog } from "../actions";
import { api, type CreatedUser, type NewUser, type ServerText, type User, type UserEntry, type UserInvitation } from "../api";
import { Panel } from "../frame/Panel";
import { say, t } from "../i18n";
import { storeWritten } from "../logout";
import type { Chosen } from "../NewPassword";
import { ConfirmRemoval, Failure } from "../parts";
import { reloadUsers, usersQuery } from "../queries";
import { leave, navigate } from "../router";
import { useKeyboard } from "../screen";
import { farewell, meKey, queryClient, setUser } from "../session";
import { Button } from "../ui/Button";
import { errorBox, warningBox } from "../ui/classes";
import { Check, Field, Input } from "../ui/Field";
import { useAskFirst } from "../unsaved";
import { areaPath } from "./areas.ts";
import { useConfirmed } from "./confirmed";
import { openBelow, useUp } from "./leave";
import { choiceOf, entered, PasswordChoice } from "./PasswordChoice";
import { Content, Section } from "./Section";
import { InvitationBox } from "./UserInvitation";
import { describe, UserAvatar } from "./Users";

/** Someone who is gone, and what the server says about what is left of them elsewhere. */
type Deleted = { name: string; notice: ServerText };

/** What administrators can do with a user, or the form for a new one. The server decides who may do it. */
export default function UserPage({ id, me }: { id: number | "new"; me: User }) {
  const list = useQuery(usersQuery);
  const up = useUp(areaPath("users"));
  const covered = useKeyboard();
  const [deleted, setDeleted] = useState<Deleted>();
  const user = list.data?.users.find((u) => u.id === id);
  const noInvitations = list.data?.noInvitations && say(list.data.noInvitations);

  let title = id === "new" ? t.users.add : t.areas.users.title;
  let page: ReactNode = null;
  if (deleted) {
    title = deleted.name;
    page = (
      <div role="status" className="space-y-3">
        <p className="font-semibold">{t.users.deleted({ name: deleted.name })}</p>
        <p>{say(deleted.notice)}</p>
        <Button onClick={up}>{t.users.done}</Button>
      </div>
    );
  } else if (!list.data) {
    page = list.isError && <p className={errorBox}>{t.users.failed({ reason: list.error.message })}</p>;
  } else if (id === "new") {
    page = <NewUserForm problem={noInvitations} onDone={up} />;
  } else if (user) {
    title = user.name;
    page = <Actions user={user} me={me} noInvitations={noInvitations} onDeleted={setDeleted} />;
  } else {
    page = <p className="text-muted">{t.users.gone}</p>;
  }
  return (
    <Panel main label={title} named heads exit="arrow" back={t.users.back} onClose={up} covered={covered}>
      <Content>{page}</Content>
    </Panel>
  );
}

function NewUserForm({ problem, onDone }: { problem?: string; onDone: () => void }) {
  const [name, setName] = useState("");
  const [admin, setAdmin] = useState(false);
  const [wish, setWish] = useState<Chosen>();
  const chosen = choiceOf(wish, problem);
  const [created, setCreated] = useState<CreatedUser & { name: string }>();
  const saved = useAskFirst(!created && (name !== "" || admin || entered(chosen)), t.users.discardText);
  const create = useConfirmed(async (user: NewUser) => ({ ...(await api.createUser(user)), name: user.name }), {
    reload: reloadUsers,
    onSuccess: (user) => {
      saved();
      setCreated(user);
    },
  });
  if (created?.invitation) {
    return <InvitationBox name={created.name} invitation={created.invitation} onDone={onDone} />;
  }
  if (created) {
    return (
      <div role="status" className="space-y-3">
        <p>{t.users.created({ name: created.name })}</p>
        <Button onClick={onDone}>{t.users.done}</Button>
      </div>
    );
  }
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate({ name, admin, ...(chosen && { password: chosen.password }) });
      }}
      className="space-y-5"
    >
      <Field label={t.userName} note={t.users.nameNote}>
        <Input className="max-w-80" required autoFocus maxLength={64} autoComplete="off" autoCapitalize="none" spellCheck={false} value={name} onChange={(e) => setName(e.target.value.trim())} />
      </Field>
      <Check checked={admin} onChange={(e) => setAdmin(e.target.checked)} note={t.users.about}>
        {t.users.isAdmin}
      </Check>
      <PasswordChoice legend={t.users.how} chosen={chosen} onChange={setWish} problem={problem} user={name} />
      {create.error && <Failure>{create.error.message}</Failure>}
      <div className="flex flex-wrap gap-2">
        <Button kind="main" type="submit" disabled={create.isPending}>
          {t.users.create}
        </Button>
        <Button onClick={onDone}>{t.cancel}</Button>
      </div>
    </form>
  );
}

type ActionsProps = { user: UserEntry; me: User; noInvitations?: string; onDeleted: (deleted: Deleted) => void };

function Actions({ user: u, me, noInvitations, onDeleted }: ActionsProps) {
  const [invitation, setInvitation] = useState<UserInvitation>();
  const self = u.id === me.id;
  return (
    <>
      <div className="flex items-center gap-3.5">
        <UserAvatar user={u} />
        <p className="min-w-0 flex-1 text-muted">{describe(u, me)}</p>
      </div>
      {invitation && <InvitationBox name={u.name} locked={u.locked} invitation={invitation} onDone={() => setInvitation(undefined)} />}
      {/* The server would refuse all that is missing then. */}
      {u.lastAdmin ? <p className={warningBox}>{t.users.lastAdmin({ name: u.name })}</p> : <Role user={u} self={self} />}
      {self ? (
        <Section title={t.password} about={t.users.ownPassword}>
          <Button onClick={() => openBelow(areaPath("security"))}>{t.users.openSecurity}</Button>
        </Section>
      ) : (
        <Password user={u} noInvitations={noInvitations} onInvitation={setInvitation} />
      )}
      {!u.lastAdmin && (
        <>
          <Locking user={u} self={self} />
          <Deleting user={u} self={self} onDeleted={onDeleted} />
        </>
      )}
    </>
  );
}

/** Asks administrators first what they cannot take back themselves. */
const askYourself = (self: boolean, title: string, text: string, run: () => void) => (self ? showDialog({ kind: "confirm", title, text, button: title, run }) : run());

function Role({ user: u, self }: { user: UserEntry; self: boolean }) {
  const change = useConfirmed((admin: boolean) => api.setAdmin(u.id, { admin }), {
    reload: reloadUsers,
    onSuccess: () => {
      if (self) {
        // The page goes away with the role.
        queryClient.setQueryData<User | null>(meKey, (me) => me && { ...me, admin: false });
        navigate("/settings", { replace: true });
        notify(t.users.ownRoleTaken);
      }
    },
  });
  return (
    <Section title={t.users.role} about={t.users.about}>
      {u.admin ? (
        <Button disabled={change.isPending} onClick={() => askYourself(self, t.users.takeRole, t.users.takeOwnRole, () => change.mutate(false))}>
          {t.users.takeRole}
        </Button>
      ) : (
        <Button disabled={change.isPending} onClick={() => change.mutate(true)}>
          {t.users.giveRole}
        </Button>
      )}
      <Failed error={change.error} />
    </Section>
  );
}

function Password({ user: u, noInvitations, onInvitation }: { user: UserEntry; noInvitations?: string; onInvitation: (invitation?: UserInvitation) => void }) {
  const [state, setState] = useState<"resetting" | "reset">();
  const invite = useConfirmed(() => api.inviteUser(u.id), {
    reload: reloadUsers,
    onSuccess: (invitation) => {
      setState(undefined);
      onInvitation(invitation);
    },
  });
  return (
    <Section title={t.users.password}>
      {state === "resetting" ? (
        <ResetForm
          user={u}
          problem={noInvitations ?? (u.lastAdmin ? t.users.resetLast : undefined)}
          onCancel={() => leave(() => setState(undefined))}
          onReset={(invitation) => {
            setState("reset");
            onInvitation(invitation); // without one, an earlier link does not work any more
          }}
        />
      ) : (
        <>
          {state === "reset" && (
            <p role="status" className="text-success">
              ✓ {t.users.resetDone({ name: u.name })}
            </p>
          )}
          <p className="text-muted">{noInvitations ?? t.users.inviteText({ name: u.name })}</p>
          {!noInvitations && (
            <Button icon="link" disabled={invite.isPending} onClick={() => invite.mutate(undefined)}>
              {t.users.invite}
            </Button>
          )}
          <Failed error={invite.error} />
          <p className="text-muted">{t.users.resetText({ name: u.name })}</p>
          <Button icon="lock" onClick={() => setState("resetting")}>
            {t.users.reset}
          </Button>
        </>
      )}
    </Section>
  );
}

type ResetProps = { user: UserEntry; problem?: string; onCancel: () => void; onReset: (invitation?: UserInvitation) => void };

function ResetForm({ user: u, problem, onCancel, onReset }: ResetProps) {
  const [wish, setWish] = useState<Chosen>();
  const chosen = choiceOf(wish, problem);
  const [removePasskeys, setRemovePasskeys] = useState(false);
  const [removeSecondFactor, setRemoveSecondFactor] = useState(false);
  const saved = useAskFirst(removePasskeys || removeSecondFactor || entered(chosen), t.users.resetDiscardText);
  const reset = useConfirmed(() => api.resetPassword(u.id, { removePasskeys, removeSecondFactor, ...(chosen && { password: chosen.password }) }), {
    reload: reloadUsers,
    onSuccess: ({ invitation }) => {
      saved();
      onReset(invitation);
    },
  });
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        reset.mutate(undefined);
      }}
      className="space-y-4"
    >
      <p className="text-muted">{t.users.resetText({ name: u.name })}</p>
      <PasswordChoice legend={t.users.resetHow} chosen={chosen} onChange={setWish} problem={problem} user={u.name} />
      <Check checked={removePasskeys} onChange={(e) => setRemovePasskeys(e.target.checked)} note={t.users.removePasskeysNote({ name: u.name })}>
        {t.users.removePasskeys}
      </Check>
      {u.secondFactor && (
        <Check checked={removeSecondFactor} onChange={(e) => setRemoveSecondFactor(e.target.checked)} note={t.users.removeTwoStepsNote({ name: u.name })}>
          {t.users.removeTwoSteps}
        </Check>
      )}
      <Failed error={reset.error} />
      <div className="flex flex-wrap gap-2">
        <Button kind="main" type="submit" disabled={reset.isPending}>
          {t.users.reset}
        </Button>
        <Button onClick={onCancel}>{t.cancel}</Button>
      </div>
    </form>
  );
}

function Locking({ user: u, self }: { user: UserEntry; self: boolean }) {
  const change = useConfirmed(
    async (locked: boolean) => {
      if (self) {
        await storeWritten(); // this browser is logged out, too
      }
      await api.lockUser(u.id, { locked });
    },
    { reload: reloadUsers, onSuccess: () => self && setUser(null) },
  );
  return (
    <Section title={t.users.lockTitle} about={(u.locked ? t.users.lockedText : t.users.lockText)({ name: u.name })}>
      {u.locked ? (
        <Button disabled={change.isPending} onClick={() => change.mutate(false)}>
          {t.users.unlock}
        </Button>
      ) : (
        <Button disabled={change.isPending} onClick={() => askYourself(self, t.users.lock, t.users.lockYourself, () => change.mutate(true))}>
          {t.users.lock}
        </Button>
      )}
      <Failed error={change.error} />
    </Section>
  );
}

function Deleting({ user: u, self, onDeleted }: { user: UserEntry; self: boolean; onDeleted: (deleted: Deleted) => void }) {
  const [asking, setAsking] = useState(false);
  const remove = useConfirmed(remover(u.id, self), {
    reload: reloadUsers,
    onSuccess: ({ notice }) => {
      if (self) {
        farewell.set(`${t.users.deleted({ name: u.name })} ${say(notice)}`);
        setUser(null);
      } else {
        onDeleted({ name: u.name, notice });
      }
    },
  });
  const text = t.users.deleteText({ name: u.name });
  return (
    <Section title={t.users.deleteTitle} about={!asking && text}>
      {asking ? (
        <ConfirmRemoval button={t.users.delete} removal={{ mutate: () => remove.mutate(undefined), isPending: remove.isPending, error: remove.error }} onKeep={() => setAsking(false)}>
          <strong className="font-semibold">{t.users.reallyDelete({ name: u.name })}</strong> {text}
        </ConfirmRemoval>
      ) : (
        <Button icon="trash" onClick={() => setAsking(true)}>
          {t.users.delete}
        </Button>
      )}
    </Section>
  );
}

/** What administrators have written themselves goes first, so that nothing here waits to be stored. */
const remover = (id: number, self: boolean) => async () => {
  if (self) {
    await storeWritten().catch(() => {});
  }
  return api.deleteUser(id);
};

const Failed = ({ error }: { error: Error | null }) => error && <Failure>{t.thatFailed({ reason: error.message })}</Failure>;
