import { useEffect, useRef, useState } from "react";
import { notify, showDialog } from "./actions";
import type { User } from "./api";
import { t } from "./i18n";
import { holdPage } from "./router.ts";
import { meKey, queryClient } from "./session";

const currentUser = () => queryClient.getQueryData<User | null>(meKey)?.name;

/**
 * Keeps the input of the last form that was left without saving, for the notice
 * that offers to go on. It stays in memory because it may be private, and only
 * the same user gets it back, for example after the session has ended.
 */
export function createKeeper<Input>() {
  let unsaved: { id: number; user?: string; input?: Input } = { id: 0 };
  return {
    /** Returns a function that keeps the input for the user who is logged in now. */
    keeper() {
      const user = currentUser();
      return (input: Input): number => {
        unsaved = { id: unsaved.id + 1, user, input };
        return unsaved.id;
      };
    },
    get: (id?: number): Input | undefined => (id === unsaved.id && unsaved.user === currentUser() ? unsaved.input : undefined),
  };
}

export type Keeper<Input> = ReturnType<typeof createKeeper<Input>>;

type Options<Input> = {
  keeper: Keeper<Input>;
  /** The input as it is now. */
  input: Input;
  dirty: boolean;
  /** While saving, nothing is lost. */
  saving: boolean;
  texts: { discardText: string; discarded: string };
  /** Opens the form again with the input that was not saved. */
  onRestore: (id: number) => void;
};

/**
 * Whatever leads away from a form, the input can be brought back. Call leave
 * before closing the form on purpose; cancel asks first if there is something to
 * lose.
 */
export function useUnsaved<Input>(options: Options<Input>) {
  const [keep] = useState(options.keeper.keeper);
  const latest = useRef(options);
  latest.current = options;
  const left = useRef(false); // on purpose
  useEffect(() => {
    left.current = false;
    const warn = (e: BeforeUnloadEvent) => {
      if (latest.current.dirty) {
        e.preventDefault();
      }
    };
    window.addEventListener("beforeunload", warn);
    return () => {
      window.removeEventListener("beforeunload", warn);
      const { dirty, saving, input, texts } = latest.current;
      if (!left.current && !saving && dirty) {
        const id = keep(input);
        notify(texts.discarded, true, () => latest.current.onRestore(id), t.form.keepEditing);
      }
    };
  }, [keep]);

  const leave = () => {
    left.current = true;
  };
  return {
    leave,
    cancel: (close: () => void) => {
      const go = () => {
        leave();
        close();
      };
      if (!latest.current.dirty) {
        go();
        return;
      }
      const text = latest.current.texts.discardText;
      showDialog({ kind: "confirm", title: t.form.discard, text, button: t.form.discardButton, run: go });
    },
  };
}

/**
 * Asks before a form with changes is left, whatever leads away from it: a link, the back
 * button, or the browser itself. Returns a function that ends this, for after saving. What
 * closes the form without leaving its page goes through leave of router.ts.
 */
export function useAskFirst(dirty: boolean, text: string): () => void {
  const release = useRef<() => void>(undefined);
  useEffect(() => {
    if (dirty) {
      release.current = holdPage((run) => {
        // Going back once more while it asks changes nothing.
        if (!document.querySelector("dialog[open]")) {
          showDialog({ kind: "confirm", title: t.form.discard, text, button: t.form.discardButton, run });
        }
      });
      return release.current;
    }
  }, [dirty, text]);
  return () => release.current?.();
}
