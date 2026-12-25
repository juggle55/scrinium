import type { Security } from "../api";
import { t } from "../i18n";
import { Field, Input, Select } from "../ui/Field";

type ServerValue = { host: string; port: number; security: Security };

/** Where one server is, and how to connect to it. */
export default function ServerFields({
  title,
  ports,
  onChange,
  ...value
}: ServerValue & {
  title: string;
  ports: Record<Security, number>;
  onChange: (value: ServerValue) => void;
}) {
  function changeSecurity(security: Security) {
    // Move to the usual port, unless someone chose an unusual one.
    const usual = Object.values(ports).includes(value.port);
    onChange({ ...value, security, port: usual ? ports[security] : value.port });
  }

  return (
    <fieldset className="min-w-0">
      <legend className="mb-2 text-15 font-semibold">{title}</legend>
      <div className="grid grid-cols-2 gap-4 @lg:grid-cols-[1fr_6rem_10rem]">
        <Field label={t.account.server} className="@max-lg:col-span-2">
          <Input required autoCapitalize="none" value={value.host} onChange={(e) => onChange({ ...value, host: e.target.value })} />
        </Field>
        <Field label={t.account.port}>
          <Input type="number" required min={1} max={65535} value={value.port || ""} onChange={(e) => onChange({ ...value, port: Number(e.target.value) })} />
        </Field>
        <Field label={t.account.encryption}>
          <Select value={value.security} onChange={(e) => changeSecurity(e.target.value as Security)}>
            <option value="tls">TLS</option>
            <option value="starttls">STARTTLS</option>
            <option value="none">{t.account.noEncryption}</option>
          </Select>
        </Field>
      </div>
    </fieldset>
  );
}
