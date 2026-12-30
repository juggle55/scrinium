import { useMutation, useQuery } from "@tanstack/react-query";
import { showDialog } from "./actions";
import { api, type Provider, type SignInResult, type SignInStart } from "./api";
import { isReturn } from "./install";

type Start = {
  provider: Provider;
  body: SignInStart;
  /** Whose account it is. */
  email: string;
  /** Right before leaving, or once the user has signed in with a code. */
  onLeave?: () => void;
  /** Only after a code. Otherwise the page is loaded again. */
  onSignedIn?: () => void;
};

/** Leaves Scrinium for the provider's page, which returns to the settings, or shows a code to enter there. */
export function useSignIn() {
  return useMutation({
    mutationFn: ({ provider, body }: Start) => api.startSignIn(provider.id, body),
    onSuccess: ({ url, code }, { provider, email, onLeave, onSignedIn }) => {
      const leave = () => {
        onLeave?.();
        onSignedIn?.();
      };
      if (code) {
        showDialog({ kind: "signInCode", provider, code, email, onSignedIn: leave });
      } else if (url) {
        onLeave?.();
        window.location.assign(url);
      }
    },
  });
}

// The server adds this when it sends the browser back. Read once, before startApp cleans up
// the address, and coming back always loads the page anew.
const returned = isReturn(window.location);

/** How the sign-in ended that the browser just came back from. Leaving the accounts forgets it. */
export function useSignInResult(): SignInResult | null | undefined {
  return useQuery({
    queryKey: ["signInResult"],
    queryFn: api.signInResult,
    enabled: returned,
    // The server tells it only once.
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  }).data;
}
