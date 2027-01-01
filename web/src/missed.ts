// Whether this page has missed something while there was no live connection. The server counts what it announces to a user, and
// says the count with each answer and each event: what was loaded with one count is true until there is another one.

/** The count is at the end. What is before it changes when the server was started again. */
function older(a: string, b: string): boolean {
  const [[began, n], [alsoBegan, m]] = [a, b].map((state) => state.split("-"));
  return began !== alsoBegan || Number(n) < Number(m);
}

/** In milliseconds. An event is at most so much later than an answer that knows of it. */
const late = 1500;
/** And the connection is there after so long, or nobody can rely on it. */
const patience = 10_000;

type Options = {
  /** Something on the page can be from before an event that it has not heard of. */
  missed: () => void;
  /** The connection says nothing any more, as after a phone has slept. */
  silent: () => void;
};

/** Knows what this page has heard of. */
export function watchForMissed({ missed, silent }: Options) {
  /** All that was loaded is at least as new as this. */
  let since: string | undefined;
  /** The count when the connection began. */
  let connected: string | undefined;
  /** Until when it may take to connect for the first time. What was loaded until then is compared once it is there. */
  let until = Date.now() + patience;
  let timer: ReturnType<typeof setTimeout> | undefined;

  return {
    /** An answer of the server, with the count from before it was made. */
    answered(state: string | null) {
      if (!state) {
        return; // nobody is logged in, or it is no answer of ours
      }
      if (connected === undefined) {
        if (since === undefined || older(state, since)) {
          since = state;
        }
      } else if (older(state, connected)) {
        missed(); // it was on its way when the connection began
      } else if (older(since!, state)) {
        timer ??= setTimeout(() => {
          timer = undefined;
          if (connected !== undefined && older(since!, state)) {
            silent();
          }
        }, late);
      }
    },
    hello(state: string) {
      const news = since !== state;
      since = connected = state;
      if (news) {
        missed();
      }
    },
    heard(state: string) {
      since = state || since;
    },
    /** The connection is gone, or was given up before it was there. Then it is still the first one that is waited for. */
    lost() {
      if (connected !== undefined) {
        connected = undefined;
        until = 0;
      }
    },
    /** Someone has logged in or out, and nothing of before is left. */
    forget() {
      since = connected = undefined;
      until = Date.now() + patience;
      clearTimeout(timer);
      timer = undefined;
    },
    /** Whether this page hears of every change. */
    hears: () => connected !== undefined || Date.now() < until,
  };
}

const then: Options = { missed: () => {}, silent: () => {} };
/** What this page knows. */
export const page = watchForMissed({ missed: () => then.missed(), silent: () => then.silent() });
/** What to do then. */
export const whenMissed = (what: Options) => void Object.assign(then, what);
