import { useId, useState } from "react";
import { showDialog } from "../actions";
import type { Account, Mailbox, Rule, RuleActions, RuleCondition, RuleFeatures, RuleField, RuleMatch } from "../api";
import { folderLabel, sortFolders } from "../folders";
import { t } from "../i18n";
import { Failure } from "../parts";
import { mailboxesQuery } from "../queries";
import { useTags } from "../tags.ts";
import { megabyte, newRule, put, same } from "../rules.ts";
import { leave } from "../router";
import { queryClient } from "../session";
import { Button } from "../ui/Button";
import { Check, Field, Input, Select } from "../ui/Field";
import { IconButton } from "../ui/IconButton";
import { useAskFirst } from "../unsaved";
import { useSaveRules, whyNot } from "./saveRules";

type Props = {
  account: Account;
  /** Those of the account. */
  mailboxes: Mailbox[];
  features: RuleFeatures;
  /** The one to change, or what a new one begins with. */
  rule?: Rule;
  isNew: boolean;
  onClose: () => void;
};

const fields: RuleField[] = ["sender", "recipient", "subject", "list", "larger", "attachment"];
const matches: RuleMatch[] = ["contains", "is", "begins"];

/** What a condition begins with when it is about something else. A text stays. */
function about(field: RuleField, { match = "contains", text = "" }: RuleCondition): RuleCondition {
  switch (field) {
    case "attachment":
      return { field };
    case "larger":
      return { field, size: 5 * megabyte };
    default:
      return { field, match, text };
  }
}

/** Folders that a rule can move to. The trash is a choice of its own, and mail for later needs a time. */
const canTake = (b: Mailbox) => !["inbox", "drafts", "trash", "later"].includes(b.role);

/** Changes a rule, or adds one. */
export default function RuleForm({ account, mailboxes, features, rule: given, isNew, onClose }: Props) {
  const [before] = useState(() => given ?? newRule());
  const [rule, setRule] = useState(before);
  // Someone who adds a rule should not forget to say where the mail goes.
  const [undecided, setUndecided] = useState(isNew && features.move);
  const saved = useAskFirst(!same(rule, before) || (isNew && features.move && !undecided), t.rules.discardText);
  const tags = useTags();
  const save = useSaveRules(account.id);
  const heading = useId();
  const change = (patch: Partial<Rule>) => {
    setRule((old) => ({ ...old, ...patch }));
    save.reset();
  };
  const then = (patch: Partial<RuleActions>) => setRule((old) => ({ ...old, then: { ...old.then, ...patch } }));
  const setCondition = (at: number, next: RuleCondition) => change({ if: rule.if.map((c, i) => (i === at ? next : c)) });

  const { folder, trash } = rule.then;
  const folders = sortFolders(mailboxes.filter(canTake));
  const gone = folder && !mailboxes.some((b) => b.name === folder) ? folder : undefined;
  const moveTo = (name: string | undefined, toTrash = false) => {
    setUndecided(false);
    then({ folder: name, trash: toTrash });
    save.reset();
  };
  const where = undecided ? "" : trash ? "trash" : folder ? `/${folder}` : "stays";

  return (
    <form
      aria-labelledby={heading}
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(
          { change: (c) => ({ ...c, rules: put(c.rules, isNew ? undefined : before, rule) }) },
          {
            onSuccess: () => {
              saved();
              onClose();
            },
          },
        );
      }}
    >
      <h3 id={heading} className="sr-only">
        {t.rules.form}
      </h3>
      <fieldset className="min-w-0 space-y-3">
        <legend className="mb-2 text-15 font-semibold">{t.rules.when}</legend>
        {rule.if.length > 1 && (
          <Select aria-label={t.rules.howMany} value={rule.any ? "any" : "all"} onChange={(e) => change({ any: e.target.value === "any" })}>
            <option value="all">{t.rules.all}</option>
            <option value="any">{t.rules.any}</option>
          </Select>
        )}
        {rule.if.map((c, i) => (
          <Condition
            key={i}
            n={String(i + 1)}
            condition={c}
            features={features}
            focus={i === 0 ? !c.text : rule.if.length > before.if.length && i === rule.if.length - 1}
            onChange={(next) => setCondition(i, next)}
            onRemove={rule.if.length > 1 ? () => change({ if: rule.if.filter((_, at) => at !== i) }) : undefined}
          />
        ))}
        {rule.if.length < 20 && (
          <Button icon="add" onClick={() => change({ if: [...rule.if, about("subject", {} as RuleCondition)] })}>
            {t.rules.addCondition}
          </Button>
        )}
      </fieldset>
      <fieldset className="min-w-0 space-y-2">
        <legend className="mb-2 text-15 font-semibold">{t.rules.then}</legend>
        {features.move && (
          <div className="flex flex-wrap items-end gap-2">
            <Field label={t.rules.where} className="min-w-52 flex-1">
              <Select
                required
                autoFocus={!!given && isNew}
                value={where}
                onChange={({ target: { value } }) => moveTo(value.startsWith("/") ? value.slice(1) : undefined, value === "trash")}
              >
                {undecided && (
                  <option value="" disabled>
                    {t.rules.choose}
                  </option>
                )}
                <option value="stays">{t.rules.stays}</option>
                <option value="trash">{t.folders.trash}</option>
                {gone && <option value={`/${gone}`}>{t.rules.goneFolder({ folder: gone })}</option>}
                {folders.map(({ mailbox }) => (
                  <option key={mailbox.id} value={`/${mailbox.name}`}>
                    {folderLabel(mailbox)}
                  </option>
                ))}
              </Select>
            </Field>
            <Button
              icon="add"
              onClick={() =>
                showDialog({
                  kind: "folder",
                  accountId: account.id,
                  // The server can give it another name than the user has typed.
                  onCreated: (id) => moveTo(queryClient.getQueryData(mailboxesQuery.queryKey)?.find((b) => b.id === id)?.name),
                })
              }
            >
              {t.folder.create}
            </Button>
          </div>
        )}
        <div>
          {features.flags && (
            <>
              <Check checked={rule.then.read} onChange={(e) => then({ read: e.target.checked })}>
                {t.rules.read}
              </Check>
              <Check checked={rule.then.star} onChange={(e) => then({ star: e.target.checked })}>
                {t.rules.star}
              </Check>
              {(tags.length > 0 || rule.then.tag) && (
                <Field label={t.rules.tag} className="my-2 max-w-80">
                  <Select value={rule.then.tag ?? ""} onChange={(e) => then({ tag: e.target.value || undefined })}>
                    <option value="">{t.rules.noTag}</option>
                    {rule.then.tag && !tags.some((x) => x.keyword === rule.then.tag) && <option value={rule.then.tag}>{rule.then.tag}</option>}
                    {tags.map((x) => (
                      <option key={x.id} value={x.keyword}>
                        {x.name}
                      </option>
                    ))}
                  </Select>
                </Field>
              )}
            </>
          )}
          <Check checked={rule.then.stop} onChange={(e) => then({ stop: e.target.checked })}>
            {t.rules.stop}
          </Check>
        </div>
      </fieldset>
      {save.isError && <Failure>{whyNot(save.error)}</Failure>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button onClick={() => leave(onClose)}>{t.cancel}</Button>
        <Button kind="main" type="submit" disabled={save.isPending}>
          {save.isPending ? t.saving : t.save}
        </Button>
      </div>
    </form>
  );
}

