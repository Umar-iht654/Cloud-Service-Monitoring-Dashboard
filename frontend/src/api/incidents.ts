import type {
  IncidentsResponse,
  IncidentTimelineRange,
  IncidentTimelineResponse,
  IncidentStatusFilter,
  ServiceIncidentsResponse,
} from "../types/api";
import { api } from "./client";

export function getIncidents(status: IncidentStatusFilter = "all", limit = 50) {
  return api.get<IncidentsResponse>("/api/incidents", {
    params: { status, limit },
  });
}

export function getIncidentTimeline(range: IncidentTimelineRange) {
  return api.get<IncidentTimelineResponse>("/api/incidents/timeline", {
    params: { range },
  });
}

export function getServiceIncidents(
  id: string | number,
  status: IncidentStatusFilter = "all",
  limit = 10,
) {
  return api.get<ServiceIncidentsResponse>(`/api/services/${id}/incidents`, {
    params: { status, limit },
  });
}
