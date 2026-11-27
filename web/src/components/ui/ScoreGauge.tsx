"use client";

export function ScoreGauge({
  score,
  size = 56,
  strokeWidth = 5,
}: {
  score?: number | null;
  size?: number;
  strokeWidth?: number;
}) {
  const val = typeof score === "number" && !Number.isNaN(score) ? Math.max(0, Math.min(100, Math.round(score))) : null;
  const radius = (size - strokeWidth) / 2;
  const circumference = 2 * Math.PI * radius;
  const offset = val === null ? circumference : circumference - (val / 100) * circumference;

  let color = "var(--text-muted)";
  if (val !== null) {
    if (val >= 75) color = "#16a34a";
    else if (val >= 50) color = "#2563eb";
    else if (val >= 30) color = "#d97706";
    else color = "#dc2626";
  }

  return (
    <div className="relative inline-flex items-center justify-center shrink-0" style={{ width: size, height: size }}>
      <svg width={size} height={size} className="-rotate-90">
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          fill="none"
          stroke="var(--surface-muted)"
          strokeWidth={strokeWidth}
        />
        {val !== null && (
          <circle
            cx={size / 2}
            cy={size / 2}
            r={radius}
            fill="none"
            stroke={color}
            strokeWidth={strokeWidth}
            strokeDasharray={circumference}
            strokeDashoffset={offset}
            strokeLinecap="round"
            className="transition-all duration-500"
          />
        )}
      </svg>
      <span
        className="absolute font-mono text-xs font-bold tabular-nums"
        style={{ color: val !== null ? "var(--text)" : "var(--text-muted)" }}
      >
        {val !== null ? val : "--"}
      </span>
    </div>
  );
}
