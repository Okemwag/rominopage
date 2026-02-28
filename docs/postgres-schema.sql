-- Romino Postgres schema
-- This is the production-ready relational shape for replacing the current file adapter.

create table if not exists accounts (
    id text primary key,
    name text not null,
    email text not null unique,
    role text not null,
    password_hash text not null,
    created_at timestamptz not null default now()
);

create table if not exists sessions (
    token_hash text primary key,
    user_id text not null references accounts(id) on delete cascade,
    created_at timestamptz not null default now(),
    expires_at timestamptz not null
);

create table if not exists workspace_settings (
    id boolean primary key default true,
    first_name text not null,
    last_name text not null,
    email text not null,
    company text not null,
    workspace_name text not null,
    timezone text not null,
    autonomous_resolution boolean not null,
    predictive_analysis boolean not null,
    realtime_monitoring boolean not null,
    sensitivity integer not null,
    issue_predictions boolean not null,
    resolution_updates boolean not null,
    satisfaction_alerts boolean not null,
    weekly_reports boolean not null,
    updated_at timestamptz not null default now(),
    constraint workspace_settings_singleton check (id = true)
);

create table if not exists team_members (
    email text primary key,
    created_at timestamptz not null default now()
);

create table if not exists workspace_users (
    id text primary key,
    name text not null,
    email text not null unique,
    status text not null,
    satisfaction integer not null,
    issues integer not null,
    last_seen text not null,
    segment text not null,
    monthly_revenue integer not null,
    lifecycle_stage text not null
);

create table if not exists signals (
    id text primary key,
    user_id text not null references workspace_users(id) on delete cascade,
    type text not null,
    location text not null,
    severity text not null,
    status text not null,
    relative_time text not null,
    confidence integer not null,
    impact integer not null,
    recommendation text not null,
    customer_pain text not null,
    next_best_action text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create table if not exists activities (
    id text primary key,
    type text not null,
    message text not null,
    actor text not null,
    relative_time text not null,
    created_at timestamptz not null default now()
);

create table if not exists notifications (
    id text primary key,
    title text not null,
    body text not null,
    severity text not null,
    is_read boolean not null default false,
    created_at timestamptz not null default now()
);

create table if not exists integrations (
    id text primary key,
    name text not null,
    provider text not null,
    category text not null,
    auth_mode text not null,
    configured boolean not null default false,
    configured_at timestamptz,
    status text not null,
    last_sync text not null,
    description text not null,
    webhook_enabled boolean not null default false
);

create table if not exists playbooks (
    id text primary key,
    name text not null,
    trigger text not null,
    enabled boolean not null default true,
    risk_level text not null,
    approval_policy text not null,
    success_metric text not null,
    last_run text not null
);

create table if not exists playbook_steps (
    id text primary key,
    playbook_id text not null references playbooks(id) on delete cascade,
    type text not null,
    target text not null,
    config text not null
);

create table if not exists connectors (
    id text primary key,
    name text not null,
    provider text not null,
    auth_mode text not null,
    configured boolean not null default false,
    configured_at timestamptz,
    status text not null,
    description text not null,
    last_executed text not null
);

create table if not exists approval_requests (
    id text primary key,
    playbook_id text not null,
    playbook_name text not null,
    status text not null,
    requested_by text not null,
    assigned_to text not null,
    escalation_target text not null,
    requested_at timestamptz not null,
    due_at timestamptz not null,
    escalates_at timestamptz not null,
    escalated boolean not null default false,
    reviewed_by text,
    reviewed_at timestamptz,
    decision_note text not null
);

create table if not exists provider_configs (
    id text primary key,
    target_type text not null,
    target_id text not null,
    auth_mode text not null,
    config jsonb not null,
    configured_at timestamptz not null,
    updated_at timestamptz not null
);

create table if not exists daily_metrics (
    name text primary key,
    predicted integer not null,
    resolutions integer not null,
    autonomous_actions integer not null,
    satisfaction_rate numeric(5,2) not null
);

create table if not exists agent_insight (
    id boolean primary key default true,
    headline text not null,
    summary text not null,
    business_impact text not null,
    updated_at timestamptz not null default now(),
    constraint agent_insight_singleton check (id = true)
);

create table if not exists behavior_events (
    id bigserial primary key,
    user_id text not null references workspace_users(id) on delete cascade,
    location text not null,
    event_type text not null,
    intensity integer not null,
    metadata jsonb,
    created_at timestamptz not null default now()
);

create table if not exists audit_logs (
    id text primary key,
    actor text not null,
    action text not null,
    target text not null,
    detail text not null,
    created_at timestamptz not null default now()
);

create table if not exists idempotency_keys (
    key text not null,
    scope text not null,
    response jsonb not null,
    created_at timestamptz not null default now(),
    primary key (scope, key)
);
