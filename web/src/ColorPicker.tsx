import { t } from "./i18n";
import { colors } from "./presets";

export default function ColorPicker({ value, onChange }: { value: string; onChange: (color: string) => void }) {
  return (
    <fieldset>
      <legend className="text-sm font-medium">{t.account.color}</legend>
      <div className="mt-2 flex flex-wrap items-center gap-2">
        {colors.map((color) => (
          <button
            key={color}
            type="button"
            aria-label={t.account.colorNamed({ color })}
            aria-pressed={value === color}
            onClick={() => onChange(color)}
            style={{ backgroundColor: color }}
            className="h-7 w-7 rounded-full ring-offset-2 aria-pressed:ring-2 aria-pressed:ring-zinc-500 dark:ring-offset-zinc-950"
          />
        ))}
        <input
          type="color"
          aria-label={t.account.otherColor}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          className="h-7 w-10"
        />
      </div>
    </fieldset>
  );
}