type ConditionProps = {
  /** Its number, from 1. */
  n: string;
  condition: RuleCondition;
  features: RuleFeatures;
  /** Its text is what the user types next. */
  focus: boolean;
  onChange: (next: RuleCondition) => void;
  onRemove?: () => void;
};

function Condition({ n, condition: c, features, focus, onChange, onRemove }: ConditionProps) {
  const offered = fields.filter((f) => f !== "attachment" || features.attachments || c.field === f);
  const hasText = c.field !== "larger" && c.field !== "attachment";
  return (
    <div role="group" aria-label={t.rules.condition({ n })} className="flex items-start gap-1">
      <div className="grid min-w-0 flex-1 grid-cols-2 gap-2 @lg:grid-cols-[10rem_9rem_1fr]">
        <Select aria-label={t.rules.condition({ n })} value={c.field} onChange={(e) => onChange(about(e.target.value as RuleField, c))} className={c.field === "attachment" ? "col-span-2" : ""}>
          {offered.map((f) => (
            <option key={f} value={f}>
              {t.rules.fields[f]}
            </option>
          ))}
        </Select>
        {hasText && (
          <>
            <Select aria-label={t.rules.match} value={c.match} onChange={(e) => onChange({ ...c, match: e.target.value as RuleMatch })}>
              {matches.map((m) => (
                <option key={m} value={m}>
                  {t.rules.matches[m]}
                </option>
              ))}
            </Select>
            <Input aria-label={t.rules.text} required autoFocus={focus} maxLength={500} autoCapitalize="none" value={c.text} onChange={(e) => onChange({ ...c, text: e.target.value })} className="@max-lg:col-span-2" />
          </>
        )}
        {c.field === "larger" && (
          <span className="flex items-center gap-2">
            <Input aria-label={t.rules.megabytes} type="number" required min={1} max={1024} value={c.size ? Math.round(c.size / megabyte) : ""} onChange={(e) => onChange({ ...c, size: Math.round(Number(e.target.value) * megabyte) })} />
            MB
          </span>
        )}
      </div>
      {onRemove && <IconButton icon="close" iconSize={18} label={t.rules.removeCondition({ n })} onClick={onRemove} />}
    </div>
  );
}
