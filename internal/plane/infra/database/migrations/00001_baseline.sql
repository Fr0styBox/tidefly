-- +goose Up
-- The schema as AutoMigrate left it. Every statement fits a new database and one
-- of an earlier build alike.

-- Earlier builds stored registration tokens as they were handed out.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema() AND table_name = 'worker_registration_tokens'
                 AND column_name = 'token') THEN
        ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS token_hash varchar(64);
        UPDATE worker_registration_tokens SET token_hash = encode(sha256(convert_to(token, 'UTF8')), 'hex');
        ALTER TABLE worker_registration_tokens ALTER COLUMN token_hash SET NOT NULL;
        ALTER TABLE worker_registration_tokens DROP COLUMN token;
    END IF;
END
$$;
-- +goose StatementEnd

DROP TABLE IF EXISTS container_meta;

CREATE TABLE IF NOT EXISTS app_logs (
    id bigserial NOT NULL,
    level character varying(10),
    message text,
    component character varying(100),
    error text,
    container_id character varying(64),
    created_at timestamp with time zone,
    CONSTRAINT app_logs_pkey PRIMARY KEY (id)
);
ALTER TABLE app_logs ADD COLUMN IF NOT EXISTS level character varying(10);
ALTER TABLE app_logs ADD COLUMN IF NOT EXISTS message text;
ALTER TABLE app_logs ADD COLUMN IF NOT EXISTS component character varying(100);
ALTER TABLE app_logs ADD COLUMN IF NOT EXISTS error text;
ALTER TABLE app_logs ADD COLUMN IF NOT EXISTS container_id character varying(64);
ALTER TABLE app_logs ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS audit_logs (
    id bigserial NOT NULL,
    action character varying(100),
    user_id character varying(36),
    user_email character varying(255),
    ip_address character varying(45),
    user_agent character varying(500),
    resource_id character varying(255),
    details text,
    success boolean,
    created_at timestamp with time zone,
    CONSTRAINT audit_logs_pkey PRIMARY KEY (id)
);
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS action character varying(100);
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS user_id character varying(36);
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS user_email character varying(255);
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS ip_address character varying(45);
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS user_agent character varying(500);
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS resource_id character varying(255);
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS details text;
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS success boolean;
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS backup_configs (
    id bigserial NOT NULL,
    endpoint text NOT NULL,
    bucket text NOT NULL,
    region text DEFAULT 'us-east-1'::text,
    access_key text NOT NULL,
    secret_key text NOT NULL,
    use_ssl boolean DEFAULT true,
    path_style boolean DEFAULT false,
    prefix text DEFAULT 'backups'::text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT backup_configs_pkey PRIMARY KEY (id)
);
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS endpoint text NOT NULL;
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS bucket text NOT NULL;
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS region text DEFAULT 'us-east-1'::text;
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS access_key text NOT NULL;
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS secret_key text NOT NULL;
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS use_ssl boolean DEFAULT true;
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS path_style boolean DEFAULT false;
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS prefix text DEFAULT 'backups'::text;
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE backup_configs ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS backup_records (
    id bigserial NOT NULL,
    project_id text,
    service_id text,
    type text NOT NULL,
    s3_key text NOT NULL,
    size_bytes bigint,
    status text NOT NULL,
    error text,
    created_at timestamp with time zone,
    CONSTRAINT backup_records_pkey PRIMARY KEY (id)
);
ALTER TABLE backup_records ADD COLUMN IF NOT EXISTS project_id text;
ALTER TABLE backup_records ADD COLUMN IF NOT EXISTS service_id text;
ALTER TABLE backup_records ADD COLUMN IF NOT EXISTS type text NOT NULL;
ALTER TABLE backup_records ADD COLUMN IF NOT EXISTS s3_key text NOT NULL;
ALTER TABLE backup_records ADD COLUMN IF NOT EXISTS size_bytes bigint;
ALTER TABLE backup_records ADD COLUMN IF NOT EXISTS status text NOT NULL;
ALTER TABLE backup_records ADD COLUMN IF NOT EXISTS error text;
ALTER TABLE backup_records ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS certificate_authorities (
    id bigserial NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    cert_pem text NOT NULL,
    key_pem text NOT NULL,
    subject character varying(255) NOT NULL,
    not_before timestamp with time zone NOT NULL,
    not_after timestamp with time zone NOT NULL,
    serial character varying(64) NOT NULL,
    CONSTRAINT certificate_authorities_pkey PRIMARY KEY (id)
);
ALTER TABLE certificate_authorities ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE certificate_authorities ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;
ALTER TABLE certificate_authorities ADD COLUMN IF NOT EXISTS deleted_at timestamp with time zone;
ALTER TABLE certificate_authorities ADD COLUMN IF NOT EXISTS cert_pem text NOT NULL;
ALTER TABLE certificate_authorities ADD COLUMN IF NOT EXISTS key_pem text NOT NULL;
ALTER TABLE certificate_authorities ADD COLUMN IF NOT EXISTS subject character varying(255) NOT NULL;
ALTER TABLE certificate_authorities ADD COLUMN IF NOT EXISTS not_before timestamp with time zone NOT NULL;
ALTER TABLE certificate_authorities ADD COLUMN IF NOT EXISTS not_after timestamp with time zone NOT NULL;
ALTER TABLE certificate_authorities ADD COLUMN IF NOT EXISTS serial character varying(64) NOT NULL;

