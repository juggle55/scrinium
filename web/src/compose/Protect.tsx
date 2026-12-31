import { useMutation, useQuery } from "@tanstack/react-query";
import { ApiError, api, type DraftContent } from "../api";
import { ownKeyFor, withoutKey } from "../encryption.ts";
import { t } from "../i18n";
import { askToReplace } from "../ProtectionLine";
import { keysQuery, reloadKeys } from "../queries";
import { navigate } from "../router";
import { areaPath } from "../settings/areas.ts";
import { warningBox } from "../ui/classes";
import { Check } from "../ui/Field";

type Props = {
  content: DraftContent;
  /** The address that the message comes from. */
  from?: string;
  quotesSecret: boolean;
  onChange: (patch: Partial<DraftContent>) => void;
};

/** Whether the message is encrypted and signed, and what is missing for that. Whoever has no key sees nothing of it. */
export function Protect({ content: c, from, quotesSecret, onChange }: Props) {
  const keys = useQuery(keysQuery).data;
  if (!keys || (keys.own.length === 0 && !c.encrypt && !c.sign)) {
    return null;
  }
  const noOwn = (c.encrypt || c.sign) && !!from && !ownKeyFor(keys, from);
  const missing = c.encrypt ? withoutKey(keys, c.to, c.cc) : [];
  return (
    <div data-protect className="space-y-2">
      <div className="flex flex-wrap items-center gap-x-5 pl-17 max-md:pl-16">
        <Check checked={c.encrypt} onChange={(e) => onChange(e.target.checked ? { encrypt: true, sign: true } : { encrypt: false })}>
          {t.encryption.encrypt}
        </Check>
        <Check checked={c.sign} onChange={(e) => onChange({ sign: e.target.checked })}>
          {t.encryption.sign}
        </Check>
        {c.encrypt && <span className="text-13 text-muted">{t.encryption.subjectOpen}</span>}
      </div>
      {(noOwn || missing.length > 0 || (c.encrypt && c.bcc.trim() !== "") || (quotesSecret && !c.encrypt)) && (
        <div role="status" className={`space-y-2 ${warningBox}`}>
          {quotesSecret && !c.encrypt && <p>{t.encryption.quotesSecret}</p>}
          {noOwn && (
            <p>
              {t.encryption.noOwnKey({ address: from })}{" "}
              <button type="button" onClick={() => navigate(areaPath("encryption"))} className="min-h-11 font-medium underline max-md:min-h-12">
                {t.encryption.toSettings}
              </button>
            </p>
          )}
          {c.encrypt && c.bcc.trim() !== "" && <p>{t.encryption.noBlind}</p>}
          {missing.map((address) => (
            <Missing key={address} address={address} />
          ))}
        </div>
      )}
    </div>
  );
}

function Missing({ address }: { address: string }) {
  const search = useMutation({
    mutationFn: (replace: boolean) => api.searchOtherKey({ address, replace }),
    onSuccess: reloadKeys,
    onError: (err) => err instanceof ApiError && err.code === "keyChanged" && askToReplace(err, () => search.mutate(true)),
  });
  return (
    <p className="flex flex-wrap items-center gap-x-3 [overflow-wrap:anywhere]">
      <span className="min-w-0">{t.encryption.noKeyFor({ address })}</span>
      {search.isError ? (
        search.error.message
      ) : (
        <button type="button" disabled={search.isPending} onClick={() => search.mutate(false)} className="min-h-11 font-medium underline max-md:min-h-12">
          {search.isPending ? t.encryption.searching : t.encryption.search}
        </button>
      )}
    </p>
  );
}
