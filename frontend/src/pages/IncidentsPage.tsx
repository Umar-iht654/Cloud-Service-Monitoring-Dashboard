import { useCallback, useEffect, useRef, useState } from "react";
import { getApiErrorMessage } from "../api/client";
import { SampleDataBadge } from "../components/auth/DemoWorkspace";
import { IncidentList } from "../components/incidents/IncidentList";
import { IncidentTimeline } from "../components/incidents/IncidentTimeline";
import { IncidentsPageSkeleton } from "../components/incidents/IncidentsPageSkeleton";
import { ErrorState } from "../components/ui/ErrorState";
import { ActivityIcon, CheckIcon, IncidentIcon, RefreshIcon } from "../components/ui/Icons";
import { useAuth } from "../context/AuthContext";
import { useMonitoringReadSource } from "../hooks/useMonitoringReadSource";
import type {
  Incident,
  IncidentTimelineRange,
  IncidentTimelineResponse,
} from "../types/api";
import { formatDateTime, formatDuration } from "../utils/formatters";
import { medianResolvedDurationSeconds } from "../utils/incidents";

const RESOLVED_LIMIT = 50;

export function IncidentsPage() {
  const { isAnonymous } = useAuth();
  const monitoringReadSource = useMonitoringReadSource();
  const [activeIncidents, setActiveIncidents] = useState<Incident[]>([]);
  const [resolvedIncidents, setResolvedIncidents] = useState<Incident[]>([]);
  const [activeCount, setActiveCount] = useState(0);
  const [timelineRange, setTimelineRange] = useState<IncidentTimelineRange>("24h");
  const [timeline, setTimeline] = useState<IncidentTimelineResponse | null>(null);
  const [timelineLoading, setTimelineLoading] = useState(false);
  const [timelineError, setTimelineError] = useState("");
  // The interval refresh reads the current range from here, so changing it does not restart polling.
  const timelineRangeRef = useRef<IncidentTimelineRange>("24h");
  const timelineRequest = useRef(0);
  const [receivedAt, setReceivedAt] = useState(() => Date.now());
  const [lastUpdatedAt, setLastUpdatedAt] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState("");
  const [refreshError, setRefreshError] = useState("");
  const requestVersion = useRef(0);

  // The timeline loads separately, so a slow or failed timeline never holds up or hides the lists.
  const loadTimeline = useCallback(async (range: IncidentTimelineRange) => {
    const currentRequest = ++timelineRequest.current;
    setTimelineLoading(true);

    try {
      const response = await monitoringReadSource.getIncidentTimeline(range);
      if (currentRequest !== timelineRequest.current) return;
      setTimeline(response);
      setTimelineError("");
    } catch (requestError) {
      if (currentRequest !== timelineRequest.current) return;
      // The previous timeline stays on screen with this notice.
      setTimelineError(getApiErrorMessage(requestError, "Unable to load the incident timeline."));
    } finally {
      if (currentRequest === timelineRequest.current) setTimelineLoading(false);
    }
  }, [monitoringReadSource]);

  const changeTimelineRange = (range: IncidentTimelineRange) => {
    timelineRangeRef.current = range;
    setTimelineRange(range);
    void loadTimeline(range);
  };

  const loadIncidents = useCallback(async (silent = false) => {
    const currentRequest = ++requestVersion.current;
    void loadTimeline(timelineRangeRef.current);
    if (silent) {
      setRefreshing(true);
      setRefreshError("");
    } else {
      setLoading(true);
      setError("");
    }

    try {
      const [activeResponse, resolvedResponse] = await Promise.all([
        monitoringReadSource.getIncidents("active", 200),
        monitoringReadSource.getIncidents("resolved", RESOLVED_LIMIT),
      ]);
      if (currentRequest !== requestVersion.current) return;

      const now = Date.now();
      setActiveIncidents(activeResponse.incidents);
      setResolvedIncidents(resolvedResponse.incidents);
      setActiveCount(activeResponse.active_count);
      setReceivedAt(now);
      setLastUpdatedAt(new Date(now).toISOString());
      setError("");
    } catch (requestError) {
      if (currentRequest !== requestVersion.current) return;
      const message = getApiErrorMessage(requestError, "Unable to load incidents.");
      if (silent) setRefreshError(message);
      else setError(message);
    } finally {
      if (currentRequest === requestVersion.current) {
        setLoading(false);
        setRefreshing(false);
      }
    }
  }, [loadTimeline, monitoringReadSource]);

  useEffect(() => {
    void loadIncidents();
    const interval = window.setInterval(() => void loadIncidents(true), 30_000);
    return () => {
      window.clearInterval(interval);
      requestVersion.current += 1;
      timelineRequest.current += 1;
    };
  }, [loadIncidents]);

  if (loading) {
    return (
      <div className="mx-auto w-full max-w-[1500px] px-4 py-7 sm:px-6 lg:px-8 lg:py-9">
        <IncidentsPageSkeleton />
      </div>
    );
  }

  if (error) {
    return (
      <div className="mx-auto max-w-4xl px-4 py-9 sm:px-6">
        <ErrorState title="Incidents unavailable" message={error} onRetry={() => void loadIncidents()} />
      </div>
    );
  }

  const medianRecovery = medianResolvedDurationSeconds(resolvedIncidents);

  return (
    <div className="mx-auto w-full max-w-[1500px] px-4 py-7 sm:px-6 lg:px-8 lg:py-9">
      <header
        className="dashboard-hero rounded-[1.75rem] px-5 py-6 text-white sm:px-7 sm:py-7 lg:px-9"
        aria-busy={refreshing}
      >
        <div className="relative z-10 flex flex-col gap-7 lg:flex-row lg:items-end lg:justify-between">
          <div className="max-w-2xl">
            <div className="flex items-center gap-2 text-xs font-semibold uppercase tracking-[0.2em] text-rose-300">
              <span className="h-1.5 w-1.5 rounded-full bg-rose-300 shadow-[0_0_10px_rgba(253,164,175,0.75)]" />
              Outage tracking
            </div>
            <div className="mt-4 flex flex-wrap items-center gap-3">
              <h1 className="text-3xl font-semibold tracking-[-0.04em] sm:text-4xl lg:text-[2.8rem]">
                Incidents
              </h1>
              {isAnonymous && <SampleDataBadge onDark />}
            </div>
            <p className="mt-3 max-w-xl text-sm leading-6 text-slate-400 sm:text-base">
              Each outage is tracked automatically from its first failed check until the service recovers.
            </p>
            <div className="mt-5 inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/[0.05] px-3 py-1.5 text-xs font-medium text-slate-300 backdrop-blur-sm">
              <ActivityIcon className="h-4 w-4 text-cyan-300" />
              Refreshes automatically every 30 seconds
            </div>
          </div>

          <button
            type="button"
            onClick={() => void loadIncidents(true)}
            disabled={refreshing}
            aria-label={refreshing ? "Refreshing incidents" : "Refresh incidents"}
            className="inline-flex self-start items-center gap-2 whitespace-nowrap rounded-xl border border-white/10 bg-white/[0.06] px-3.5 py-2.5 text-sm font-semibold text-slate-200 backdrop-blur-sm transition hover:bg-white/10 disabled:opacity-60 lg:self-auto"
          >
            <RefreshIcon className={`h-4 w-4 ${refreshing ? "animate-spin" : ""}`} />
            {refreshing ? "Refreshing…" : "Refresh"}
          </button>
        </div>
      </header>

      {refreshError && (
        <div
          role="status"
          aria-live="polite"
          className="notice-enter mt-5 flex flex-col gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900 sm:flex-row sm:items-center sm:justify-between"
        >
          <p>
            <span className="font-semibold">Refresh unsuccessful.</span>{" "}
            Showing the most recent incident data. {refreshError}
          </p>
          <button
            type="button"
            onClick={() => void loadIncidents(true)}
            className="shrink-0 self-start rounded-lg border border-amber-300 bg-white/70 px-3 py-1.5 text-xs font-semibold text-amber-900 transition hover:bg-white sm:self-auto"
          >
            Try again
          </button>
        </div>
      )}

      <section className="mt-5 grid gap-4 sm:grid-cols-3" aria-label="Incident summary">
        <article
          className={`premium-surface rounded-2xl border bg-white p-5 ${
            activeCount > 0 ? "border-rose-200" : "border-slate-200/80"
          }`}
        >
          <p className="text-xs font-medium uppercase tracking-wide text-slate-500">Active now</p>
          <p
            className={`metric-tabular mt-2 text-2xl font-semibold ${
              activeCount > 0 ? "text-rose-700" : "text-slate-950"
            }`}
          >
            {activeCount.toLocaleString()}
          </p>
        </article>
        <article className="premium-surface rounded-2xl border border-slate-200/80 bg-white p-5">
          <p className="text-xs font-medium uppercase tracking-wide text-slate-500">Resolved in view</p>
          <p className="metric-tabular mt-2 text-2xl font-semibold text-slate-950">
            {resolvedIncidents.length.toLocaleString()}
          </p>
        </article>
        <article className="premium-surface rounded-2xl border border-slate-200/80 bg-white p-5">
          <p className="text-xs font-medium uppercase tracking-wide text-slate-500">Median time to recover</p>
          <p className="metric-tabular mt-2 text-2xl font-semibold text-slate-950">
            {medianRecovery === null ? "No data" : formatDuration(medianRecovery)}
          </p>
        </article>
      </section>

      <IncidentTimeline
        timeline={timeline}
        range={timelineRange}
        onRangeChange={changeTimelineRange}
        // Only dim while switching range; routine refreshes update in place.
        loading={timelineLoading && timeline?.range !== timelineRange}
        error={timelineError}
      />

      <section className="premium-panel mt-5 rounded-3xl p-5 sm:p-6" aria-labelledby="active-incidents-title">
        <div className="mb-5 flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <div className="flex items-center gap-2">
              <IncidentIcon className="h-5 w-5 text-rose-600" />
              <h2 id="active-incidents-title" className="text-lg font-semibold text-slate-950">
                Active incidents
              </h2>
            </div>
            <p className="mt-1 text-sm text-slate-500">
              Services that are down right now. Durations update live.
            </p>
          </div>
          <p className="text-xs text-slate-500">
            Last updated {lastUpdatedAt ? formatDateTime(lastUpdatedAt) : "Not yet"}
          </p>
        </div>
        <IncidentList
          incidents={activeIncidents}
          receivedAt={receivedAt}
          ariaLabel="Active incidents"
          emptyTitle="No active incidents"
          emptyMessage="Every monitored service passed its latest health check."
        />
      </section>

      <section className="premium-panel mt-5 rounded-3xl p-5 sm:p-6" aria-labelledby="resolved-incidents-title">
        <div className="mb-5">
          <div className="flex items-center gap-2">
            <CheckIcon className="h-5 w-5 text-emerald-600" />
            <h2 id="resolved-incidents-title" className="text-lg font-semibold text-slate-950">
              Resolved incidents
            </h2>
          </div>
          <p className="mt-1 text-sm text-slate-500">
            The {RESOLVED_LIMIT} most recent outages, newest first. Resolved on the first successful check after
            the outage.
          </p>
        </div>
        <IncidentList
          incidents={resolvedIncidents}
          receivedAt={receivedAt}
          ariaLabel="Resolved incidents"
          emptyTitle="No resolved incidents yet"
          emptyMessage="Incidents appear here once a service recovers from an outage."
        />
      </section>
    </div>
  );
}
