import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import type { Rule, RulesPage } from "../api";
import type { MailAccount } from "../accounts.ts";
import { say, t } from "../i18n";
import { Failure } from "../parts";
import { mailboxesQuery, rulesQuery } from "../queries";
import { leave, navigate, usePageState } from "../router";
import { describe, moveBy, nameOfFolder, placeOf, put } from "../rules.ts";
import { useTags } from "../tags.ts";
import { Button } from "../ui/Button";
import { errorBox, warningBox } from "../ui/classes";
import { IconButton } from "../ui/IconButton";
import { Menu, type MenuItem } from "../ui/Menu";
import { rulesPath } from "./areas.ts";
import HolidayReply from "./HolidayReply";
import type { RuleState } from "./openRule.ts";
import RuleForm from "./RuleForm";
import { useSaveRules, useStoring, whyNot } from "./saveRules";
import { card, Section } from "./Section";

/** The rules of an account and its holiday reply. They are on the mail server, and only there. */
export default function Rules({ account }: { account: MailAccount }) {
  const query = useQuery({ ...rulesQuery(account.id), enabled: !account.readOnly });
  if (account.readOnly) {
    return <p className="text-muted">{t.rules.readOnly}</p>;
  }
  if (query.isPending) {
    return (
      <p role="status" className="text-muted">
        {t.rules.asking}
      </p>
    );
  }
  const why = query.error?.message ?? (query.data?.problem && say(query.data.problem));
  if (why) {
    return (
      <div className="space-y-3">
        <p className={errorBox}>{why}</p>
        <Button disabled={query.isFetching} onClick={() => void query.refetch()}>
          {t.message.tryAgain}
        </Button>
      </div>
    );
  }
  return <Loaded account={account} page={query.data!} />;
}

function Loaded({ account, page }: { account: MailAccount; page: RulesPage }) {
  // Whoever gives up what was changed by hand may still have to decide about the other program.
  const [givenUp, setGivenUp] = useState(false);
  if (page.byHand && !givenUp) {
    return <ByHand account={account} page={page} onGiveUp={() => setGivenUp(true)} />;
  }
  if (page.other) {
    return <OtherScript account={account} name={page.other} canInclude={page.features.include} replaceByHand={!!page.byHand} />;
  }
  return (
    <>
      {page.version && !page.active && <Inactive account={account} />}
      <HolidayReply account={account} page={page} />
      <RuleList account={account} page={page} />
    </>
  );
}

function ByHand({ account, page, onGiveUp }: { account: MailAccount; page: RulesPage; onGiveUp: () => void }) {
  const tags = useTags();
  const save = useSaveRules(account.id);
  const mailboxes = useMailboxes(account);
  const goBack = () => (page.other ? onGiveUp() : save.mutate({ replaceByHand: true }));
  return (
    <div className="space-y-4">
      <p className={warningBox}>{t.rules.byHand}</p>
      <details>
        <summary className="min-h-11 cursor-pointer py-2.5">{t.rules.showScript}</summary>
        <pre dir="ltr" className="max-h-100 overflow-auto rounded-control border border-line p-3 text-12 break-all whitespace-pre-wrap">{page.byHand}</pre>
      </details>
      <p>{t.rules.before({ n: page.rules.length })}</p>
      <ul className="list-disc space-y-2 pl-5">
        {page.rules.map((rule, i) => {
          const { when, does } = describe(rule, mailboxes, tags);
          return (
            <li key={i}>
              {when}
              <span className="block text-muted">{does}</span>
            </li>
          );
        })}
      </ul>
      {save.isError && <Failure>{whyNot(save.error)}</Failure>}
      <Button
        disabled={save.isPending}
        onClick={() => showDialog({ kind: "confirm", title: t.rules.useBeforeTitle, text: t.rules.useBeforeText, button: t.rules.useBefore, run: goBack })}
      >
        {t.rules.useBefore}
      </Button>
    </div>
  );
}

