export type ServiceStatus = "online" | "slow" | "down" | "unknown";

export interface User {
  id: number;
  name: string;
  email: string;
}

export interface Service {
  id: number;
  user_id: number;
  name: string;
  url: string;
  expected_status_code: number;
  slow_threshold_ms: number;
  check_interval_seconds: number;
  current_status: ServiceStatus;
  created_at: string;
  updated_at: string;
}

export interface ServiceInput {
  name: string;
  url: string;
  expected_status_code: number;
  slow_threshold_ms: number;
  check_interval_seconds: number;
}

export interface HealthCheck {
  id: number;
  service_id: number;
  status: ServiceStatus;
  http_status_code: number | null;
  response_time_ms: number | null;
  error_message: string;
  checked_at: string;
  created_at?: string;
}

export interface Alert {
  id: number;
  user_id: number;
  service_id: number;
  health_check_id?: number | null;
  incident_id?: number | null;
  type: string;
  severity: string;
  title: string;
  message: string;
  created_at: string;
  service?: Service;
}

export type IncidentStatus = "active" | "resolved";

export interface Incident {
  id: number;
  user_id: number;
  service_id: number;
  status: IncidentStatus;
  /** Failure reason from the check that opened the incident. */
  cause: string;
  /** Failure reason from the most recent failed check. */
  last_error: string;
  failed_check_count: number;
  started_at: string;
  resolved_at: string | null;
  start_health_check_id?: number | null;
  resolve_health_check_id?: number | null;
  /** Calculated by the server when the response was produced; active incidents keep growing after that. */
  duration_seconds: number;
  created_at: string;
  updated_at: string;
  service?: Service;
}

export interface DashboardSummary {
  total_services: number;
  online_services: number;
  slow_services: number;
  down_services: number;
  unknown_services: number;
  active_incidents: number;
  total_checks: number;
  successful_checks: number;
  failed_checks: number;
  average_uptime_percentage: number;
  average_response_time_ms: number;
  last_checked_at: string | null;
}

export interface ServiceSummary {
  service_id: number;
  service_name: string;
  current_status: ServiceStatus;
  total_checks: number;
  successful_checks: number;
  failed_checks: number;
  uptime_percentage: number;
  average_response_time_ms: number;
  last_checked_at: string | null;
  last_down_at: string | null;
}

export interface ApiMessage {
  message: string;
}

export interface LoginResponse extends ApiMessage {
  token: string;
  user: User;
}

export interface RegisterResponse extends ApiMessage {
  verificationSessionToken: string;
  verificationSessionExpiresAt: string;
  verificationSessionExpiresInSeconds: number;
}

export interface ResendVerificationResponse extends ApiMessage {
  code?: string;
  retryAfterSeconds?: number;
  expiresAt?: string;
  verificationSessionToken?: string;
  verificationSessionExpiresAt?: string;
  verificationSessionExpiresInSeconds?: number;
}

export type VerificationSessionStatus = "pending" | "verified" | "expired" | "consumed";

export interface VerificationSessionStatusResponse extends Partial<ApiMessage> {
  status: VerificationSessionStatus;
  code?: string;
  expiresAt?: string;
  token?: string;
  user?: User;
}

export interface CurrentUserResponse {
  user: User;
}

export interface ServicesResponse {
  services: Service[];
}

export interface ServiceResponse {
  message?: string;
  service: Service;
}

export interface DashboardResponse {
  summary: DashboardSummary;
}

export interface ServiceSummaryResponse {
  summary: ServiceSummary;
}

export interface HealthChecksResponse {
  service_id: number;
  returned_count: number;
  health_checks: HealthCheck[];
}

export interface AlertsResponse {
  alerts: Alert[];
  returned_count: number;
}

export interface ServiceAlertsResponse extends AlertsResponse {
  service_id: number;
}

export type IncidentStatusFilter = IncidentStatus | "all";

export interface IncidentsResponse {
  incidents: Incident[];
  active_count: number;
  returned_count: number;
}

export interface ServiceIncidentsResponse extends IncidentsResponse {
  service_id: number;
}

export type IncidentTimelineRange = "24h" | "7d";

/**
 * One bar on the incident timeline. It can cover several incidents that are too close together to
 * tell apart on screen; `downtime_seconds` is always the sum of those incidents, never the bar's length.
 */
export interface IncidentTimelineSegment {
  start: string;
  end: string;
  incident_count: number;
  downtime_seconds: number;
  active: boolean;
  /** Present only when the segment covers a single incident. */
  cause?: string;
}

export interface IncidentTimelineServiceRow {
  service_id: number;
  service_name: string;
  has_active: boolean;
  /** Exact totals over every incident in the window. */
  incident_count: number;
  downtime_seconds: number;
  segments: IncidentTimelineSegment[];
}

export interface IncidentTimelineResponse {
  range: IncidentTimelineRange;
  window_start: string;
  window_end: string;
  merge_gap_seconds: number;
  incident_count: number;
  downtime_seconds: number;
  services: IncidentTimelineServiceRow[];
}

export type ReportRange = "7d" | "30d" | "90d";

export interface OverviewServiceReport {
  service_id: number;
  service_name: string;
  total_checks: number;
  successful_checks: number;
  failed_checks: number;
  response_time_sample_count: number;
  average_response_time_ms: number;
  min_response_time_ms: number | null;
  max_response_time_ms: number | null;
  uptime_percentage: number;
}

export interface OverviewDailyReportPoint {
  period_start: string;
  period_end: string;
  total_checks: number;
  successful_checks: number;
  failed_checks: number;
  response_time_sample_count: number;
  average_response_time_ms: number;
  min_response_time_ms: number | null;
  max_response_time_ms: number | null;
  uptime_percentage: number;
}

export interface OverviewReport {
  range: ReportRange;
  period_start: string;
  period_end: string;
  total_checks: number;
  successful_checks: number;
  failed_checks: number;
  response_time_sample_count: number;
  average_response_time_ms: number;
  min_response_time_ms: number | null;
  max_response_time_ms: number | null;
  uptime_percentage: number;
  services: OverviewServiceReport[];
  daily: OverviewDailyReportPoint[];
}

export interface OverviewReportResponse extends OverviewReport {}
