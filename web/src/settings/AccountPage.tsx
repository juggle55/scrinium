import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { withMail } from "../accounts.ts";
import type { Account } from "../api";
import { Panel } from "../frame/Panel";
import { t } from "../i18n";
import type { Place } from "../place.ts";
import { accountsQuery } from "../queries";
import { useKeyboard } from "../screen";
import { nextColor } from "../themes/data.ts";
import { errorBox } from "../ui/classes";
import AccountForm from "./AccountForm";
import { areaPath } from "./areas.ts";
import { useUp } from "./leave";
import Rules from "./Rules";
import { Content } from "./Section";
import Senders from "./Senders";

/** The form of an account or of a new one, or the addresses or rules of an account. */
export default function AccountPage({ id, detail }: { id: number | "new"; detail?: Place["detail"] }) {
  const accounts = useQuery(accountsQuery);
  const up = useUp(areaPath("accounts"));
  const covered = useKeyboard();
  const account = accounts.data?.find((a) => a.id === id);
  // Only mail has addresses and rules.
  const [mailAccount] = withMail(account ? [account] : []);

  let title = "";
  let page: ReactNode = null;
  if (accounts.data && id !== "new" && !(detail ? mailAccount : account)) {
    title = t.areas.accounts.title;
    page = (
      <Content>
        <p className="text-muted">{t.settings.noSuchAccount}</p>
      </Content>
    );
  } else if (!accounts.data) {
    title = id === "new" ? t.account.add : t.areas.accounts.title;
    page = accounts.isError && (
      <Content>
        <p className={errorBox}>{t.settings.accountsFailed({ reason: accounts.error.message })}</p>
      </Content>
    );
  } else if (mailAccount && detail) {
    const [texts, Detail] = { senders: [t.senders, Senders] as const, rules: [t.rules, Rules] as const }[detail];
    title = texts.title({ account: mailAccount.name });
    page = (
      <Content>
        <Detail account={mailAccount} />
      </Content>
    );
  } else {
    title = account ? t.account.edit({ name: account.name }) : t.account.add;
    page = <AccountForm account={account} nextColor={nextColor(accounts.data.map((a: Account) => a.color))} onDone={up} />;
  }
  return (
    <Panel main label={title} named heads exit="arrow" back={t.settings.backToAccounts} onClose={up} covered={covered}>
      {page}
    </Panel>
  );
}
