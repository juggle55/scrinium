import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import type { Account } from "../api";
import { Panel } from "../frame/Panel";
import { t } from "../i18n";
import { accountsQuery } from "../queries";
import { useKeyboard } from "../screen";
import { nextColor } from "../themes/data.ts";
import { errorBox } from "../ui/classes";
import AccountForm from "./AccountForm";
import { areaPath } from "./areas.ts";
import { useUp } from "./leave";
import { Content } from "./Section";
import Senders from "./Senders";

/** The form of an account or of a new one, or the addresses of an account. */
export default function AccountPage({ id, senders = false }: { id: number | "new"; senders?: boolean }) {
  const accounts = useQuery(accountsQuery);
  const up = useUp(areaPath("accounts"));
  const covered = useKeyboard();
  const account = accounts.data?.find((a) => a.id === id);

  let title = "";
  let page: ReactNode = null;
  if (accounts.data && !account && id !== "new") {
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
  } else if (account && senders) {
    title = t.senders.title({ account: account.displayName });
    page = (
      <Content>
        <Senders account={account} />
      </Content>
    );
  } else {
    title = account ? t.account.edit({ name: account.displayName }) : t.account.add;
    page = <AccountForm account={account} nextColor={nextColor(accounts.data.map((a: Account) => a.color))} onDone={up} />;
  }
  return (
    <Panel main label={title} named heads exit="arrow" back={t.settings.backToAccounts} onClose={up} covered={covered}>
      {page}
    </Panel>
  );
}
