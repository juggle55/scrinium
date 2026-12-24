import { api, type MessageDetail } from "./api";
import { fullDateTime } from "./format";
import { t } from "./i18n";
import { Buttons, Modal } from "./Modal";
import { secondaryButton } from "./ui";

/** Where a message comes from, and the way to its original. */
export default function Origin({ message: m }: { message: MessageDetail }) {
  const o = m.origin;
  const rows = [
    [t.message.from, m.from.map((a) => (a.name ? `${a.name} <${a.addr}>` : a.addr)).join(", ")],
    ["Return-Path", o.returnPath],
    [t.message.date, m.date && fullDateTime(m.date)],
    ["DMARC", o.dmarc],
    ["DKIM", o.dkim],
    ["SPF", o.spf],
  ];
  return (
    <Modal title={t.message.original}>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
        {rows
          .filter(([, value]) => value)
          .map(([label, value]) => (
            <div key={label} className="contents">
              <dt className="text-zinc-500">{label}</dt>
              <dd className="min-w-0 break-words">{value}</dd>
            </div>
          ))}
      </dl>
      <p className="text-sm text-zinc-500">{o.server ? t.message.checkedBy({ server: o.server === "-" ? t.imageSettings.unnamed : o.server }) : t.message.notChecked}</p>
      <div className="flex flex-wrap gap-2">
        <a href={api.getSourceUrl(m.id)} target="_blank" rel="noopener noreferrer" className={secondaryButton}>
          {t.message.source}
        </a>
        <a href={api.getSourceUrl(m.id, { download: true })} download="message.eml" className={secondaryButton}>
          {t.message.download}
        </a>
      </div>
      <Buttons close={t.close} />
    </Modal>
  );
}