CREATE TABLE IF NOT EXISTS domain_owners (
    domain text NOT NULL,
    service_id uuid NOT NULL,
    CONSTRAINT domain_owners_pkey PRIMARY KEY (domain)
);
ALTER TABLE domain_owners ADD COLUMN IF NOT EXISTS service_id uuid NOT NULL;

CREATE TABLE IF NOT EXISTS git_integration_shares (
    integration_id uuid NOT NULL,
    project_id uuid NOT NULL,
    created_at timestamp with time zone
);
ALTER TABLE git_integration_shares ADD COLUMN IF NOT EXISTS integration_id uuid NOT NULL;
ALTER TABLE git_integration_shares ADD COLUMN IF NOT EXISTS project_id uuid NOT NULL;
ALTER TABLE git_integration_shares ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS git_integrations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    name character varying(255) NOT NULL,
    provider character varying(64) NOT NULL,
    base_url character varying(512),
    auth_type character varying(32) NOT NULL,
    secret_encrypted text NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT git_integrations_pkey PRIMARY KEY (id)
);
ALTER TABLE git_integrations ADD COLUMN IF NOT EXISTS user_id uuid NOT NULL;
ALTER TABLE git_integrations ADD COLUMN IF NOT EXISTS name character varying(255) NOT NULL;
ALTER TABLE git_integrations ADD COLUMN IF NOT EXISTS provider character varying(64) NOT NULL;
ALTER TABLE git_integrations ADD COLUMN IF NOT EXISTS base_url character varying(512);
ALTER TABLE git_integrations ADD COLUMN IF NOT EXISTS auth_type character varying(32) NOT NULL;
ALTER TABLE git_integrations ADD COLUMN IF NOT EXISTS secret_encrypted text NOT NULL;
ALTER TABLE git_integrations ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE git_integrations ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS issued_certificates (
    id bigserial NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    owner_type character varying(32) NOT NULL,
    owner_id character varying(64) NOT NULL,
    cert_pem text NOT NULL,
    key_pem text NOT NULL,
    subject character varying(255) NOT NULL,
    not_before timestamp with time zone NOT NULL,
    not_after timestamp with time zone NOT NULL,
    serial character varying(64) NOT NULL,
    revoked boolean DEFAULT false NOT NULL,
    revoked_at timestamp with time zone,
    revoked_by character varying(64),
    renewed_from_id bigint,
    renewed_to_id bigint,
    CONSTRAINT issued_certificates_pkey PRIMARY KEY (id)
);
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS deleted_at timestamp with time zone;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS owner_type character varying(32) NOT NULL;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS owner_id character varying(64) NOT NULL;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS cert_pem text NOT NULL;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS key_pem text NOT NULL;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS subject character varying(255) NOT NULL;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS not_before timestamp with time zone NOT NULL;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS not_after timestamp with time zone NOT NULL;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS serial character varying(64) NOT NULL;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS revoked boolean DEFAULT false NOT NULL;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS revoked_at timestamp with time zone;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS revoked_by character varying(64);
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS renewed_from_id bigint;
ALTER TABLE issued_certificates ADD COLUMN IF NOT EXISTS renewed_to_id bigint;

