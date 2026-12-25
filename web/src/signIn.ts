import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type SignInResult, type SignInStart } from "./api";
import { isReturn } from "./install";

/** Leaves Scrinium for the provider's page, which returns to the settings. */
export function useSignIn() {
  return useMutation({
    mutationFn: ({ provider, body }: { provider: string; body: SignInStart; /** Right before that. */ onLeave?: () => void }) => api.startSignIn(provider, body),
    onSuccess: ({ url }, { onLeave }) => {
      onLeave?.();
      window.location.assign(url);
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