/** Only one script counts, so the user decides what happens to that of another program. */
function OtherScript({ account, name, canInclude, replaceByHand }: { account: MailAccount; name: string; canInclude: boolean; replaceByHand: boolean }) {
  const save = useSaveRules(account.id);
  const agreed = replaceByHand ? { replaceByHand } : {};
  return (
    <div className="space-y-4">
      <p className={warningBox}>{t.rules.other({ name })}</p>
      {canInclude && (
        <div className="space-y-1.5">
          <Button kind="main" disabled={save.isPending} onClick={() => save.mutate({ ...agreed, change: (c) => ({ ...c, include: name }) })}>
            {t.rules.keepOther}
          </Button>
          <p className="text-13 text-muted">{t.rules.keepOtherNote}</p>
        </div>
      )}
      <div className="space-y-1.5">
        <Button disabled={save.isPending} onClick={() => save.mutate({ ...agreed, replaceOther: true, change: (c) => ({ ...c, include: "" }) })}>
          {t.rules.replaceOther}
        </Button>
        <p className="text-13 text-muted">{t.rules.replaceOtherNote}</p>
      </div>
      {save.isError && <Failure>{whyNot(save.error)}</Failure>}
    </div>
  );
}

/** Nothing counts on the server, and no other program is the reason. */
function Inactive({ account }: { account: MailAccount }) {
  const save = useSaveRules(account.id);
  return (
    <div className={`space-y-3 ${warningBox}`}>
      <p>{t.rules.inactive}</p>
      <Button disabled={save.isPending} onClick={() => save.mutate({})}>
        {t.rules.activate}
      </Button>
      {save.isError && <Failure>{whyNot(save.error)}</Failure>}
    </div>
  );
}

const useMailboxes = (account: MailAccount) => useQuery(mailboxesQuery).data?.filter((b) => b.accountId === account.id && !b.shared) ?? [];

function RuleList({ account, page }: { account: MailAccount; page: RulesPage }) {
  const { rules, features } = page;
  const given = usePageState<RuleState>()?.rule;
  const [editing, setEditing] = useState<Rule | "new" | undefined>(given && "new");
  const save = useSaveRules(account.id);
  const storing = useStoring(account.id);
  const mailboxes = useMailboxes(account);
  const list = useRef<HTMLOListElement>(null);
  /** The place that the focus follows a moved rule to. */
  const [moved, setMoved] = useState<{ to: number }>();
  useEffect(() => {
    if (moved) {
      list.current?.querySelector<HTMLElement>(`[data-rule="${moved.to + 1}"] [aria-haspopup=menu]`)?.focus();
    }
  }, [moved]);

  const edit = (what: Rule | "new") => leave(() => setEditing(what));
  function close() {
    setEditing(undefined);
    if (given) {
      // Otherwise the form would open again with the page.
      navigate(rulesPath(account.id), { replace: true, state: {} });
    }
  }
  const change = (next: (rules: Rule[]) => Rule[]) => save.mutate({ atOnce: true, change: (c) => ({ ...c, rules: next(c.rules) }) });

  if (!features.move && !features.flags) {
    return (
      <Section title={t.rules.heading}>
        <p className="text-muted">{t.rules.onlyReplies}</p>
      </Section>
    );
  }
  const open = editing && editing !== "new" ? placeOf(editing, rules) : -1;
  const form = editing && (
    <RuleForm key={editing === "new" ? "new" : JSON.stringify(editing)} account={account} mailboxes={mailboxes} features={features} rule={editing === "new" ? given : editing} isNew={editing === "new"} onClose={close} />
  );
  return (
    <Section title={t.rules.heading} about={t.rules.about}>
      {save.isError && <Failure>{whyNot(save.error)}</Failure>}
      {rules.length === 0 && !editing && <p className="text-muted">{t.rules.none}</p>}
      <ol ref={list} aria-label={t.rules.heading} className="space-y-3">
        {rules.map((rule, i) => {
          if (i === open) {
            return (
              <li key="form" className={card}>
                {form}
              </li>
            );
          }
          const move = (by: -1 | 1) => () => {
            change((all) => moveBy(all, rule, by));
            setMoved({ to: i + by });
          };
          return (
            <Row
              key={i}
              n={String(i + 1)}
              rule={rule}
              account={account}
              missing={page.missing}
              disabled={storing}
              onEdit={() => edit(rule)}
              onToggle={() => change((all) => put(all, rule, { ...rule, off: !rule.off }))}
              onUp={i > 0 ? move(-1) : undefined}
              onDown={i < rules.length - 1 ? move(1) : undefined}
              onRemove={() => change((all) => put(all, rule))}
            />
          );
        })}
        {editing && open < 0 && (
          <li key="form" className={card}>
            {form}
          </li>
        )}
      </ol>
      {editing !== "new" && (
        <Button icon="add" disabled={storing} onClick={() => edit("new")}>
          {t.rules.add}
        </Button>
      )}
      {page.include && (
        <div className="space-y-2">
          <p>{t.rules.included({ name: page.include })}</p>
          <Button
            disabled={storing}
            onClick={() =>
              showDialog({
                kind: "confirm", title: t.rules.excludeTitle({ name: page.include }), text: t.rules.excludeText, button: t.rules.exclude,
                run: () => save.mutate({ change: (c) => ({ ...c, include: "" }) }),
              })
            }
          >
            {t.rules.exclude}
          </Button>
        </div>
      )}
    </Section>
  );
}