CREATE TABLE IF NOT EXISTS notifications (
    id character varying(26) NOT NULL,
    container_id text NOT NULL,
    container_name text NOT NULL,
    severity character varying(10) NOT NULL,
    message text NOT NULL,
    fingerprint text NOT NULL,
    occurrence_count bigint DEFAULT 1,
    acknowledged_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT notifications_pkey PRIMARY KEY (id)
);
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS container_id text NOT NULL;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS container_name text NOT NULL;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS severity character varying(10) NOT NULL;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS message text NOT NULL;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS fingerprint text NOT NULL;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS occurrence_count bigint DEFAULT 1;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS acknowledged_at timestamp with time zone;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS project_members (
    id character varying(36) NOT NULL,
    user_id character varying(36) NOT NULL,
    project_id character varying(36) NOT NULL,
    role character varying(50) DEFAULT 'member'::character varying,
    created_at timestamp with time zone,
    CONSTRAINT project_members_pkey PRIMARY KEY (id)
);
ALTER TABLE project_members ADD COLUMN IF NOT EXISTS user_id character varying(36) NOT NULL;
ALTER TABLE project_members ADD COLUMN IF NOT EXISTS project_id character varying(36) NOT NULL;
ALTER TABLE project_members ADD COLUMN IF NOT EXISTS role character varying(50) DEFAULT 'member'::character varying;
ALTER TABLE project_members ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS projects (
    id character varying(36) NOT NULL,
    name character varying(255) NOT NULL,
    description character varying(1000),
    color character varying(7) DEFAULT '#6366f1'::character varying,
    network_name character varying(255),
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT projects_pkey PRIMARY KEY (id)
);
ALTER TABLE projects ADD COLUMN IF NOT EXISTS name character varying(255) NOT NULL;
ALTER TABLE projects ADD COLUMN IF NOT EXISTS description character varying(1000);
ALTER TABLE projects ADD COLUMN IF NOT EXISTS color character varying(7) DEFAULT '#6366f1'::character varying;
ALTER TABLE projects ADD COLUMN IF NOT EXISTS network_name character varying(255);
ALTER TABLE projects ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE projects ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS refresh_tokens (
    token text NOT NULL,
    user_id text NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT refresh_tokens_pkey PRIMARY KEY (token)
);
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS user_id text NOT NULL;
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS expires_at timestamp with time zone NOT NULL;

