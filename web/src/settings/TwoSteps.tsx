import { useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, ApiError, type NewFactor, type User } from "../api";
import { CodeInput } from "../CodeStep";
import { copy } from "../copy";
import { dateTime } from "../format";
import { say, t } from "../i18n";
import { ConfirmRemoval, Failure } from "../parts";
import { reloadLogins, secondFactorQuery } from "../queries";
import { leave } from "../router";
import { appLink, asFile, inGroups } from "../twoSteps.ts";
import { Button, LinkButton } from "../ui/Button";
import { Field } from "../ui/Field";
import { QrCode } from "../ui/QrCode";
import { useAskFirst } from "../unsaved";
import { useConfirmed } from "./confirmed";
import { Section } from "./Section";

/** So few that it is time for new ones. */
const few = 3;

/** A code from an app after the password. */
export function TwoSteps({ user }: { user: User }) {
  const factor = useQuery(secondFactorQuery).data;
  const [setup, setSetup] = useState<NewFactor>();
  const [codes, setCodes] = useState<string[]>();
  const ask = useConfirmed(api.askSecondFactor, { onSuccess: setSetup });
  if (!factor) {
    return null;
  }
  return (
    <Section title={t.twoSteps.title} about={t.twoSteps.about}>
      {codes ? (
        <Codes user={user} codes={codes} onDone={() => setCodes(undefined)} />
      ) : setup ? (
        <Setup
          user={user}
          setup={setup}
          onDone={(made) => {
            setSetup(undefined);
            setCodes(made);
          }}
          onCancel={() => setSetup(undefined)}
        />
      ) : factor.on ? (
        <On since={factor.since} left={factor.codesLeft} onCodes={setCodes} />
      ) : factor.problem ? (
        <p>{say(factor.problem)}</p>
      ) : (
        <Button kind="main" icon="security" disabled={ask.isPending} onClick={() => ask.mutate(undefined)}>
          {t.twoSteps.turnOn}
        </Button>
      )}
      {ask.error && <Failure>{ask.error.message}</Failure>}
    </Section>
  );
}

type SetupProps = { user: User; setup: NewFactor; onDone: (codes: string[]) => void; onCancel: () => void };

/** Nothing is on before the app has shown a right code. */
function Setup({ user, setup: { setup, key }, onDone, onCancel }: SetupProps) {
  const [code, setCode] = useState("");
  const add = useMutation({
    mutationFn: () => api.addSecondFactor({ setup, code }),
    onSuccess: ({ codes }) => onDone(codes),
    onError: () => setCode(""),
    onSettled: reloadLogins,
    gcTime: 0,
  });
  const over = add.error instanceof ApiError && add.error.code === "factorSetupOver";
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        add.mutate();
      }}
      className="space-y-4"
    >
      <p>{t.twoSteps.scan}</p>
      <QrCode text={appLink(user.name, key)} label={t.twoSteps.qrCode} />
      <p className="text-muted">{t.twoSteps.noCamera}</p>
      <p translate="no" className="rounded-control border border-line-strong bg-surface-raised p-3 font-mono text-14 select-all">
        {inGroups(key)}
      </p>
      <div className="flex flex-wrap gap-2">
        <Button icon="copy" onClick={() => void copy(key, t.twoSteps.keyCopied)}>
          {t.twoSteps.copyKey}
        </Button>
        <LinkButton href={appLink(user.name, key)}>{t.twoSteps.openApp}</LinkButton>
      </div>
      <Field label={t.twoSteps.firstCode} className="max-w-80">
        <CodeInput value={code} onChange={setCode} />
      </Field>
      {add.isError && <Failure>{add.error.message}</Failure>}
      <div className="flex flex-wrap gap-2">
        <Button kind="main" type="submit" disabled={add.isPending || over}>
          {t.twoSteps.turnOn}
        </Button>
        <Button onClick={onCancel}>{t.cancel}</Button>
      </div>
    </form>
  );
}

/** Recovery codes, which are shown only once. */
function Codes({ user, codes, onDone }: { user: User; codes: string[]; onDone: () => void }) {
  useAskFirst(true, t.twoSteps.codesDiscard);
  return (
    <div data-recovery className="space-y-3 rounded-card border border-accent p-4">
      <p role="status" className="font-semibold">
        {t.twoSteps.codesTitle}
      </p>
      <p>{t.twoSteps.codesText}</p>
      <ul translate="no" className="grid gap-x-6 gap-y-1 rounded-control border border-line-strong bg-surface-raised p-3 font-mono text-14 select-all @sm:grid-cols-2">
        {codes.map((code) => (
          <li key={code}>{code}</li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-2">
        <Button icon="copy" onClick={() => void copy(codes.join("\n"), t.twoSteps.codesCopied)}>
          {t.twoSteps.copyCodes}
        </Button>
        <LinkButton icon="download" href={asFile(t.twoSteps.fileTitle({ name: user.name }), codes)} download="scrinium-codes.txt">
          {t.twoSteps.saveCodes}
        </LinkButton>
        <Button kind="main" onClick={onDone}>
          {t.twoSteps.codesDone}
        </Button>
      </div>
    </div>
  );
}

function On({ since, left, onCodes }: { since: string; left: number; onCodes: (codes: string[]) => void }) {
  const [asked, setAsked] = useState<"codes" | "off">();
  const renew = useConfirmed(api.newRecoveryCodes, { onSuccess: ({ codes }) => onCodes(codes) });
  const remove = useConfirmed(api.removeSecondFactor);
  const forget = () => leave(() => setAsked(undefined));
  return (
    <>
      <p className="text-success">✓ {t.twoSteps.on({ date: dateTime(since) })}</p>
      <p className={left < few ? "text-warning" : "text-muted"}>{t.twoSteps.codesLeft({ n: left })}</p>
      <div className="flex flex-wrap gap-2">
        <Button disabled={asked === "codes"} onClick={() => setAsked("codes")}>
          {t.twoSteps.newCodes}
        </Button>
        <Button disabled={asked === "off"} onClick={() => setAsked("off")}>
          {t.twoSteps.turnOff}
        </Button>
      </div>
      {asked === "codes" && (
        <ConfirmRemoval button={t.twoSteps.newCodes} removal={{ mutate: () => renew.mutate(undefined), isPending: renew.isPending, error: renew.error }} onKeep={forget}>
          {t.twoSteps.reallyNew}
        </ConfirmRemoval>
      )}
      {asked === "off" && (
        <ConfirmRemoval button={t.twoSteps.turnOff} removal={{ mutate: () => remove.mutate(undefined), isPending: remove.isPending, error: remove.error }} onKeep={forget}>
          {t.twoSteps.reallyOff}
        </ConfirmRemoval>
      )}
    </>
  );
}