type RowProps = {
  /** Its number, from 1. */
  n: string;
  rule: Rule;
  account: MailAccount;
  missing: string[];
  disabled: boolean;
  onEdit: () => void;
  onToggle: () => void;
  onUp?: () => void;
  onDown?: () => void;
  onRemove: () => void;
};

function Row({ n, rule, account, missing, disabled, onEdit, onToggle, onUp, onDown, onRemove }: RowProps) {
  const tags = useTags();
  const mailboxes = useMailboxes(account);
  const { when, does } = describe(rule, mailboxes, tags);
  const { folder } = rule.then;
  const items: MenuItem[] = [
    { label: t.rules.up, disabled: !onUp, onSelect: () => onUp?.() },
    { label: t.rules.down, disabled: !onDown, onSelect: () => onDown?.() },
    {
      label: t.delete, icon: "trash", tone: "danger", group: true,
      onSelect: () => showDialog({ kind: "confirm", title: t.rules.deleteTitle, text: `${when}: ${does}`, button: t.delete, run: onRemove }),
    },
  ];
  return (
    <li data-rule={n} className="flex items-start gap-1 rounded-card border border-line py-2 pr-1.5 pl-4">
      <label className="flex min-h-11 min-w-0 flex-1 cursor-pointer items-start gap-3 py-2">
        <input type="checkbox" aria-label={t.rules.use({ n })} aria-describedby={`rule-${n}`} checked={!rule.off} disabled={disabled} onChange={onToggle} className="mt-0.5 size-4 shrink-0" />
        <span id={`rule-${n}`} className="min-w-0 flex-1">
          <span className={`block font-medium [overflow-wrap:anywhere] ${rule.off ? "text-muted" : ""}`}>{when}</span>
          <span className="block [overflow-wrap:anywhere] text-muted">{does}</span>
          {folder && missing.includes(folder) && <span className="mt-1 block text-warning">{t.rules.missing({ folder: nameOfFolder(folder, mailboxes) })}</span>}
        </span>
      </label>
      <IconButton icon="drafts" tone="plain" iconSize={18} label={t.rules.editOne({ n })} disabled={disabled} onClick={onEdit} />
      <Menu items={items} label={t.rules.more({ n })}>
        {(trigger) => <IconButton icon="more" iconSize={18} label={t.rules.more({ n })} disabled={disabled} {...trigger} />}
      </Menu>
    </li>
  );
}
