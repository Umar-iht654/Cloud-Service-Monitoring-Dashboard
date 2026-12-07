import { Link } from "react-router-dom";
import { useNow } from "../../hooks/useNow";
import type { Incident } from "../../types/api";
import { formatDuration, formatRelativeTime } from "../../utils/formatters";
import { incidentServiceName, liveDurationSeconds } from "../../utils/incidents";
import { servicePath } from "../../utils/serviceRoutes";
import { ArrowRightIcon, CheckIcon, IncidentIcon } from "../ui/Icons";

interface ActiveIncidentsCardProps {
  /** Total active incidents, which may be more than the incidents listed. */
  activeCount: number;
  incidents: Incident[];
  receivedAt: number;
  /** Set when the incident list could not be loaded; the count is still shown. */
  error?: string;
  maxVisible?: number;
}

export function ActiveIncidentsCard({
  activeCount,
  incidents,
  receivedAt,
  error,
  maxVisible = 3,
}: ActiveIncidentsCardProps) {
  const visible = incidents.slice(0, maxVisible);
  const hiddenCount = Math.max(0, activeCount - visible.length);
  const hasActive = activeCount > 0;
  const now = useNow(1_000, visible.length > 0);

  return (
    <section
      aria-labelledby="active-incidents-heading"
      className={`premium-surface mt-5 rounded-2xl border bg-white p-5 ${
        hasActive ? "border-rose-200" : "border-slate-200/80"
      }`}
    >
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <span
            className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-xl ring-1 ring-inset ${
              hasActive
                ? "bg-rose-50 text-rose-700 ring-rose-100"
                : "bg-emerald-50 text-emerald-700 ring-emerald-100"
            }`}
          >
            {hasActive ? <IncidentIcon className="h-5 w-5" /> : <CheckIcon className="h-5 w-5" />}
          </span>
          <div>
            <h2 id="active-incidents-heading" className="text-sm font-medium text-slate-500">
              Active incidents
            </h2>
            <p
              className={`metric-tabular text-2xl font-semibold tracking-[-0.04em] ${
                hasActive ? "text-rose-700" : "text-slate-950"
              }`}
            >
              {activeCount.toLocaleString()}
            </p>
          </div>
        </div>
        <Link
          to="/incidents"
          className="inline-flex items-center gap-1.5 self-start text-sm font-semibold text-cyan-700 transition hover:text-cyan-900 sm:self-auto"
        >
          View all incidents
          <ArrowRightIcon className="h-4 w-4" />
        </Link>
      </div>

      {!hasActive ? (
        <p className="mt-4 text-sm text-slate-500">
          No open incidents. Every monitored service passed its latest health check.
        </p>
      ) : error && visible.length === 0 ? (
        <p role="status" className="mt-4 text-sm text-amber-800">
          Incident details are temporarily unavailable. {error}
        </p>
      ) : (
        <ul className="mt-4 divide-y divide-slate-100 border-t border-slate-100">
          {visible.map((incident) => (
            <li
              key={incident.id}
              className="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:justify-between sm:gap-6"
            >
              <div className="min-w-0">
                <Link
                  to={servicePath(incident.service_id, incidentServiceName(incident))}
                  className="inline-flex max-w-full items-center gap-2 font-semibold text-slate-900 transition hover:text-cyan-800"
                >
                  <span aria-hidden="true" className="incident-live-dot h-1.5 w-1.5 shrink-0 rounded-full bg-rose-500" />
                  <span className="truncate">{incidentServiceName(incident)}</span>
                </Link>
                <p className="mt-0.5 truncate text-sm text-slate-500" title={incident.last_error || incident.cause}>
                  {incident.last_error || incident.cause}
                </p>
              </div>
              <div className="shrink-0 text-sm sm:text-right">
                <p className="metric-tabular font-semibold text-rose-700">
                  Down for {formatDuration(liveDurationSeconds(incident, receivedAt, now))}
                </p>
                <p className="text-xs text-slate-500">
                  Started <time dateTime={incident.started_at}>{formatRelativeTime(incident.started_at)}</time>
                </p>
              </div>
            </li>
          ))}
          {hiddenCount > 0 && (
            <li className="pt-3 text-sm text-slate-500">
              +{hiddenCount.toLocaleString()} more active{" "}
              {hiddenCount === 1 ? "incident" : "incidents"}
            </li>
          )}
        </ul>
      )}
    </section>
  );
}
