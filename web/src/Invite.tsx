import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { notify } from "./actions";
import { api, ApiError, type User } from "./api";
import { CodeStep } from "./CodeStep";
import { Fields, Front, Problem } from "./Front";
import { t } from "./i18n";
import { storeWritten, useLogout } from "./logout";
import { NewPassword, nothingChosen } from "./NewPassword";
import Overlays from "./Overlays";
import { addPasskey, explainPasskeyError, passkeysSupported } from "./passkeys";
import { passkeysQuery } from "./queries";
import { navigate, useFragment, usePageState } from "./router";
import { loadUser, meKey, queryClient, setUser } from "./session";
import { useConfirmed } from "./settings/confirmed";
import { thisBrowser } from "./settings/SecurityArea";
import { Button } from "./ui/Button";

// The link is an address with a token after the "#", which browsers do not send. This page
// sends it in the body of a request, and nowhere else. It is in memory and in the address,
// until it was used: a reload should still work before that.

/** What takes the place of the token in the history, so that a reload shows the same. */
type PageState = { invite?: "over" | "done" };

/** Shows the welcome to whoever has just chosen their password, with the offer of a passkey. */
export const welcome = () => forget("done");
const forget = (invite: PageState["invite"]) => navigate("/invite", { replace: true, state: { invite } satisfies PageState });
const enter = () => navigate("/", { replace: true });

/** The token, if there is a whole one. What messengers add at the end of a link does not matter. */
const tokenIn = (fragment: string) => /^#([\w-]{43})(?![\w-])/.exec(fragment)?.[1]; // 32 bytes, see newToken in internal/auth

/** The page behind the link with which someone chooses their password. user is who is logged in here. */
export default function Invite({ user }: { user: User | null }) {
  const token = tokenIn(useFragment());
  const done = usePageState<PageState>()?.invite;
  /** The password is chosen, but a code is needed, too. */
  const [ticket, setTicket] = useState<string>();
  if (ticket) {
    return (
      <>
        <CodeStep
          ticket={ticket}
          onDone={(who) => {
            setUser(who);
            enter();
          }}
          onBack={enter} // to the login, where the new password counts
        />
        <Overlays />
      </>
    );
  }
  return (
    <>
      {token ? <Invitation key={token} token={token} user={user} onTicket={setTicket} /> : done === "done" ? user ? <Welcome user={user} /> : <Expected /> : done === "over" ? <Over /> : <Incomplete />}
      <Overlays />
    </>
  );
}

const ToScrinium = () => <Button onClick={enter}>{t.joining.toScrinium}</Button>;

const Incomplete = () => (
  <Front title={t.joining.incomplete}>
    <p>{t.joining.incompleteText}</p>
    <ToScrinium />
  </Front>
);

/** It does not say which of the reasons it is. */
const Over = () => (
  <Front title={t.joining.over}>
    <p>{t.joining.overText}</p>
    <ToScrinium />
  </Front>
);

/** There is nothing to do here any more. */
function Leave() {
  useEffect(enter, []);
  return null;
}

/** Whoever has used an invitation is shown a moment later, or has logged out since then. */
function Expected() {
  useEffect(() => {
    if (!queryClient.getQueryData<User | null>(meKey)) {
      enter();
    }
  }, []);
  return null;
}

const has = (err: Error | null, code: string) => err instanceof ApiError && err.code === code;

type InvitationProps = { token: string; user: User | null; onTicket: (ticket: string) => void };

function Invitation({ token, user, onTicket }: InvitationProps) {
  // Not again by itself: every wrong link counts as a failed login.
  const invited = useQuery({ queryKey: ["invited"], queryFn: () => api.readUserInvitation({ token }), retry: false, staleTime: Infinity, gcTime: 0 });
  const [over, setOver] = useState(false);
  const gone = over || has(invited.error, "inviteOver");
  useEffect(() => {
    if (gone) {
      forget("over");
    }
  }, [gone]);

  if (gone || invited.isPending) {
    return null;
  }
  if (invited.isError) {
    return (
      <Front title={has(invited.error, "userLocked") ? t.joining.locked : t.joining.failed}>
        <Problem>{explain(invited.error)}</Problem>
        <Button disabled={invited.isFetching} onClick={() => void invited.refetch()}>
          {t.app.tryAgain}
        </Button>
      </Front>
    );
  }
  const { name } = invited.data;
  return user && user.name !== name ? <OtherUser user={user} name={name} /> : <Choose token={token} name={name} onTicket={onTicket} onOver={() => setOver(true)} />;
}

