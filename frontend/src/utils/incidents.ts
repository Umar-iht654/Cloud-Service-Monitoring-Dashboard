import type { Incident } from "../types/api";

/**
 * Returns how long an incident has lasted at `now`.
 *
 * Active incidents grow from the server-calculated `duration_seconds` by the time elapsed since the
 * response was received, so the value stays correct even if the browser clock differs from the server's.
 */
export function liveDurationSeconds(incident: Incident, receivedAt: number, now: number) {
  if (incident.status !== "active") return incident.duration_seconds;

  return incident.duration_seconds + Math.max(0, Math.floor((now - receivedAt) / 1_000));
}

export function incidentServiceName(incident: Incident) {
  return incident.service?.name || `Service #${incident.service_id}`;
}

/** Median duration of resolved incidents, or null when there are none. */
export function medianResolvedDurationSeconds(incidents: Incident[]) {
  const durations = incidents
    .filter((incident) => incident.status === "resolved")
    .map((incident) => incident.duration_seconds)
    .sort((left, right) => left - right);

  if (durations.length === 0) return null;

  const middle = Math.floor(durations.length / 2);
  return durations.length % 2 === 1
    ? durations[middle]
    : Math.round((durations[middle - 1] + durations[middle]) / 2);
}