CREATE TABLE IF NOT EXISTS service_credentials (
    id uuid NOT NULL,
    service_id uuid NOT NULL,
    key text NOT NULL,
    label text NOT NULL,
    hash text NOT NULL,
    plaintext_shown_at timestamp with time zone,
    created_at timestamp with time zone,
    CONSTRAINT service_credentials_pkey PRIMARY KEY (id)
);
ALTER TABLE service_credentials ADD COLUMN IF NOT EXISTS service_id uuid NOT NULL;
ALTER TABLE service_credentials ADD COLUMN IF NOT EXISTS key text NOT NULL;
ALTER TABLE service_credentials ADD COLUMN IF NOT EXISTS label text NOT NULL;
ALTER TABLE service_credentials ADD COLUMN IF NOT EXISTS hash text NOT NULL;
ALTER TABLE service_credentials ADD COLUMN IF NOT EXISTS plaintext_shown_at timestamp with time zone;
ALTER TABLE service_credentials ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS services (
    id uuid NOT NULL,
    name text NOT NULL,
    template_slug text DEFAULT ''::text NOT NULL,
    version text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'deploying'::text NOT NULL,
    project_id text DEFAULT ''::text NOT NULL,
    worker_id character varying(64) DEFAULT ''::character varying,
    worker_ports text,
    manifest_service boolean DEFAULT false NOT NULL,
    manifest_json text DEFAULT ''::text,
    git_integration_id character varying(64) DEFAULT ''::character varying,
    public_url text DEFAULT ''::text,
    last_error text DEFAULT ''::text,
    active_slot text DEFAULT ''::text,
    deployed_digest character varying(128) DEFAULT ''::character varying,
    remote_digest character varying(128) DEFAULT ''::character varying,
    update_available boolean DEFAULT false NOT NULL,
    update_source character varying(32) DEFAULT ''::character varying,
    update_checked_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT services_pkey PRIMARY KEY (id)
);
ALTER TABLE services ADD COLUMN IF NOT EXISTS name text NOT NULL;
ALTER TABLE services ADD COLUMN IF NOT EXISTS template_slug text DEFAULT ''::text NOT NULL;
ALTER TABLE services ADD COLUMN IF NOT EXISTS version text DEFAULT ''::text NOT NULL;
ALTER TABLE services ADD COLUMN IF NOT EXISTS status text DEFAULT 'deploying'::text NOT NULL;
ALTER TABLE services ADD COLUMN IF NOT EXISTS project_id text DEFAULT ''::text NOT NULL;
ALTER TABLE services ADD COLUMN IF NOT EXISTS worker_id character varying(64) DEFAULT ''::character varying;
ALTER TABLE services ADD COLUMN IF NOT EXISTS worker_ports text;
ALTER TABLE services ADD COLUMN IF NOT EXISTS manifest_service boolean DEFAULT false NOT NULL;
ALTER TABLE services ADD COLUMN IF NOT EXISTS manifest_json text DEFAULT ''::text;
ALTER TABLE services ADD COLUMN IF NOT EXISTS git_integration_id character varying(64) DEFAULT ''::character varying;
ALTER TABLE services ADD COLUMN IF NOT EXISTS public_url text DEFAULT ''::text;
ALTER TABLE services ADD COLUMN IF NOT EXISTS last_error text DEFAULT ''::text;
ALTER TABLE services ADD COLUMN IF NOT EXISTS active_slot text DEFAULT ''::text;
ALTER TABLE services ADD COLUMN IF NOT EXISTS deployed_digest character varying(128) DEFAULT ''::character varying;
ALTER TABLE services ADD COLUMN IF NOT EXISTS remote_digest character varying(128) DEFAULT ''::character varying;
ALTER TABLE services ADD COLUMN IF NOT EXISTS update_available boolean DEFAULT false NOT NULL;
ALTER TABLE services ADD COLUMN IF NOT EXISTS update_source character varying(32) DEFAULT ''::character varying;
ALTER TABLE services ADD COLUMN IF NOT EXISTS update_checked_at timestamp with time zone;
ALTER TABLE services ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE services ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS stacks (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name character varying(255) NOT NULL,
    source character varying(64) NOT NULL,
    raw_content text,
    project_id uuid,
    created_at timestamp with time zone,
    CONSTRAINT stacks_pkey PRIMARY KEY (id)
);
ALTER TABLE stacks ADD COLUMN IF NOT EXISTS name character varying(255) NOT NULL;
ALTER TABLE stacks ADD COLUMN IF NOT EXISTS source character varying(64) NOT NULL;
ALTER TABLE stacks ADD COLUMN IF NOT EXISTS raw_content text;
ALTER TABLE stacks ADD COLUMN IF NOT EXISTS project_id uuid;
ALTER TABLE stacks ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS system_settings (
    id bigserial NOT NULL,
    instance_name character varying(255) DEFAULT 'Tidefly'::character varying,
    instance_url character varying(500),
    registration_mode character varying(50) DEFAULT 'open'::character varying,
    smtp_host character varying(255),
    smtp_port bigint DEFAULT 587,
    smtp_username character varying(255),
    smtp_password character varying(255),
    smtp_from character varying(255),
    smtp_tls_enabled boolean DEFAULT true,
    slack_webhook_url character varying(500),
    discord_webhook_url character varying(500),
    notify_on_deploy boolean DEFAULT true,
    notify_on_container_down boolean DEFAULT true,
    notify_on_webhook_fail boolean DEFAULT true,
    traefik_base_domain character varying(255),
    api_docs_enabled boolean DEFAULT true,
    updated_at timestamp with time zone,
    notifications_enabled boolean DEFAULT true,
    external_notifications_enabled boolean DEFAULT false,
    traefik_dashboard_enabled boolean DEFAULT false,
    CONSTRAINT system_settings_pkey PRIMARY KEY (id)
);
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS instance_name character varying(255) DEFAULT 'Tidefly'::character varying;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS instance_url character varying(500);
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS registration_mode character varying(50) DEFAULT 'open'::character varying;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS smtp_host character varying(255);
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS smtp_port bigint DEFAULT 587;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS smtp_username character varying(255);
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS smtp_password character varying(255);
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS smtp_from character varying(255);
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS smtp_tls_enabled boolean DEFAULT true;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS slack_webhook_url character varying(500);
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS discord_webhook_url character varying(500);
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS notify_on_deploy boolean DEFAULT true;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS notify_on_container_down boolean DEFAULT true;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS notify_on_webhook_fail boolean DEFAULT true;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS traefik_base_domain character varying(255);
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS api_docs_enabled boolean DEFAULT true;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS notifications_enabled boolean DEFAULT true;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS external_notifications_enabled boolean DEFAULT false;
ALTER TABLE system_settings ADD COLUMN IF NOT EXISTS traefik_dashboard_enabled boolean DEFAULT false;

