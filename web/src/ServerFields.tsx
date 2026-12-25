import type { Security } from "./api";
import { t } from "./i18n";
import { Labelled } from "./parts";
import { field } from "./ui/classes";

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
    <fieldset>
      <legend className="text-14 font-medium">{title}</legend>
      <div className="mt-1 grid gap-4 sm:grid-cols-[1fr_6rem_9rem]">
        <Labelled label={t.account.server}>
          <input
            className={field}
            required
            autoCapitalize="none"
            value={value.host}
            onChange={(e) => onChange({ ...value, host: e.target.value })}
          />
        </Labelled>
        <Labelled label={t.account.port}>
          <input
            className={field}
            type="number"
            required
            min={1}
            max={65535}
            value={value.port || ""}
            onChange={(e) => onChange({ ...value, port: Number(e.target.value) })}
          />
        </Labelled>
        <Labelled label={t.account.encryption}>
          <select
            className={field}
            value={value.security}
            onChange={(e) => changeSecurity(e.target.value as Security)}
          >
            <option value="tls">TLS</option>
            <option value="starttls">STARTTLS</option>
            <option value="none">{t.account.noEncryption}</option>
          </select>
        </Labelled>
      </div>
    </fieldset>
  );
}
