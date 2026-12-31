// The part of the made-up API that has users and their login, see fakeApi.ts.

import type {
  BackupState, ChosenPassword, CodeLogin, CreatedUser, DeletedUser, FactorProof, FirstUser, InvitationToken, InvitedUser, LoginAnswer,
  LoginRequest, LoginWithCode, NewFactor, NewUser, PasskeyAssertion, PasskeyLogin, PasskeyRequest, PasswordReset, PasswordResetDone,
  RecoveryCodes, SecondFactorSettings, User, UserInvitation, UserList, UserLock, UserRole,
} from "../apiTypes.ts";
import { day, hour, now, refused, text } from "./fakeData.ts";

/** Ten recovery codes, others each time. */
const madeUpCodes = (time: number) => Array.from("ABCDEFGHJK", (letter) => `${letter}222-3333-4444-555${time + 1}`);

/** What the tests can choose about users, see Options in fakeApi.ts. */
type Surroundings = {
  users: Record<string, string>;
  admins: string[];
  out: boolean;
  setupCode: string;
  publicUrl: boolean;
  tooManyAttempts: boolean;
  backups: string;
  /** Robin needs a code after the password. */
  twoSteps: boolean;
  secretKey: boolean;
  /** What needs a confirmation has none yet. */
  unconfirmed: () => boolean;
  /** The user's sessions are over. */
  ended: () => void;
};

