import { useEffect, useRef, useState } from "react";
import { storeInTime, storing } from "./drafts";
import { t } from "./i18n";
import { closeDrawer, holdPage } from "./router";

/** Someone wants to leave, but the text is not stored. */
type Stuck = { reason: string; /** Leaves all the same. */ go: () => void };

/**
 * Stores the text before the form is left, whatever leads away from it. If that does not
 * work, the form stays. held says whether there is something to lose.
 */
export function useStoreFirst(id: number, held: boolean) {
  const [waiting, setWaiting] = useState(false);
  const [stuck, setStuck] = useState<Stuck>();
  const release = useRef<() => void>(undefined);
  /** The last thing that the user wanted to do instead. */
  const wanted = useRef<() => void>(undefined);
  /** Leaves although something is not stored. The next change holds the page again. */
  const leaving = useRef(false);
  const [turn, setTurn] = useState(0);

  useEffect(() => {
    if (!held || leaving.current) {
      return;
    }
    release.current = holdPage((go) => {
      wanted.current = go;
      setStuck(undefined);
      setWaiting(true);
      const done = (failed?: Error) => {
        if (wanted.current !== go) {
          return; // something else since
        }
        wanted.current = undefined;
        setWaiting(false);
        if (!failed) {
          go();
          return;
        }
        closeDrawer(); // it covers what the form says
        setStuck({
          reason: failed.message,
          go: () => {
            leaving.current = true;
            setStuck(undefined);
            go();
          },
        });
      };
      if (storing.status(id).state === "gone") {
        done(new Error(t.compose.gone));
      } else {
        storeInTime(id).then(() => done(), done);
      }
    });
    return release.current;
  }, [id, held, turn]);
  useEffect(() => {
    if (!held) {
      setStuck(undefined);
    }
  }, [held]);

  return {
    waiting,
    stuck,
    /** Nothing has to be stored any more, until hold is called. */
    release: () => {
      leaving.current = true;
      wanted.current = undefined;
      release.current?.();
    },
    /** For every change, and if what was to end the form has failed. */
    hold: () => {
      if (leaving.current) {
        leaving.current = false;
        setTurn((n) => n + 1);
      }
    },
  };
}
