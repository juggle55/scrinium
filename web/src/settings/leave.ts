import { leave, navigate, usePageState } from "../router";

/** What is one level higher was the page before. */
type PageState = { below?: true };

/** Opens something of the page that is open, such as an area from the list on phones. */
export const openBelow = (path: string) => navigate(path, { state: { below: true } satisfies PageState });

/** One level up. That is a step back, unless the page was opened from somewhere else. */
export function useUp(parent: string): () => void {
  const below = usePageState<PageState>()?.below;
  return () =>
    leave(() => {
      if (below) {
        window.history.back();
      } else {
        navigate(parent, { replace: true });
      }
    });
}
