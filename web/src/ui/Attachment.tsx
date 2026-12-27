import { t } from "../i18n";
import { Icon } from "./Icon";

type Props = {
  name: string;
  /** As it is shown: "48 KB". */
  size: string;
  /** Where to load it from. */
  href?: string;
  /** While it is uploaded: 0 to 1. */
  progress?: number;
  /** For the form for writing. */
  onRemove?: () => void;
  className?: string;
};

const button = "flex size-11 shrink-0 items-center justify-center rounded-row text-muted hover:bg-selected/50 hover:text-text max-md:size-12";

/** A file of a message, or of one that is being written. */
export function Attachment({ name, size, href, progress, onRemove, className = "" }: Props) {
  return (
    <div className={`relative flex h-13 max-w-full items-center overflow-hidden rounded-rail border border-line-strong bg-surface-raised pr-1 pl-3.5 max-md:h-14 max-md:pl-4 ${className}`}>
      <Icon name="attachment" className="text-muted" />
      <span className="ml-2.5 min-w-0 flex-1">
        <span className="block truncate text-14 leading-[18px] font-semibold max-md:text-15" title={name}>
          {name}
        </span>
        <span className="block text-12 text-muted">{size}</span>
      </span>
      {href && (
        <a href={href} download={name} aria-label={t.blocks.download({ name })} title={t.blocks.download({ name })} className={button}>
          <Icon name="download" size={18} className="max-md:size-5" />
        </a>
      )}
      {onRemove && (
        <button type="button" onClick={onRemove} aria-label={t.blocks.remove({ name })} title={t.blocks.remove({ name })} className={button}>
          <Icon name="close" size={16} />
        </button>
      )}
      {progress !== undefined && progress < 1 && (
        <span role="progressbar" aria-label={name} aria-valuenow={Math.round(progress * 100)} className="pointer-events-none absolute inset-x-0 bottom-0 h-1 bg-line">
          <span className="block h-full bg-accent" style={{ width: `${progress * 100}%` }} />
        </span>
      )}
    </div>
  );
}
