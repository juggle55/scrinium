import { useMemo } from "react";
import { qrCode } from "../qr.ts";
import { qrColors } from "../themes/data.ts";

/** Readers need it dark on light, in every theme, with some space around. */
const margin = 4;

/** A QR code. label says what it is for. */
export function QrCode({ text, label }: { text: string; label: string }) {
  const { size, path } = useMemo(() => {
    const rows = qrCode(text);
    return { size: rows.length + 2 * margin, path: rows.flatMap((row, y) => row.map((on, x) => (on ? `M${x + margin} ${y + margin}h1v1h-1z` : ""))).join("") };
  }, [text]);
  return (
    <svg role="img" aria-label={label} viewBox={`0 0 ${size} ${size}`} shapeRendering="crispEdges" className="w-full max-w-60 rounded-control border border-line">
      <rect width={size} height={size} fill={qrColors.light} />
      <path d={path} fill={qrColors.dark} />
    </svg>
  );
}
