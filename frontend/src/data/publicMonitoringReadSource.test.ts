import { describe, expect, it } from "vitest";
import { publicMonitoringReadSource, publicServiceIds } from "./publicMonitoringReadSource";

describe("demo incident timeline", () => {
  it.each(["24h", "7d"] as const)("matches the demo incidents for the last %s", async (range) => {
    const [timeline, { services }, { incidents }] = await Promise.all([
      publicMonitoringReadSource.getIncidentTimeline(range),
      publicMonitoringReadSource.getServices(),
      publicMonitoringReadSource.getIncidents("all", 200),
    ]);

    const windowStart = new Date(timeline.window_start).getTime();
    const windowEnd = new Date(timeline.window_end).getTime();
    const inWindow = incidents.filter((incident) => {
      const resolvedMs = incident.resolved_at ? new Date(incident.resolved_at).getTime() : windowEnd;
      return resolvedMs >= windowStart && new Date(incident.started_at).getTime() <= windowEnd;
    });

    // Every demo service has a row, and the totals cover exactly the incidents in the window.
    expect(timeline.services.map((row) => row.service_id).sort()).toEqual(
      services.map((service) => service.id).sort(),
    );
    expect(timeline.incident_count).toBe(inWindow.length);
    expect(timeline.incident_count).toBeGreaterThan(0);

    for (const row of timeline.services) {
      const rowIncidents = inWindow.filter((incident) => incident.service_id === row.service_id);
      expect(row.incident_count).toBe(rowIncidents.length);
      expect(row.segments.reduce((total, segment) => total + segment.incident_count, 0)).toBe(
        row.incident_count,
      );
      expect(row.segments.reduce((total, segment) => total + segment.downtime_seconds, 0)).toBe(
        row.downtime_seconds,
      );
    }
  });

  it("shows the demo's ongoing outage first and a healthy service with no downtime", async () => {
    const timeline = await publicMonitoringReadSource.getIncidentTimeline("24h");

    expect(timeline.services[0]).toMatchObject({
      service_id: publicServiceIds.webhookDeliveryApi,
      has_active: true,
    });
    expect(timeline.services[0].segments.at(-1)?.active).toBe(true);

    const documentation = timeline.services.find(
      (row) => row.service_id === publicServiceIds.documentationSite,
    );
    expect(documentation).toMatchObject({ incident_count: 0, downtime_seconds: 0, segments: [] });
  });
});
