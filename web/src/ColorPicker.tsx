import { t } from "./i18n";
import { palette } from "./themes/data.ts";

export default function ColorPicker({ value, onChange }: { value: string; onChange: (color: string) => void }) {
  return (
    <fieldset>
      <legend className="text-14 font-medium">{t.account.color}</legend>
      {/* Each target is larger than its circle. */}
      <div className="-ml-2 flex flex-wrap items-center">
        {palette.map((color) => (
          <button key={color} type="button" aria-label={t.account.colorNamed({ color })} aria-pressed={value === color} onClick={() => onChange(color)} className="group flex size-11 items-center justify-center rounded-full max-md:size-12">
            <span style={{ backgroundColor: color }} className="size-7 rounded-full outline-offset-2 outline-focus group-aria-pressed:outline-2" />
          </button>
        ))}
        <input type="color" aria-label={t.account.otherColor} value={value} onChange={(e) => onChange(e.target.value)} className="ml-1.5 h-11 w-14 cursor-pointer max-md:h-12" />
      </div>
    </fieldset>
  );
}
