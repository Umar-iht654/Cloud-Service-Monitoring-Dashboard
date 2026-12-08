import { Link } from "react-router-dom";
import { useNow } from "../../hooks/useNow";
import type { Incident } from "../../types/api";
import { formatDateTime, formatDuration } from "../../utils/formatters";
import { incidentServiceName, liveDurationSeconds } from "../../utils/incidents";
import { servicePath } from "../../utils/serviceRoutes";
import { ArrowRightIcon, CheckIcon } from "../ui/Icons";
import { IncidentStatusBadge } from "./IncidentStatusBadge";

interface IncidentListProps {
  incidents: Incident[];
  /** When the incidents were received, used to keep active durations ticking. */
  receivedAt: number;
  showService?: boolean;
  emptyTitle?: string;
  emptyMessage?: string;
  ariaLabel?: string;
}

function DurationValue({ incident, seconds }: { incident: Incident; seconds: number }) {
  if (incident.status === "active") {
    return (
      <span className="metric-tabular font-semibold text-rose-700">
        {formatDuration(seconds)}
        <span className="ml-1 text-xs font-medium text-rose-500">and counting</span>
      </span>
    );
  }

  return <span className="metric-tabular font-semibold text-slate-900">{formatDuration(seconds)}</span>;
}

function ResolvedValue({ incident }: { incident: Incident }) {
  if (!incident.resolved_at) {
    return <span className="font-medium text-rose-700">Ongoing</span>;
  }

  return <time dateTime={incident.resolved_at}>{formatDateTime(incident.resolved_at)}</time>;
}

function failedChecksLabel(count: number) {
  return `${count.toLocaleString()} failed ${count === 1 ? "check" : "checks"}`;
}

/** Shows the latest error only when it differs from the error that opened the incident. */
function LatestError({ incident }: { incident: Incident }) {
  if (!incident.last_error || incident.last_error === incident.cause) return null;

  return (
    <p className="mt-1 break-words text-xs text-slate-500 [overflow-wrap:anywhere]">
      Latest: {incident.last_error}
    </p>
  );
}

