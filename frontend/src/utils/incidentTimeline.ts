import type {
  Incident,
  IncidentTimelineRange,
  IncidentTimelineResponse,
  IncidentTimelineSegment,
  IncidentTimelineServiceRow,
  Service,
} from "../types/api";

// These mirror backend/internal/handlers/incident_timeline.go so demo and real data behave the same.
const HOUR_MS = 3_600_000;

export const timelineSpanMs: Record<IncidentTimelineRange, number> = {
  "24h": 24 * HOUR_MS,
  "7d": 7 * 24 * HOUR_MS,
};

/** Incidents closer together than span / TIMELINE_RESOLUTION are drawn as one bar. */
export const TIMELINE_RESOLUTION = 720;

interface SegmentAccumulator {
  startMs: number;
  endMs: number;
  incidentCount: number;
  downtimeSeconds: number;
  active: boolean;
  cause?: string;
}

interface RowAccumulator {
  serviceId: number;
  name: string;
  hasActive: boolean;
  incidentCount: number;
  downtimeSeconds: number;
  segments: SegmentAccumulator[];
}

const toSeconds = (ms: number) => Math.floor(ms / 1_000);

/**
 * Builds the incident timeline from raw incidents, the same way the API does.
 *
 * Totals and counts come from each incident; merging nearby incidents into one bar only affects
 * drawing, so it never changes a number.
 */
export function buildIncidentTimeline(
  services: Service[],
  incidents: Incident[],
  range: IncidentTimelineRange,
  nowMs: number,
): IncidentTimelineResponse {
  const spanMs = timelineSpanMs[range];
  const windowStart = nowMs - spanMs;
  const mergeGapMs = spanMs / TIMELINE_RESOLUTION;
  const rows = new Map<number, RowAccumulator>();

  const rowFor = (serviceId: number, name: string) => {
    let row = rows.get(serviceId);
    if (!row) {
      row = { serviceId, name, hasActive: false, incidentCount: 0, downtimeSeconds: 0, segments: [] };
      rows.set(serviceId, row);
    }
    return row;
  };

  // Every service gets a row, so services without downtime are shown as healthy.
  for (const service of services) rowFor(service.id, service.name);

  const ordered = [...incidents].sort(
    (left, right) =>
      left.service_id - right.service_id ||
      new Date(left.started_at).getTime() - new Date(right.started_at).getTime() ||
      left.id - right.id,
  );

  for (const incident of ordered) {
    const startedMs = new Date(incident.started_at).getTime();
    const endedMs = incident.resolved_at ? new Date(incident.resolved_at).getTime() : nowMs;

    // Clip to the window and skip anything entirely outside it.
    const startMs = Math.max(startedMs, windowStart);
    const endMs = Math.min(endedMs, nowMs);
    if (startedMs > nowMs || endMs < startMs) continue;

    const active = incident.status === "active";
    // Each incident is counted in whole seconds, like the API, so bars, rows and totals always add up exactly.
    const downtimeSeconds = toSeconds(endMs - startMs);
    const row = rowFor(incident.service_id, incident.service?.name ?? `Service #${incident.service_id}`);

    row.incidentCount += 1;
    row.downtimeSeconds += downtimeSeconds;
    row.hasActive ||= active;

    const last = row.segments.at(-1);
    if (last && startMs - last.endMs <= mergeGapMs) {
      last.endMs = Math.max(last.endMs, endMs);
      last.incidentCount += 1;
      last.downtimeSeconds += downtimeSeconds;
      last.active ||= active;
      last.cause = undefined;
      continue;
    }

    row.segments.push({ startMs, endMs, incidentCount: 1, downtimeSeconds, active, cause: incident.cause });
  }

  const serviceRows: IncidentTimelineServiceRow[] = [...rows.values()]
    .map((row) => ({
      service_id: row.serviceId,
      service_name: row.name,
      has_active: row.hasActive,
      incident_count: row.incidentCount,
      downtime_seconds: row.downtimeSeconds,
      segments: row.segments.map(
        (segment): IncidentTimelineSegment => ({
          start: new Date(segment.startMs).toISOString(),
          end: new Date(segment.endMs).toISOString(),
          incident_count: segment.incidentCount,
          downtime_seconds: segment.downtimeSeconds,
          active: segment.active,
          ...(segment.cause !== undefined ? { cause: segment.cause } : {}),
        }),
      ),
    }))
    // Services that are down right now come first; the rest stay in a stable alphabetical order.
    .sort(
      (left, right) =>
        Number(right.has_active) - Number(left.has_active) ||
        left.service_name.localeCompare(right.service_name),
    );

  return {
    range,
    window_start: new Date(windowStart).toISOString(),
    window_end: new Date(nowMs).toISOString(),
    merge_gap_seconds: toSeconds(mergeGapMs),
    incident_count: serviceRows.reduce((total, row) => total + row.incident_count, 0),
    downtime_seconds: serviceRows.reduce((total, row) => total + row.downtime_seconds, 0),
    services: serviceRows,
  };
}