export function fakeUsers({ users: others, admins, out, setupCode, publicUrl, tooManyAttempts, backups, twoSteps, secretKey, unconfirmed, ended }: Surroundings) {
  let loggedOut = out || setupCode !== "";
  const people = ["robin", ...Object.keys(others)].map((name, i) => ({
    id: i + 1, name, admin: admins.includes(name), locked: others[name] === "locked",
    lastSeenAt: ["locked", "invited"].includes(others[name]) ? "" : new Date(now - i * 5 * hour).toISOString(),
    invitedUntil: others[name] === "invited" ? new Date(now + 5 * day).toISOString() : "",
    secondFactor: (twoSteps && name === "robin") || others[name] === "twoSteps",
  }));
  let codes = twoSteps ? madeUpCodes(1) : [];
  let timesMade = 1;
  /** Whose password was right, until the code is, too. */
  let halfway = 0;
  function logIn(id: number): LoginAnswer {
    if (people.find((u) => u.id === id)!.secondFactor) {
      halfway = id;
      return { ticket: "made-up-ticket" };
    }
    mine = id;
    loggedOut = false;
    return { user: whoAmI() };
  }
  /** Checks a code as the server does: from the app, or a recovery code. */
  function useCode(code: string): boolean {
    const plain = code.replace(/[\s-]/g, "").toUpperCase();
    const found = codes.findIndex((c) => c.replaceAll("-", "") === plain);
    if (found >= 0) {
      codes.splice(found, 1);
    }
    return found >= 0 || plain === "123456";
  }
  let lastUser = people.length;
  /** Who is logged in. */
  let mine = 1;
  const whoAmI = (): User => {
    const { id, name, admin } = people.find((u) => u.id === mine)!;
    return { id, name, admin };
  };
  let lastLink = 100;
  /** Links that work, by their tokens. */
  const links = new Map<string, number>();
  const userList = (): UserList => {
    const working = people.filter((u) => u.admin && !u.locked && !u.invitedUntil);
    return {
      users: people.map((u) => ({ ...u, lastAdmin: working.length === 1 && working[0] === u })).sort((a, b) => a.name.localeCompare(b.name)),
      ...(!publicUrl && { noInvitations: text("invitationsNeedAddress", "Invitations need the address that users open. Whoever runs Scrinium has to set SCRINIUM_PUBLIC_URL.") }),
    };
  };
  function inviteUser(id: number): UserInvitation {
    links.forEach((user, token) => user === id && links.delete(token));
    const token = `made-up-link-${++lastLink}`.padEnd(43, "x");
    links.set(token, id);
    const expiresAt = new Date(now + 7 * day).toISOString();
    people.find((u) => u.id === id)!.invitedUntil = expiresAt;
    return { link: `https://mail.example.org/invite#${token}`, expiresAt };
  }
  const invited = (token: string) => people.find((u) => u.id === links.get(token));
  const inviteOver = () => refused(404, { error: text("inviteOver", "This invitation does not work any more. Ask an administrator of Scrinium for a new one.") });
  const userLocked = () => refused(403, { error: text("userLocked", "Your user is locked. An administrator of Scrinium can unlock it.") });
  /** What only administrators may do, and for some of it after a confirmation. */
  function manage(method: string, path: string, body: unknown): unknown {
    const [, , , of, what] = path.split("/");
    const u = people.find((p) => p.id === Number(of));
    const change = (body ?? {}) as Partial<NewUser & PasswordReset & UserLock & UserRole>;
    if (!whoAmI().admin) {
      return refused(403, { error: text("onlyAdministrators", "Only administrators can do that.") });
    }
    if (path === "/admin/backups") {
      return {
        enabled: backups !== "off", size: 0,
        ...((backups === "made" || backups === "failed") && { lastAt: new Date(now - day).toISOString(), size: 74_300_000 }),
        ...(backups === "failed" && { error: text("backupNoRoom", "There is not enough free space for a backup.") }),
      } satisfies BackupState;
    }
    if (method === "GET") {
      return userList();
    }
    if (of && !u) {
      return refused(404, { error: text("noSuchUser", "This user does not exist any more.") });
    }
    if (method === "POST" && what !== "admin" && change.password === undefined && !publicUrl) {
      return refused(409, { error: userList().noInvitations });
    }
    if (unconfirmed() && (method !== "PUT" && (of || change.admin) || (what === "admin" && change.admin))) {
      return refused(403, { error: text("confirmFirst", "Confirm first who you are.") });
    }
    if (userList().users.some((l) => l.lastAdmin && l.id === u?.id) && (method === "DELETE" || change.locked || change.admin === false || (what === "password" && change.password === undefined))) {
      return refused(409, { error: text("lastAdministrator", "This is the last administrator who can log in. Make someone else an administrator first.") });
    }
    if (!u) {
      if (people.some((p) => p.name === change.name)) {
        return refused(409, { error: text("userExists", "There is a user with this name already.") });
      }
      const id = ++lastUser;
      people.push({ id, name: change.name!, admin: !!change.admin, locked: false, lastSeenAt: "", invitedUntil: "", secondFactor: false });
      return { id, ...(change.password === undefined && { invitation: inviteUser(id) }) } satisfies CreatedUser;
    }
    switch (what) {
      case "invitation": return inviteUser(u.id);
      case "password": u.lastSeenAt = u.invitedUntil = ""; u.secondFactor &&= !change.removeSecondFactor; return { ...(change.password === undefined && { invitation: inviteUser(u.id) }) } satisfies PasswordResetDone;
      case "locked": Object.assign(u, { locked: change.locked, ...(change.locked && { lastSeenAt: "" }) }); break;
      case "admin": u.admin = change.admin!; break;
      default:
        people.splice(people.indexOf(u), 1);
        if (u.id === mine) {
          loggedOut = true;
        }
        return { notice: text("userDeleted", "Scrinium has deleted everything it had of this user. Their mail stays on the mail servers, and their calendars and contacts on the calendar server. Their user on the calendar server has to be removed there.") } satisfies DeletedUser;
    }
    if (u.id === mine && u.locked) {
      loggedOut = true;
    }
    return null;
  }
  const wait = () => refused(429, { error: text("tooManyAttempts", "Too many failed attempts."), retryAfterSeconds: 30 });
  /** The answer of a route, or undefined if there is none. */
  function answer(method: string, path: string, _query: URLSearchParams, body: unknown): unknown {
    if (path.startsWith("/admin/")) {
      return manage(method, path, body);
    }
    switch (`${method} ${path.replace(/\/\d+(?=\/|$)/g, "/#")}`) {
      case "GET /auth/me": return !loggedOut ? whoAmI() : refused(401, { error: setupCode ? text("setupNeeded", "There is no user yet.") : text("notLoggedIn", "Not logged in.") });
      case "POST /auth/logout": loggedOut = true; return null;
      case "POST /auth/login":
        if (tooManyAttempts) {
          return wait();
        }
        if ((body as LoginRequest).password === "wrong password") {
          return refused(401, { error: text("wrongLogin", "Wrong user name or password.") });
        }
        return logIn(people.find((u) => u.name === (body as LoginRequest).name)?.id ?? 1);
      case "POST /auth/login/code": {
        const { code } = body as LoginWithCode;
        if (!halfway || code === "999999") {
          halfway = 0;
          return refused(404, { error: text("loginOver", "That took too long.") });
        }
        const before = codes.length;
        if (!useCode(code)) {
          return refused(401, { error: text("wrongCode", "The code is wrong.") });
        }
        mine = halfway;
        loggedOut = false;
        return { user: whoAmI(), ...(codes.length < before && { codesLeft: codes.length }) } satisfies CodeLogin;
      }
      case "GET /auth/second-factor": {
        const on = people.find((u) => u.id === mine)!.secondFactor;
        return { on, since: on ? new Date(now - 3 * day).toISOString() : "", codesLeft: codes.length, ...(!secretKey && { problem: text("noKey", "Scrinium has no secret key.") }) } satisfies SecondFactorSettings;
      }
      case "POST /auth/second-factor/options":
      case "POST /auth/second-factor/codes":
      case "DELETE /auth/second-factor":
        if (unconfirmed()) {
          return refused(403, { error: text("confirmFirst", "Confirm first who you are.") });
        }
        if (path.endsWith("/options")) {
          return { setup: "made-up-setup", key: "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP" } satisfies NewFactor;
        }
        codes = method === "DELETE" ? [] : madeUpCodes(++timesMade);
        people.find((u) => u.id === mine)!.secondFactor = method !== "DELETE";
        return method === "DELETE" ? null : ({ codes: [...codes] } satisfies RecoveryCodes);
      case "POST /auth/second-factor":
        if ((body as FactorProof).code !== "123456") {
          return refused(400, { error: text("wrongCode", "The code is wrong.") });
        }
        codes = madeUpCodes(1);
        people.find((u) => u.id === mine)!.secondFactor = true;
        return { codes: [...codes] } satisfies RecoveryCodes;
      case "POST /auth/passkey/options": return { challenge: "bWFkZXVw", rpId: "localhost", allowed: [] } satisfies PasskeyRequest;
      case "POST /auth/passkey":
        if ((body as PasskeyAssertion).id === "d3Jvbmc") { // "wrong"
          return refused(401, { error: text("wrongPasskey", "This passkey was not accepted.") });
        }
        loggedOut = false;
        return { user: whoAmI() as User, copied: false } satisfies PasskeyLogin;
      case "POST /setup": {
        const { code, name, password } = body as FirstUser;
        if (!setupCode) {
          return refused(404, { error: text("setupOver", "There is a user already.") });
        }
        if (tooManyAttempts) {
          return wait();
        }
        if (code.replace(/[^\w]/g, "").toUpperCase() !== setupCode.replaceAll("-", "")) {
          return refused(403, { error: text("wrongSetupCode", "This is not the setup code.") });
        }
        if (password.length < 12) {
          return refused(400, { error: text("passwordTooShort", "Too short.") });
        }
        people[0].name = name;
        mine = people[0].id;
        setupCode = "";
        loggedOut = false;
        return whoAmI();
      }
      case "POST /invite/name": {
        const u = invited((body as InvitationToken).token);
        return tooManyAttempts ? wait() : !u ? inviteOver() : u.locked ? userLocked() : ({ name: u.name } satisfies InvitedUser);
      }
      case "POST /invite": {
        const { token } = body as ChosenPassword;
        const u = invited(token);
        if (!u || u.locked) {
          return u ? userLocked() : inviteOver();
        }
        links.delete(token);
        u.invitedUntil = "";
        ended(); // where they were logged in before
        return logIn(u.id);
      }
    }
    return undefined;
  }
  return {
    people,
    whoAmI,
    inviteUser,
    wait,
    useCode,
    answer,
    loggedOut: () => loggedOut,
    logOut: () => (loggedOut = true),
  };
}