export function IncidentList({
  incidents,
  receivedAt,
  showService = true,
  emptyTitle = "No incidents recorded",
  emptyMessage = "Incidents are opened automatically when a monitored service fails a health check.",
  ariaLabel = "Incidents",
}: IncidentListProps) {
  // Only tick every second while an active incident's duration is on screen.
  const hasActive = incidents.some((incident) => incident.status === "active");
  const now = useNow(1_000, hasActive);

  if (incidents.length === 0) {
    return (
      <div className="rounded-2xl border border-dashed border-slate-200 bg-slate-50/70 px-6 py-10 text-center">
        <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-emerald-50 text-emerald-700 ring-1 ring-emerald-100">
          <CheckIcon className="h-6 w-6" />
        </div>
        <p className="mt-4 font-semibold text-slate-800">{emptyTitle}</p>
        <p className="mx-auto mt-1 max-w-lg text-sm leading-6 text-slate-500">{emptyMessage}</p>
      </div>
    );
  }

  return (
    <>
      <ul className="space-y-3 md:hidden" aria-label={ariaLabel}>
        {incidents.map((incident) => {
          const seconds = liveDurationSeconds(incident, receivedAt, now);

          return (
            <li
              key={incident.id}
              className={`rounded-2xl border bg-white p-4 shadow-sm ${
                incident.status === "active" ? "border-rose-200" : "border-slate-200/80"
              }`}
            >
              <div className="flex flex-wrap items-center justify-between gap-3">
                <IncidentStatusBadge status={incident.status} />
                <DurationValue incident={incident} seconds={seconds} />
              </div>
              {showService && (
                <Link
                  to={servicePath(incident.service_id, incidentServiceName(incident))}
                  className="mt-4 inline-flex min-w-0 max-w-full items-center gap-1.5 font-semibold text-cyan-700 transition hover:text-cyan-900"
                >
                  <span className="truncate">{incidentServiceName(incident)}</span>
                  <ArrowRightIcon className="h-4 w-4 shrink-0" />
                </Link>
              )}
              <p className="mt-2 break-words text-sm leading-6 text-slate-700 [overflow-wrap:anywhere]">
                {incident.cause}
              </p>
              <LatestError incident={incident} />
              <dl className="mt-4 grid grid-cols-2 gap-3 border-t border-slate-100 pt-3 text-xs">
                <div>
                  <dt className="font-medium text-slate-500">Started</dt>
                  <dd className="mt-0.5 text-slate-800">
                    <time dateTime={incident.started_at}>{formatDateTime(incident.started_at)}</time>
                  </dd>
                </div>
                <div>
                  <dt className="font-medium text-slate-500">Resolved</dt>
                  <dd className="mt-0.5 text-slate-800">
                    <ResolvedValue incident={incident} />
                  </dd>
                </div>
              </dl>
              <p className="mt-3 text-xs text-slate-500">{failedChecksLabel(incident.failed_check_count)}</p>
            </li>
          );
        })}
      </ul>

      <div
        className="hidden overflow-x-auto rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-cyan-600 focus-visible:ring-offset-2 md:block"
        role="region"
        aria-label={`Scrollable ${ariaLabel.toLowerCase()} table`}
        tabIndex={0}
      >
        <table className={`w-full text-left ${showService ? "min-w-[860px]" : "min-w-[720px]"}`}>
          <caption className="sr-only">
            {ariaLabel} with status, {showService ? "service, " : ""}cause, start and resolution times,
            duration and failed check count.
          </caption>
          <thead>
            <tr className="border-b border-slate-200 text-[11px] font-semibold uppercase tracking-wide text-slate-500">
              <th className="pb-3 pr-4" scope="col">Status</th>
              {showService && <th className="px-4 pb-3" scope="col">Service</th>}
              <th className="px-4 pb-3" scope="col">Cause</th>
              <th className="px-4 pb-3" scope="col">Started</th>
              <th className="px-4 pb-3" scope="col">Resolved</th>
              <th className="pb-3 pl-4" scope="col">Duration</th>
            </tr>
          </thead>
          <tbody>
            {incidents.map((incident) => {
              const seconds = liveDurationSeconds(incident, receivedAt, now);

              return (
                <tr
                  key={incident.id}
                  className={`border-b border-slate-100 align-top last:border-0 ${
                    incident.status === "active" ? "bg-rose-50/40" : "hover:bg-slate-50/70"
                  }`}
                >
                  <td className="py-4 pr-4">
                    <IncidentStatusBadge status={incident.status} />
                  </td>
                  {showService && (
                    <td className="px-4 py-4">
                      <Link
                        to={servicePath(incident.service_id, incidentServiceName(incident))}
                        className="inline-flex max-w-48 items-center gap-1.5 font-semibold text-cyan-700 transition hover:text-cyan-900"
                      >
                        <span className="truncate">{incidentServiceName(incident)}</span>
                        <ArrowRightIcon className="h-4 w-4 shrink-0" />
                      </Link>
                    </td>
                  )}
                  <td className="max-w-sm px-4 py-4 text-sm leading-6 text-slate-700">
                    <p className="break-words [overflow-wrap:anywhere]">{incident.cause}</p>
                    <LatestError incident={incident} />
                    <p className="mt-1 text-xs text-slate-500">{failedChecksLabel(incident.failed_check_count)}</p>
                  </td>
                  <td className="whitespace-nowrap px-4 py-4 text-sm text-slate-600">
                    <time dateTime={incident.started_at}>{formatDateTime(incident.started_at)}</time>
                  </td>
                  <td className="whitespace-nowrap px-4 py-4 text-sm text-slate-600">
                    <ResolvedValue incident={incident} />
                  </td>
                  <td className="whitespace-nowrap py-4 pl-4 text-sm">
                    <DurationValue incident={incident} seconds={seconds} />
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </>
  );
}