CREATE TABLE IF NOT EXISTS users (
    id character varying(36) NOT NULL,
    email character varying(255) NOT NULL,
    password character varying(255),
    name character varying(255),
    role character varying(50) DEFAULT 'member'::character varying,
    active boolean DEFAULT true,
    force_password_change boolean DEFAULT false,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    CONSTRAINT users_pkey PRIMARY KEY (id)
);
ALTER TABLE users ADD COLUMN IF NOT EXISTS email character varying(255) NOT NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS password character varying(255);
ALTER TABLE users ADD COLUMN IF NOT EXISTS name character varying(255);
ALTER TABLE users ADD COLUMN IF NOT EXISTS role character varying(50) DEFAULT 'member'::character varying;
ALTER TABLE users ADD COLUMN IF NOT EXISTS active boolean DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS force_password_change boolean DEFAULT false;
ALTER TABLE users ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE users ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;
ALTER TABLE users ADD COLUMN IF NOT EXISTS deleted_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS volume_owners (
    name character varying(255) NOT NULL,
    project_id character varying(36) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone,
    CONSTRAINT volume_owners_pkey PRIMARY KEY (name)
);
ALTER TABLE volume_owners ADD COLUMN IF NOT EXISTS project_id character varying(36) DEFAULT ''::character varying NOT NULL;
ALTER TABLE volume_owners ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;

CREATE TABLE IF NOT EXISTS webhook_deliveries (
    id uuid NOT NULL,
    created_at timestamp with time zone,
    webhook_id text NOT NULL,
    provider text,
    event_type text,
    branch text,
    commit text,
    commit_msg text,
    pushed_by text,
    repo_url text,
    status text,
    error_msg text,
    job_id text,
    duration bigint,
    CONSTRAINT webhook_deliveries_pkey PRIMARY KEY (id)
);
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS webhook_id text NOT NULL;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS provider text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS event_type text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS branch text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS commit text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS commit_msg text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS pushed_by text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS repo_url text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS status text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS error_msg text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS job_id text;
ALTER TABLE webhook_deliveries ADD COLUMN IF NOT EXISTS duration bigint;

CREATE TABLE IF NOT EXISTS webhooks (
    id uuid NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    project_id character varying(36) NOT NULL,
    created_by text NOT NULL,
    name text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    secret text NOT NULL,
    branch text,
    provider text DEFAULT 'generic'::text NOT NULL,
    trigger_type text NOT NULL,
    service_id text,
    git_integration_id text,
    repo_url text,
    template_slug text,
    field_overrides text,
    last_triggered_at timestamp with time zone,
    last_status text,
    last_error text,
    trigger_count bigint DEFAULT 0,
    CONSTRAINT webhooks_pkey PRIMARY KEY (id)
);
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS project_id character varying(36) NOT NULL;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS created_by text NOT NULL;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS name text NOT NULL;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS active boolean DEFAULT true NOT NULL;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS secret text NOT NULL;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS branch text;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS provider text DEFAULT 'generic'::text NOT NULL;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS trigger_type text NOT NULL;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS service_id text;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS git_integration_id text;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS repo_url text;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS template_slug text;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS field_overrides text;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS last_triggered_at timestamp with time zone;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS last_status text;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS last_error text;
ALTER TABLE webhooks ADD COLUMN IF NOT EXISTS trigger_count bigint DEFAULT 0;

