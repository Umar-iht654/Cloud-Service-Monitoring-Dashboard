import { useRef, useState } from "react";
import { Link } from "react-router-dom";
import type {
  IncidentTimelineRange,
  IncidentTimelineResponse,
  IncidentTimelineSegment,
} from "../../types/api";
import { formatDateTime, formatDuration } from "../../utils/formatters";
import { servicePath } from "../../utils/serviceRoutes";

const HOUR_MS = 3_600_000;

const ranges: Record<IncidentTimelineRange, { label: string; description: string }> = {
  "24h": { label: "24 hours", description: "last 24 hours" },
  "7d": { label: "7 days", description: "last 7 days" },
};

interface IncidentTimelineProps {
  timeline: IncidentTimelineResponse | null;
  range: IncidentTimelineRange;
  onRangeChange: (range: IncidentTimelineRange) => void;
  /** True while a different range is being fetched; the previous render stays visible. */
  loading?: boolean;
  error?: string;
}

interface PositionedSegment {
  segment: IncidentTimelineSegment;
  leftPct: number;
  widthPct: number;
}

interface Tick {
  pct: number;
  label: string;
}

interface HoveredBar {
  segment: IncidentTimelineSegment;
  rowName: string;
  x: number;
  y: number;
  chartWidth: number;
}

/** Axis ticks aligned to local clock boundaries: every 6 hours for 24h, every midnight for 7 days. */
function buildTicks(range: IncidentTimelineRange, windowStart: number, windowEnd: number): Tick[] {
  const span = windowEnd - windowStart;
  const first = new Date(windowStart);
  const ticks: Tick[] = [];

  if (range === "24h") {
    first.setMinutes(0, 0, 0);
    first.setHours(Math.ceil(first.getHours() / 6) * 6);
    for (let time = first.getTime(); time < windowEnd; time += 6 * HOUR_MS) {
      if (time <= windowStart) continue;
      ticks.push({
        pct: ((time - windowStart) / span) * 100,
        label: new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit" }).format(time),
      });
    }
  } else {
    first.setHours(24, 0, 0, 0);
    for (const day = new Date(first); day.getTime() < windowEnd; day.setDate(day.getDate() + 1)) {
      ticks.push({
        pct: ((day.getTime() - windowStart) / span) * 100,
        label: new Intl.DateTimeFormat("en-GB", { weekday: "short", day: "numeric" }).format(day),
      });
    }
  }

  // Labels too close to either edge would be clipped or collide with "Now".
  return ticks.filter((tick) => tick.pct > 4 && tick.pct < 92);
}

function position(segment: IncidentTimelineSegment, windowStart: number, span: number): PositionedSegment {
  const startMs = new Date(segment.start).getTime();
  const endMs = new Date(segment.end).getTime();
  return {
    segment,
    leftPct: ((startMs - windowStart) / span) * 100,
    widthPct: (Math.max(0, endMs - startMs) / span) * 100,
  };
}

function outagesLabel(count: number) {
  return `${count.toLocaleString()} ${count === 1 ? "outage" : "outages"}`;
}

function segmentLabel(segment: IncidentTimelineSegment, rowName: string) {
  const downtime = formatDuration(segment.downtime_seconds);
  const end = segment.active ? "now" : formatDateTime(segment.end);

  if (segment.incident_count > 1) {
    return `${rowName}: ${outagesLabel(segment.incident_count)}, ${downtime} down in total, between ${formatDateTime(segment.start)} and ${end}.`;
  }

  const when = segment.active
    ? `ongoing since ${formatDateTime(segment.start)}`
    : `from ${formatDateTime(segment.start)} to ${end}`;
  return `${rowName} down for ${downtime}, ${when}.${segment.cause ? ` ${segment.cause}` : ""}`;
}

