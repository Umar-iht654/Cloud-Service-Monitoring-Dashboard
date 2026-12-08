import type { IncidentStatus } from "../../types/api";

const styles: Record<IncidentStatus, { badge: string; dot: string; label: string }> = {
  active: {
    badge: "border-rose-200 bg-rose-50 text-rose-700",
    dot: "incident-live-dot bg-rose-500",
    label: "Active",
  },
  resolved: {
    badge: "border-emerald-200 bg-emerald-50 text-emerald-700",
    dot: "bg-emerald-500",
    label: "Resolved",
  },
};

export function IncidentStatusBadge({ status }: { status: IncidentStatus }) {
  const style = styles[status];

  return (
    <span
      aria-label={`Incident status: ${style.label}`}
      className={`inline-flex shrink-0 items-center gap-2 whitespace-nowrap rounded-full border px-2.5 py-1 text-xs font-semibold ${style.badge}`}
    >
      <span aria-hidden="true" className={`h-1.5 w-1.5 rounded-full ${style.dot}`} />
      {style.label}
    </span>
  );
}