CREATE TABLE IF NOT EXISTS worker_nodes (
    id character varying(64) NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    name character varying(128) NOT NULL,
    description character varying(512),
    status character varying(32) DEFAULT 'pending'::character varying NOT NULL,
    last_seen_at timestamp with time zone,
    last_seen_ip character varying(64),
    agent_version character varying(32),
    os character varying(64),
    arch character varying(32),
    runtime_type character varying(32),
    cpu_cores integer DEFAULT 0,
    mem_total_mb bigint DEFAULT 0,
    cpu_percent numeric(5,2) DEFAULT 0,
    mem_percent numeric(5,2) DEFAULT 0,
    container_count integer DEFAULT 0,
    registered_by_user_id character varying(64) NOT NULL,
    CONSTRAINT worker_nodes_pkey PRIMARY KEY (id)
);
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS deleted_at timestamp with time zone;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS name character varying(128) NOT NULL;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS description character varying(512);
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS status character varying(32) DEFAULT 'pending'::character varying NOT NULL;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS last_seen_at timestamp with time zone;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS last_seen_ip character varying(64);
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS agent_version character varying(32);
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS os character varying(64);
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS arch character varying(32);
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS runtime_type character varying(32);
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS cpu_cores integer DEFAULT 0;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS mem_total_mb bigint DEFAULT 0;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS cpu_percent numeric(5,2) DEFAULT 0;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS mem_percent numeric(5,2) DEFAULT 0;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS container_count integer DEFAULT 0;
ALTER TABLE worker_nodes ADD COLUMN IF NOT EXISTS registered_by_user_id character varying(64) NOT NULL;

CREATE TABLE IF NOT EXISTS worker_registration_tokens (
    id bigserial NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    token_hash character varying(64) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    used boolean DEFAULT false NOT NULL,
    used_at timestamp with time zone,
    label character varying(128),
    worker_id character varying(64),
    created_by_user_id character varying(64) NOT NULL,
    CONSTRAINT worker_registration_tokens_pkey PRIMARY KEY (id)
);
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS created_at timestamp with time zone;
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS updated_at timestamp with time zone;
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS deleted_at timestamp with time zone;
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS token_hash character varying(64) NOT NULL;
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS expires_at timestamp with time zone NOT NULL;
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS used boolean DEFAULT false NOT NULL;
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS used_at timestamp with time zone;
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS label character varying(128);
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS worker_id character varying(64);
ALTER TABLE worker_registration_tokens ADD COLUMN IF NOT EXISTS created_by_user_id character varying(64) NOT NULL;

