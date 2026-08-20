// Domain type definitions mirroring the Go backend (internal/domain).
// These interfaces describe the JSON shapes returned by /api/v1/*.

/** Common audit metadata embedded in most entities. */
export interface AuditMeta {
  created_by: string;
  created_at: string;
  updated_by: string;
  updated_at: string;
}

export type SeniorityLevel = 1 | 2 | 3;

export type JobFamily =
  | 'agent_engineering'
  | 'model_engineering'
  | 'machine_vision'
  | 'data_analysis';

export type DossierStatus =
  | 'draft'
  | 'pending'
  | 'reviewed'
  | 'assessing'
  | 'review'
  | 'completed'
  | 'rejected'
  | 'cancelled'
  | 'frozen';

/** Evidence computation for a dossier. Monetary fields arrive as
 *  JSON numbers (shopspring/decimal marshals to a raw number). */
export interface EvidenceProfile {
  score: number | string;
  unit: string;
  item_count: number;
  calculated_at: string;
  is_duplicate: boolean;
}

export interface Dossier {
  id: string;
  employer_id: string;
  employer_name: string;
  candidate_no: string;
  candidate_name: string;
  category: JobFamily;
  seniority_level: SeniorityLevel;
  competency_codes: string[];
  campaign_code: string;
  status: DossierStatus;
  evidence: EvidenceProfile;
  base_evidence_weight: number | string;
  notes?: string;
  audit: AuditMeta;
  idempotency_key: string;
  review_round: number;
}

export type ReviewStatus =
  | 'created'
  | 'assigned'
  | 'in_progress'
  | 'completed'
  | 'failed'
  | 'timeout'
  | 'retrying'
  | 'failover'
  | 'cancelled'
  | 'dead_letter';

export interface ReviewTask {
  id: string;
  dossier_id: string;
  candidate_no: string;
  campaign_code: string;
  competency_code: string;
  assessor_id: string;
  assessor_name: string;
  status: ReviewStatus;
  priority: number;
  attempt: number;
  max_attempts: number;
  next_retry_at?: string;
  assigned_at: string;
  completed_at?: string;
  last_upstream_id?: string;
  failover_reason?: string;
  audit: AuditMeta;
}

export type RuleStatus =
  | 'draft'
  | 'trialing'
  | 'pending_review'
  | 'active'
  | 'superseded'
  | 'retired';

export interface Rule {
  id: string;
  competency_code: string;
  name: string;
  description?: string;
  expression: string;
  priority: number;
  status: RuleStatus;
  audit: AuditMeta;
}

export interface TrialEvidence {
  node_id: string;
  node_type: string;
  source: string;
  got_value: string;
  expected?: string;
  passed: boolean;
}

export type TrialStatus =
  | 'created'
  | 'completed'
  | 'failed'
  | 'approved'
  | 'rejected';

export interface RuleTrial {
  id: string;
  rule_id: string;
  expression: string;
  context_json: string;
  matched: boolean;
  evidence: TrialEvidence[];
  error_code?: string;
  error_message?: string;
  status: TrialStatus;
  reviewed_by?: string;
  reviewed_at?: string;
  audit: AuditMeta;
}

export type SummaryStatus =
  | 'pending'
  | 'computed'
  | 'stale'
  | 'frozen'
  | 'final';

export interface Summary {
  id: string;
  candidate_no: string;
  campaign_code: string;
  dossier_id: string;
  overall_passed: boolean;
  competency_count: number;
  passed_count: number;
  failed_count: number;
  status: SummaryStatus;
  computed_at: string;
  version: number;
  frozen_reason?: string;
  audit: AuditMeta;
}

export interface ConsistencyCheck {
  model_id: string;
  detail_count: number;
  summary_count: number;
  consistent: boolean;
  checked_at: string;
  divergence_note?: string;
}

export interface Assessor {
  id: string;
  code: string;
  name: string;
  contact_email: string;
  is_active: boolean;
  priority: number;
  accredited_competencies: string[];
  max_concurrent: number;
  base_url?: string;
  audit: AuditMeta;
}

export type CallbackStatus =
  | 'pending'
  | 'delivering'
  | 'delivered'
  | 'failed'
  | 'dead'
  | 'confirmed';

export interface Callback {
  id: string;
  dossier_id: string;
  employer_id: string;
  webhook_url: string;
  payload: string;
  signature: string;
  status: CallbackStatus;
  attempt: number;
  max_attempts: number;
  next_retry_at?: string;
  last_error?: string;
  delivered_at?: string;
  confirmed_at?: string;
  audit: AuditMeta;
}

export interface AuditEntry {
  id: string;
  entity_type: string;
  entity_id: string;
  action: string;
  actor: string;
  detail?: string;
  occurred_at: string;
}

export interface UpstreamStatus {
  id: string;
  name: string;
  state: string;
  failures: number;
  base_url: string;
  priority: number;
}

export interface UpstreamTrace {
  id: string;
  upstream_id: string;
  review_id: string;
  method: string;
  path: string;
  request_body?: string;
  response_body?: string;
  status_code: number;
  duration: string;
  error?: string;
  occurred_at: string;
}

export interface GatewayStatus {
  upstreams: UpstreamStatus[];
  recent_traces: UpstreamTrace[];
}

export interface BacklogStats {
  review_backlog: number;
  callback_backlog: number;
  dead_letters: number;
}

export type AppealStatus =
  | 'submitted'
  | 'evidence_requested'
  | 'reviewing'
  | 'upheld'
  | 'retest_ordered'
  | 'closed'
  | 'withdrawn';

export interface Appeal {
  id: string;
  dossier_id: string;
  candidate_id: string;
  competency_code: string;
  reason: string;
  evidence_refs: string[];
  status: AppealStatus;
  decision_reason?: string;
  reviewer_id?: string;
  retest_review_id?: string;
  deadline: string;
  version: number;
  created_at: string;
  updated_at: string;
}

/** Competency-list item shape returned by GET /competencies. */
export interface Competency {
  code: string;
  name: string;
  description?: string;
  category: JobFamily;
  is_active: boolean;
  audit: AuditMeta;
}

/** Generic paginated list response: { items, total, page, page_size }. */
export interface PaginatedResponse<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

/** Generic count-wrapped response: { data/count or rules/count ... }. */
export interface CountResponse<T> {
  [key: string]: T[] | number;
}

/** Unified error format returned by the API. */
export interface ErrorResponse {
  error: {
    code: string;
    message: string;
  };
}

/** Create-dossier request body. */
export interface CreateDossierRequest {
  employer_id: string;
  employer_name: string;
  candidate_no: string;
  candidate_name: string;
  category: JobFamily;
  seniority_level: SeniorityLevel;
  competency_codes: string[];
  campaign_code: string;
  notes?: string;
}

/** Response wrapper for a created dossier (duplicate case adds fields). */
export interface CreateDossierResponse {
  dossier: Dossier;
  is_duplicate?: boolean;
  message?: string;
}

/** Review result returned by POST /dossiers/:id/review. */
export interface ReviewResult {
  tasks: ReviewTask[];
  count: number;
}
