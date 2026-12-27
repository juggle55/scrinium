import type { Ref } from "react";
import type { RichImage, RichSize } from "./api";
import { t } from "./i18n";
import { Button } from "./ui/Button";
import { errorText } from "./ui/classes";
import { Input, Select } from "./ui/Field";
import { IconButton } from "./ui/IconButton";

// What shows above the buttons of the text editor while a link or an image is changed.

type LinkProps = {
  address: string;
  /** It is no address. */
  bad: boolean;
  onChange: (address: string) => void;
  /** An empty address removes the link. */
  onDone: (address: string) => void;
  onCancel: () => void;
};

export function LinkBar({ address, bad, onChange, onDone, onCancel }: LinkProps) {
  return (
    <div
      className="flex flex-wrap items-center gap-2 px-1 py-2 text-14"
      onKeyDown={(e) => {
        if (e.key === "Enter" && e.target instanceof HTMLInputElement) {
          e.preventDefault();
          e.stopPropagation();
          onDone(address);
        } else if (e.key === "Escape") {
          e.preventDefault();
          onCancel();
        }
      }}
    >
      <Input
        autoFocus
        type="text"
        inputMode="url"
        autoCapitalize="none"
        aria-label={t.editor.address}
        placeholder={t.editor.address}
        aria-invalid={bad || undefined}
        className="!w-auto min-w-40 flex-1"
        value={address}
        onChange={(e) => onChange(e.target.value)}
      />
      <Button onClick={() => onDone(address)}>{t.editor.apply}</Button>
      <Button onClick={() => onDone("")}>{t.editor.noLink}</Button>
      {bad && (
        <span role="alert" className={errorText}>
          {t.editor.badAddress}
        </span>
      )}
    </div>
  );
}

type ImageProps = {
  image: RichImage;
  altField: Ref<HTMLInputElement>;
  onChange: (patch: Partial<RichImage>, typing?: boolean) => void;
  /** Goes back into the text. */
  onDone: () => void;
  onRemove: () => void;
  /** Attaches the original in its place, if it is still here. */
  onOriginal?: () => void;
};

export function ImageBar({ image, altField, onChange, onDone, onRemove, onOriginal }: ImageProps) {
  return (
    <div
      role="group"
      aria-label={t.editor.chosenImage}
      data-image-bar
      className="flex flex-wrap items-center gap-2 px-1 py-2 text-14"
      onKeyDown={(e) => {
        if (e.key === "Escape" || (e.key === "Enter" && e.target instanceof HTMLInputElement)) {
          e.preventDefault();
          e.stopPropagation();
          onDone();
        }
      }}
    >
      <Input
        ref={altField}
        type="text"
        maxLength={500}
        aria-label={t.editor.alt}
        placeholder={t.editor.alt}
        title={t.editor.altNote}
        className="!w-auto min-w-40 flex-1"
        value={image.alt ?? ""}
        onChange={(e) => onChange({ alt: e.target.value }, true)}
      />
      <Select aria-label={t.editor.size} className="!w-auto" value={image.size} onChange={(e) => onChange({ size: e.target.value as RichSize })}>
        {(["small", "medium", "full"] as const).map((size) => (
          <option key={size} value={size}>
            {t.editor.sizes[size]}
          </option>
        ))}
      </Select>
      {onOriginal && <Button onClick={onOriginal}>{t.editor.original}</Button>}
      <IconButton icon="trash" tone="danger" label={t.editor.removeImage} onClick={onRemove} />
    </div>
  );
}
