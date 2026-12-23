import { useEffect } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type SignInResult, type SignInStart } from "./api";

/** Leaves Scrinium for the provider's page, which returns to the settings. */
export function useSignIn() {
  return useMutation({
    mutationFn: ({ provider, body }: { provider: string; body: SignInStart }) => api.startSignIn(provider, body),
    onSuccess: ({ url }) => window.location.assign(url),
  });
}

// The server adds this when it sends the browser back. Read once, because the
// address is cleaned up, and coming back always loads the page anew.
const returned = window.location.pathname === "/settings" && window.location.search === "?signin";

const resultKey = ["signInResult"];

/** How the sign-in ended that the browser just came back from, until dismissed. */
export function useSignInResult(): { result?: SignInResult | null; dismiss: () => void } {
  const queryClient = useQueryClient();
  useEffect(() => {
    if (returned && window.location.search !== "") {
      window.history.replaceState(window.history.state, "", window.location.pathname);
    }
  }, []);
  const { data } = useQuery({
    queryKey: resultKey,
    queryFn: api.signInResult,
    enabled: returned,
    // The server tells it only once. Leaving the page forgets it.
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
  return { result: data, dismiss: () => queryClient.setQueryData(resultKey, null) };
}