/** Someone else is logged in here, and may have written something. */
function OtherUser({ user, name }: { user: User; name: string }) {
  const logout = useLogout();
  return (
    <Front title={t.joining.otherUser({ name: user.name })}>
      <p>{t.joining.otherUserText({ name })}</p>
      {logout.isError && <Problem>{logout.error.message}</Problem>}
      <Buttons>
        <Button kind="main" disabled={logout.isPending} onClick={logout.logOut}>
          {t.joining.logOut}
        </Button>
        <ToScrinium />
      </Buttons>
    </Front>
  );
}

type ChooseProps = { token: string; name: string; onTicket: (ticket: string) => void; onOver: () => void };

function Choose({ token, name, onTicket, onOver }: ChooseProps) {
  const [chosen, setChosen] = useState(nothingChosen);
  const accept = useMutation({
    mutationFn: async () => {
      // Another window of this browser may have logged someone in, whose session would be replaced.
      const now = await loadUser();
      if (now && now.name !== name) {
        return { now };
      }
      await storeWritten(); // the same user may have been here before
      return { accepted: await api.acceptUserInvitation({ token, password: chosen.password }) };
    },
    onSuccess: ({ now, accepted }) => {
      if (accepted?.ticket) {
        setUser(null); // all logins from before are over
        onTicket(accepted.ticket);
        return;
      }
      setUser(accepted?.user ?? now!);
      if (accepted) {
        forget("done");
      }
    },
    onError: (err) => has(err, "inviteOver") && onOver(),
    gcTime: 0,
  });
  return (
    <Front title={t.joining.title({ name })}>
      <p>{t.joining.text({ name })}</p>
      <form
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          accept.mutate();
        }}
        className="space-y-4"
      >
        <Fields failed={accept.isError}>
          <NewPassword user={name} value={chosen} onChange={setChosen} labels={{ first: t.joining.password, again: t.joining.again }} autoFocus />
        </Fields>
        {accept.isError && <Problem>{explain(accept.error)}</Problem>}
        <Button kind="main" type="submit" disabled={accept.isPending} className="w-full">
          {t.joining.go}
        </Button>
      </form>
    </Front>
  );
}

/** Offers a passkey. The password that was just chosen counts as a confirmation for that. */
function Welcome({ user }: { user: User }) {
  const settings = useQuery(passkeysQuery);
  const add = useConfirmed(() => addPasskey(thisBrowser()), {
    onSuccess: () => {
      enter();
      notify(t.joining.passkeyAdded);
    },
  });
  if (settings.isPending) {
    return null;
  }
  if (!settings.data || settings.data.problem || !passkeysSupported()) {
    return <Leave />;
  }
  return (
    <Front title={t.joining.done({ name: user.name })}>
      <p>{t.joining.doneText}</p>
      <p>{t.joining.passkey}</p>
      {add.error && <Problem>{explainPasskeyError(add.error)}</Problem>}
      <Buttons>
        <Button kind="main" icon="add" disabled={add.isPending} onClick={() => add.mutate(undefined)}>
          {t.passkeys.add}
        </Button>
        <Button onClick={enter}>{t.joining.notNow}</Button>
      </Buttons>
    </Front>
  );
}

const Buttons = ({ children }: { children: ReactNode }) => <div className="flex flex-wrap gap-2">{children}</div>;

const explain = (err: Error) => (err instanceof ApiError && err.status === 429 ? t.login.wait({ seconds: err.retryAfterSeconds ?? 60 }) : err.message);