export function IncidentTimeline({
  timeline,
  range,
  onRangeChange,
  loading = false,
  error,
}: IncidentTimelineProps) {
  const [hovered, setHovered] = useState<HoveredBar | null>(null);
  const chartRef = useRef<HTMLDivElement>(null);

  // Positions use the server's window, so the browser's clock cannot skew the bars.
  const windowStart = timeline ? new Date(timeline.window_start).getTime() : 0;
  const windowEnd = timeline ? new Date(timeline.window_end).getTime() : 0;
  const span = Math.max(1, windowEnd - windowStart);
  const rows = timeline?.services ?? [];
  const ticks = timeline ? buildTicks(timeline.range, windowStart, windowEnd) : [];
  const shownRange = timeline?.range ?? range;

  const showTooltip = (segment: IncidentTimelineSegment, rowName: string, element: HTMLElement) => {
    const chart = chartRef.current;
    if (!chart) return;

    const chartRect = chart.getBoundingClientRect();
    const barRect = element.getBoundingClientRect();
    setHovered({
      segment,
      rowName,
      x: barRect.left + barRect.width / 2 - chartRect.left,
      y: barRect.top - chartRect.top,
      chartWidth: chartRect.width,
    });
  };

  // The tooltip is centred on the bar but kept inside the chart so it is never clipped.
  const tooltipWidth = 256;
  const tooltipLeft = hovered
    ? Math.min(
        Math.max(hovered.x - tooltipWidth / 2, 0),
        Math.max(0, hovered.chartWidth - tooltipWidth),
      )
    : 0;

  return (
    <section className="premium-panel mt-5 rounded-3xl p-5 sm:p-6" aria-labelledby="incident-timeline-title">
      <div className="mb-5 flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h2 id="incident-timeline-title" className="text-lg font-semibold text-slate-950">
            Incident timeline
          </h2>
          <p className="mt-1 text-sm text-slate-500">
            When each service was down over the {ranges[range].description}, and for how long.
          </p>
        </div>
        <div
          role="group"
          aria-label="Timeline range"
          className="inline-flex self-start rounded-xl border border-slate-200 bg-slate-100/70 p-1 sm:self-auto"
        >
          {(Object.keys(ranges) as IncidentTimelineRange[]).map((key) => (
            <button
              key={key}
              type="button"
              aria-pressed={range === key}
              onClick={() => {
                setHovered(null);
                if (key !== range) onRangeChange(key);
              }}
              className={`rounded-lg px-3 py-1.5 text-sm font-semibold transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-cyan-500 ${
                range === key
                  ? "bg-white text-slate-950 shadow-sm"
                  : "text-slate-500 hover:text-slate-800"
              }`}
            >
              Last {ranges[key].label}
            </button>
          ))}
        </div>
      </div>

      {error && (
        <p role="status" className="mb-4 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
          <span className="font-semibold">{timeline ? "Timeline may be out of date." : "Timeline unavailable."}</span>{" "}
          {error}
        </p>
      )}

      {!timeline ? (
        !error && (
          <div role="status" aria-label="Loading incident timeline" className="space-y-2">
            {[0, 1, 2].map((item) => (
              <div key={item} className="skeleton-block h-7 rounded-md" aria-hidden="true" />
            ))}
          </div>
        )
      ) : rows.length === 0 ? (
        <p className="rounded-2xl border border-dashed border-slate-200 bg-slate-50/70 px-6 py-10 text-center text-sm text-slate-500">
          Add a service to see its outage timeline.
        </p>
      ) : (
        <div
          ref={chartRef}
          className={`relative transition-opacity ${loading ? "opacity-50" : ""}`}
          aria-busy={loading}
          onPointerLeave={() => setHovered(null)}
        >
          <ul className="space-y-3 sm:space-y-2" aria-label={`Outages per service over the ${ranges[shownRange].description}`}>
            {rows.map((row) => (
              <li
                key={row.service_id}
                className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1.5 sm:grid-cols-[11rem_minmax(0,1fr)_6.5rem]"
              >
                <Link
                  to={servicePath(row.service_id, row.service_name)}
                  className="truncate text-sm font-semibold text-slate-800 transition hover:text-cyan-800"
                  title={row.service_name}
                >
                  {row.service_name}
                </Link>

                <div className="relative col-span-2 row-start-2 h-7 rounded-md bg-slate-100 sm:col-span-1 sm:row-start-auto">
                  {ticks.map((tick) => (
                    <span
                      key={tick.pct}
                      aria-hidden="true"
                      className="absolute inset-y-0 w-px bg-slate-200"
                      style={{ left: `${tick.pct}%` }}
                    />
                  ))}
                  {row.segments.map((segment) => {
                    const bar = position(segment, windowStart, span);
                    return (
                      <Link
                        key={segment.start}
                        to={servicePath(row.service_id, row.service_name)}
                        aria-label={segmentLabel(segment, row.service_name)}
                        onPointerEnter={(event) => showTooltip(segment, row.service_name, event.currentTarget)}
                        onFocus={(event) => showTooltip(segment, row.service_name, event.currentTarget)}
                        onBlur={() => setHovered(null)}
                        // The hit area spans the full row height and is never narrower than 10px.
                        className="group absolute inset-y-0 flex min-w-[10px] -translate-x-[5px] items-center px-[5px] focus-visible:outline-none"
                        style={{ left: `${bar.leftPct}%`, width: `calc(${bar.widthPct}% + 10px)` }}
                      >
                        <span
                          className={`block h-3.5 w-full min-w-[3px] rounded bg-rose-500 ring-2 ring-slate-100 transition group-hover:bg-rose-600 group-focus-visible:ring-cyan-500 ${
                            segment.active ? "incident-timeline-active" : ""
                          }`}
                        />
                      </Link>
                    );
                  })}
                </div>

                <p
                  className={`text-right text-xs font-medium ${
                    row.downtime_seconds > 0 ? "text-slate-700" : "text-slate-400"
                  }`}
                >
                  {row.downtime_seconds > 0
                    ? `${formatDuration(row.downtime_seconds)} down`
                    : row.incident_count > 0
                      ? "Under 1s down"
                      : "No downtime"}
                </p>
              </li>
            ))}
          </ul>

          <div
            aria-hidden="true"
            className="mt-2 grid grid-cols-1 gap-x-3 sm:grid-cols-[11rem_minmax(0,1fr)_6.5rem]"
          >
            <div className="relative h-5 text-[11px] font-medium text-slate-400 sm:col-start-2">
              {ticks.map((tick) => (
                <span
                  key={tick.pct}
                  className="absolute -translate-x-1/2 whitespace-nowrap"
                  style={{ left: `${tick.pct}%` }}
                >
                  {tick.label}
                </span>
              ))}
              <span className="absolute right-0 font-semibold text-slate-500">Now</span>
            </div>
          </div>

          {hovered && (
            <div
              role="tooltip"
              className="pointer-events-none absolute z-20 rounded-xl border border-slate-200 bg-white p-3 text-left shadow-lg"
              style={{ left: tooltipLeft, top: hovered.y, width: tooltipWidth, transform: "translateY(calc(-100% - 8px))" }}
            >
              <p className="metric-tabular text-sm font-semibold text-slate-950">
                {hovered.segment.incident_count > 1
                  ? `${formatDuration(hovered.segment.downtime_seconds)} down in total`
                  : `Down for ${formatDuration(hovered.segment.downtime_seconds)}`}
                {hovered.segment.active && (
                  <span className="ml-1.5 text-xs font-medium text-rose-600">ongoing</span>
                )}
              </p>
              <p className="mt-0.5 truncate text-xs font-medium text-slate-600">
                {hovered.rowName}
                {hovered.segment.incident_count > 1 && ` · ${outagesLabel(hovered.segment.incident_count)}`}
              </p>
              <p className="mt-2 text-xs text-slate-500">
                {hovered.segment.incident_count > 1 ? "Between " : ""}
                {formatDateTime(hovered.segment.start)} –{" "}
                {hovered.segment.active ? "now" : formatDateTime(hovered.segment.end)}
              </p>
              {hovered.segment.cause && (
                <p className="mt-1 line-clamp-2 break-words text-xs text-slate-500 [overflow-wrap:anywhere]">
                  {hovered.segment.cause}
                </p>
              )}
            </div>
          )}
        </div>
      )}

      <div className="mt-4 flex flex-wrap items-center justify-between gap-x-6 gap-y-2 border-t border-slate-100 pt-4 text-xs text-slate-500">
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2" aria-label="Legend">
          <span className="inline-flex items-center gap-2">
            <span aria-hidden="true" className="h-2.5 w-5 rounded-sm bg-rose-500" />
            Resolved outage
          </span>
          <span className="inline-flex items-center gap-2">
            <span aria-hidden="true" className="incident-timeline-active h-2.5 w-5 rounded-sm bg-rose-500" />
            Ongoing outage
          </span>
        </div>
        {timeline && (
          <p>
            {timeline.incident_count === 0
              ? `No outages in the ${ranges[shownRange].description}.`
              : `${outagesLabel(timeline.incident_count)} in the ${ranges[shownRange].description}. Details are listed below.`}
          </p>
        )}
      </div>
    </section>
  );
}
