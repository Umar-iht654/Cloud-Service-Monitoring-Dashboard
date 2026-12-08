import { describe, expect, it } from "vitest";
import type { Incident, IncidentTimelineServiceRow, Service } from "../types/api";
import { buildIncidentTimeline } from "./incidentTimeline";

const NOW = Date.UTC(2026, 11, 8, 12, 0, 0);
const SECOND = 1_000;
const MINUTE = 60 * SECOND;
const HOUR = 60 * MINUTE;

function service(id: number, name: string): Service {
  return {
    id,
    user_id: 1,
    name,
    url: `https://${id}.example`,
    expected_status_code: 200,
    slow_threshold_ms: 500,
    check_interval_seconds: 60,
    current_status: "online",
    created_at: new Date(NOW - 30 * 24 * HOUR).toISOString(),
    updated_at: new Date(NOW).toISOString(),
  };
}

let nextId = 1;
function incident(serviceId: number, startMs: number, durationMs: number | null, cause = "timeout"): Incident {
  const active = durationMs === null;
  return {
    id: nextId++,
    user_id: 1,
    service_id: serviceId,
    status: active ? "active" : "resolved",
    cause,
    last_error: cause,
    failed_check_count: 1,
    started_at: new Date(startMs).toISOString(),
    resolved_at: active ? null : new Date(startMs + durationMs).toISOString(),
    duration_seconds: 0,
    created_at: new Date(startMs).toISOString(),
    updated_at: new Date(startMs).toISOString(),
  };
}

function rowFor(rows: IncidentTimelineServiceRow[], serviceId: number) {
  const row = rows.find((candidate) => candidate.service_id === serviceId);
  if (!row) throw new Error(`Missing row for service ${serviceId}`);
  return row;
}

/** Merging bars must never change a number: segments always add up to the row totals. */
function expectSegmentsToMatchTotals(row: IncidentTimelineServiceRow) {
  const incidents = row.segments.reduce((total, segment) => total + segment.incident_count, 0);
  const downtime = row.segments.reduce((total, segment) => total + segment.downtime_seconds, 0);
  expect(incidents).toBe(row.incident_count);
  expect(downtime).toBe(row.downtime_seconds);
}

describe("buildIncidentTimeline", () => {
  it("stays exact with more than 200 incidents and keeps older outages", () => {
    const flapping = service(1, "Flapping API");
    const quiet = service(2, "Quiet API");
    const healthy = service(3, "Healthy API");

    // 300 recent 30-second outages, 90 seconds apart, plus one older outage for another service.
    // A "200 most recent incidents" approach would have lost the older outage entirely.
    const incidents = Array.from({ length: 300 }, (_, index) =>
      incident(flapping.id, NOW - (index + 1) * 90 * SECOND, 30 * SECOND),
    );
    incidents.push(incident(quiet.id, NOW - 23 * HOUR, 10 * MINUTE, "502"));

    const timeline = buildIncidentTimeline([flapping, quiet, healthy], incidents, "24h", NOW);

    expect(timeline.services).toHaveLength(3);
    expect(timeline.merge_gap_seconds).toBe(120);

    const flappingRow = rowFor(timeline.services, flapping.id);
    expect(flappingRow.incident_count).toBe(300);
    expect(flappingRow.downtime_seconds).toBe(300 * 30);
    // Bars are merged for drawing because the 60s gaps are below the 2-minute merge gap...
    expect(flappingRow.segments.length).toBeLessThan(300);
    expect(flappingRow.segments[0].cause).toBeUndefined();
    // ...but no number changes.
    expectSegmentsToMatchTotals(flappingRow);

    const quietRow = rowFor(timeline.services, quiet.id);
    expect(quietRow).toMatchObject({ incident_count: 1, downtime_seconds: 600 });
    expect(quietRow.segments).toHaveLength(1);
    expect(quietRow.segments[0].cause).toBe("502");

    expect(rowFor(timeline.services, healthy.id)).toMatchObject({
      incident_count: 0,
      downtime_seconds: 0,
      segments: [],
    });

    expect(timeline.incident_count).toBe(301);
    expect(timeline.downtime_seconds).toBe(300 * 30 + 600);
  });

  it("keeps visibly separate outages as separate bars over 7 days", () => {
    const unstable = service(1, "Unstable API");
    const incidents = Array.from({ length: 250 }, (_, index) =>
      incident(unstable.id, NOW - (index + 1) * 30 * MINUTE, 2 * MINUTE),
    );

    const week = rowFor(buildIncidentTimeline([unstable], incidents, "7d", NOW).services, unstable.id);
    expect(week).toMatchObject({ incident_count: 250, downtime_seconds: 250 * 120 });
    expect(week.segments).toHaveLength(250);
    expectSegmentsToMatchTotals(week);

    const day = rowFor(buildIncidentTimeline([unstable], incidents, "24h", NOW).services, unstable.id);
    expect(day).toMatchObject({ incident_count: 48, downtime_seconds: 48 * 120 });
    expectSegmentsToMatchTotals(day);
  });

  it("clips incidents to the window and runs ongoing ones until now", () => {
    const api = service(1, "Own API");
    const timeline = buildIncidentTimeline(
      [api],
      [
        incident(api.id, NOW - 25 * HOUR, 2 * HOUR, "old"),
        incident(api.id, NOW - 30 * HOUR, HOUR, "too old"),
        incident(api.id, NOW - 5 * MINUTE, null, "ongoing"),
      ],
      "24h",
      NOW,
    );

    const row = rowFor(timeline.services, api.id);
    expect(row.has_active).toBe(true);
    expect(row.incident_count).toBe(2);
    expect(row.downtime_seconds).toBe((HOUR + 5 * MINUTE) / SECOND);
    expect(row.segments[0].start).toBe(timeline.window_start);
    expect(row.segments.at(-1)).toMatchObject({
      active: true,
      end: new Date(NOW).toISOString(),
      cause: "ongoing",
    });
    expectSegmentsToMatchTotals(row);
  });

  it("keeps bars and totals in agreement for fractional-second outages", () => {
    const api = service(1, "Real Timings API");
    // Two 1.6s outages hours apart: separate bars. Rounding bars and rows separately would disagree.
    const timeline = buildIncidentTimeline(
      [api],
      [incident(api.id, NOW - 5 * HOUR, 1_600), incident(api.id, NOW - 2 * HOUR, 1_600)],
      "24h",
      NOW,
    );

    const row = rowFor(timeline.services, api.id);
    expect(row.segments).toHaveLength(2);
    expectSegmentsToMatchTotals(row);
    expect(row.downtime_seconds).toBe(2);
    expect(timeline.downtime_seconds).toBe(2);
  });

  it("lists services that are down first, then alphabetically", () => {
    const timeline = buildIncidentTimeline(
      [service(1, "Charlie"), service(2, "Alpha"), service(3, "Bravo")],
      [incident(1, NOW - MINUTE, null)],
      "24h",
      NOW,
    );

    expect(timeline.services.map((row) => row.service_name)).toEqual(["Charlie", "Alpha", "Bravo"]);
  });
});
