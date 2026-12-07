import type {
  IncidentResponse,
  IncidentsResponse,
  IncidentStatusFilter,
  ServiceIncidentsResponse,
} from "../types/api";
import { api } from "./client";

export function getIncidents(status: IncidentStatusFilter = "all", limit = 50) {
  return api.get<IncidentsResponse>("/api/incidents", {
    params: { status, limit },
  });
}

export function getIncident(id: string | number) {
  return api.get<IncidentResponse>(`/api/incidents/${id}`);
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