CREATE INDEX IF NOT EXISTS idx_app_logs_component ON app_logs (component);
CREATE INDEX IF NOT EXISTS idx_app_logs_container_id ON app_logs (container_id);
CREATE INDEX IF NOT EXISTS idx_app_logs_created_at ON app_logs (created_at);
CREATE INDEX IF NOT EXISTS idx_app_logs_level ON app_logs (level);
CREATE INDEX IF NOT EXISTS idx_audit_logs_action ON audit_logs (action);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs (created_at);
CREATE INDEX IF NOT EXISTS idx_audit_logs_user_id ON audit_logs (user_id);
CREATE INDEX IF NOT EXISTS idx_backup_records_project_id ON backup_records (project_id);
CREATE INDEX IF NOT EXISTS idx_backup_records_service_id ON backup_records (service_id);
CREATE INDEX IF NOT EXISTS idx_certificate_authorities_deleted_at ON certificate_authorities (deleted_at);
CREATE INDEX IF NOT EXISTS idx_git_integrations_provider ON git_integrations (provider);
CREATE INDEX IF NOT EXISTS idx_git_integrations_user_id ON git_integrations (user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_git_share ON git_integration_shares (integration_id, project_id);
CREATE INDEX IF NOT EXISTS idx_issued_certificates_deleted_at ON issued_certificates (deleted_at);
CREATE INDEX IF NOT EXISTS idx_issued_certificates_owner_id ON issued_certificates (owner_id);
CREATE INDEX IF NOT EXISTS idx_issued_certificates_owner_type ON issued_certificates (owner_type);
CREATE INDEX IF NOT EXISTS idx_issued_certificates_renewed_from_id ON issued_certificates (renewed_from_id);
CREATE INDEX IF NOT EXISTS idx_issued_certificates_renewed_to_id ON issued_certificates (renewed_to_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_issued_certificates_serial ON issued_certificates (serial);
CREATE INDEX IF NOT EXISTS idx_notifications_acknowledged_at ON notifications (acknowledged_at);
CREATE INDEX IF NOT EXISTS idx_notifications_container_id ON notifications (container_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_notifications_fingerprint ON notifications (fingerprint);
CREATE INDEX IF NOT EXISTS idx_notifications_severity ON notifications (severity);
CREATE INDEX IF NOT EXISTS idx_project_members_project_id ON project_members (project_id);
CREATE INDEX IF NOT EXISTS idx_project_members_user_id ON project_members (user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_projects_name ON projects (name);
CREATE UNIQUE INDEX IF NOT EXISTS idx_projects_network_name ON projects (network_name);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_expires_at ON refresh_tokens (expires_at);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_id ON refresh_tokens (user_id);
CREATE INDEX IF NOT EXISTS idx_service_credentials_service_id ON service_credentials (service_id);
CREATE INDEX IF NOT EXISTS idx_service_update_check ON services (created_at, update_checked_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_services_name ON services (name);
CREATE INDEX IF NOT EXISTS idx_services_project_id ON services (project_id);
CREATE INDEX IF NOT EXISTS idx_stacks_project_id ON stacks (project_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_user_project ON project_members (user_id, project_id);
CREATE INDEX IF NOT EXISTS idx_users_deleted_at ON users (deleted_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON users (email);
CREATE INDEX IF NOT EXISTS idx_volume_owners_project_id ON volume_owners (project_id);
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_webhook_id ON webhook_deliveries (webhook_id);
CREATE INDEX IF NOT EXISTS idx_webhooks_git_integration_id ON webhooks (git_integration_id);
CREATE INDEX IF NOT EXISTS idx_webhooks_project_id ON webhooks (project_id);
CREATE INDEX IF NOT EXISTS idx_webhooks_service_id ON webhooks (service_id);
CREATE INDEX IF NOT EXISTS idx_worker_nodes_deleted_at ON worker_nodes (deleted_at);
CREATE INDEX IF NOT EXISTS idx_worker_registration_tokens_deleted_at ON worker_registration_tokens (deleted_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_worker_registration_tokens_token_hash ON worker_registration_tokens (token_hash);
CREATE INDEX IF NOT EXISTS idx_worker_registration_tokens_worker_id ON worker_registration_tokens (worker_id);

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_git_integrations_shares' AND conrelid = 'git_integration_shares'::regclass) THEN
        ALTER TABLE git_integration_shares
            ADD CONSTRAINT fk_git_integrations_shares FOREIGN KEY (integration_id) REFERENCES git_integrations(id);
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_projects_members' AND conrelid = 'project_members'::regclass) THEN
        ALTER TABLE project_members
            ADD CONSTRAINT fk_projects_members FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_services_credentials' AND conrelid = 'service_credentials'::regclass) THEN
        ALTER TABLE service_credentials
            ADD CONSTRAINT fk_services_credentials FOREIGN KEY (service_id) REFERENCES services(id) ON DELETE CASCADE;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_project_members' AND conrelid = 'project_members'::regclass) THEN
        ALTER TABLE project_members
            ADD CONSTRAINT fk_users_project_members FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_webhooks_project' AND conrelid = 'webhooks'::regclass) THEN
        ALTER TABLE webhooks
            ADD CONSTRAINT fk_webhooks_project FOREIGN KEY (project_id) REFERENCES projects(id);
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE services DROP COLUMN IF EXISTS assigned_port;

-- Volumes of services from before owners were recorded. The oldest service wins.
INSERT INTO volume_owners (name, project_id, created_at)
SELECT volume ->> 'name', s.project_id, now()
FROM services s
CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN s.manifest_json IS JSON
          AND jsonb_typeof(s.manifest_json::jsonb #> '{spec,container,volumes}') = 'array'
         THEN s.manifest_json::jsonb #> '{spec,container,volumes}'
         ELSE '[]'::jsonb
    END) AS volume
WHERE volume ->> 'name' <> ''
ORDER BY s.created_at
ON CONFLICT DO NOTHING;

-- Sessions from before their cookie was limited to its host end here.
DELETE FROM refresh_tokens WHERE left(token, 7) <> 'tfy_s2_';
