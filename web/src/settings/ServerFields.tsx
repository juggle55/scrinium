import type { Security } from "../api";
import { t } from "../i18n";
import { Field, Input, Select } from "../ui/Field";

/** Empty values are as usual, where that is allowed. */
type ServerValue = { host: string; port: number; security: Security | "" };

type Props = ServerValue & {
  title: string;
  /** Only for screen readers, if the title is there already. */
  hideTitle?: boolean;
  /** The usual ports. */
  ports?: Record<Security, number>;
  /** What counts if a field is empty. Without that, all are needed. */
  usual?: { host: string; port: number };
  onChange: (value: ServerValue) => void;
};

/** Where one server is, and how to connect to it. */
export default function ServerFields({ title, hideTitle, ports, usual, onChange, ...value }: Props) {
  function changeSecurity(security: Security | "") {
    // Move to the usual port, unless someone chose an unusual one.
    const move = ports && security && Object.values(ports).includes(value.port);
    onChange({ ...value, security, port: move ? ports[security] : value.port });
  }

  return (
    <fieldset className="min-w-0">
      <legend className={hideTitle ? "sr-only" : "mb-2 text-15 font-semibold"}>{title}</legend>
      <div className="grid grid-cols-2 gap-4 @lg:grid-cols-[1fr_6rem_10rem]">
        <Field label={t.account.server} className="@max-lg:col-span-2">
          <Input required={!usual} placeholder={usual?.host} autoCapitalize="none" value={value.host} onChange={(e) => onChange({ ...value, host: e.target.value })} />
        </Field>
        <Field label={t.account.port}>
          <Input type="number" required={!usual} placeholder={usual && String(usual.port)} min={1} max={65535} value={value.port || ""} onChange={(e) => onChange({ ...value, port: Number(e.target.value) })} />
        </Field>
        <Field label={t.account.encryption}>
          <Select value={value.security} onChange={(e) => changeSecurity(e.target.value as Security | "")}>
            {usual && <option value="">{t.account.asUsual}</option>}
            <option value="tls">TLS</option>
            <option value="starttls">STARTTLS</option>
            <option value="none">{t.account.noEncryption}</option>
          </Select>
        </Field>
      </div>
    </fieldset>
  );
}
