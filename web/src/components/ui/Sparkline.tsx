"use client";

export function Sparkline({
  values,
  width = 88,
  height = 24,
  color = "var(--accent)",
}: {
  values: number[];
  width?: number;
  height?: number;
  color?: string;
}) {
  const safe = values.length > 0 ? values : [0, 0];
  const max = Math.max(1, ...safe);
  const stepX = safe.length > 1 ? width / (safe.length - 1) : width;
  const points = safe
    .map((v, idx) => {
      const x = Math.round(idx * stepX * 10) / 10;
      const y = Math.round((height - 2 - (v / max) * (height - 4)) * 10) / 10;
      return `${x},${y}`;
    })
    .join(" ");

  return (
    <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} className="overflow-visible">
      <polyline
        fill="none"
        stroke={color}
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        points={points}
      />
    </svg>
  );
}
