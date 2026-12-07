-- The parcels service's database. The acceptance suite's seeds must match it
-- (the `conformance` rule in ../../../acceptance/axx.yaml).
CREATE SCHEMA IF NOT EXISTS parcels;

CREATE SEQUENCE parcels.label_numbers START 100000001;

CREATE TABLE parcels.parcels (
    reference     VARCHAR(40) PRIMARY KEY,
    sender        VARCHAR(100) NOT NULL,
    status        VARCHAR(20) NOT NULL DEFAULT 'REGISTERED',
    weight_grams  INTEGER NOT NULL,
    service_level VARCHAR(20) NOT NULL DEFAULT 'STANDARD',
    recipient     JSONB NOT NULL,
    details       JSONB NOT NULL DEFAULT '{}',
    label_number  BIGINT NOT NULL DEFAULT nextval('parcels.label_numbers'),
    -- The depot printer that printed the parcel's label, and when: from the
    -- printers' reports (see ../../../app/printing.go).
    label_printed_by VARCHAR(40),
    label_printed_at TIMESTAMPTZ,
    -- The day a depot holds the parcel until, from the depots' systems (see
    -- ../../../app/rpc.go); its status is then ON_HOLD.
    held_until    DATE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX parcels_sender_idx ON parcels.parcels (sender, created_at);

-- Shops' systems insert manifest lines (status PENDING); the service imports
-- them and marks each line IMPORTED or REJECTED.
CREATE TABLE parcels.manifest_lines (
    id               VARCHAR(64) PRIMARY KEY,
    manifest_id      VARCHAR(64) NOT NULL,
    reference        VARCHAR(40) NOT NULL,
    sender           VARCHAR(100) NOT NULL,
    weight_grams     INTEGER NOT NULL,
    service_level    VARCHAR(20) NOT NULL DEFAULT 'STANDARD',
    recipient        JSONB NOT NULL,
    status           VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    error            TEXT,
    parcel_reference VARCHAR(40),
    received_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at     TIMESTAMPTZ
);

CREATE INDEX manifest_lines_status_idx ON parcels.manifest_lines (status, received_at);

-- What a shop set in the portal's settings.
CREATE TABLE parcels.shop_settings (
    shop             VARCHAR(100) PRIMARY KEY,
    pickup_address   VARCHAR(200) NOT NULL DEFAULT '',
    pickup_days      VARCHAR(100) NOT NULL DEFAULT '',
    notify_delivered BOOLEAN NOT NULL DEFAULT false,
    -- Where the service emails the shop (see ../../../app/mailer.go).
    contact_email    VARCHAR(200) NOT NULL DEFAULT '',
    logo             VARCHAR(200) NOT NULL DEFAULT '',
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The day a shop has a parcel picked up, planned in the portal.
CREATE TABLE parcels.pickups (
    reference  VARCHAR(40) PRIMARY KEY,
    day        VARCHAR(20) NOT NULL,
    planned_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The photos of parcels that arrived damaged, for the claims their shops file: the ones
-- recipients send from a delivered parcel's tracking page (see ../../../app/portal.go), and the
-- ones shops' systems send with a name and a caption (see ../../../app/claims.go).
CREATE TABLE parcels.damage_photos (
    id           BIGSERIAL PRIMARY KEY,
    reference    VARCHAR(40) NOT NULL,
    name         VARCHAR(200) NOT NULL DEFAULT '',
    content_type VARCHAR(100) NOT NULL,
    size_bytes   INTEGER NOT NULL,
    caption      VARCHAR(120) NOT NULL DEFAULT '',
    content      BYTEA NOT NULL,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The claims shops file for parcels that arrived damaged, each with the ids of the photos
-- that show the damage (see ../../../app/claims.go).
CREATE TABLE parcels.damage_claims (
    id          BIGSERIAL PRIMARY KEY,
    reference   VARCHAR(40) NOT NULL,
    description VARCHAR(500) NOT NULL,
    photos      JSONB NOT NULL,
    filed_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The parcels recipients send back from a delivered parcel's tracking page: the reason they
-- chose (the page suggests it from their words), and their words (see ../../../app/portal.go).
CREATE TABLE parcels.returns (
    id           BIGSERIAL PRIMARY KEY,
    reference    VARCHAR(40) NOT NULL,
    reason       VARCHAR(20) NOT NULL,
    why          TEXT NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The documents a courier attached to a parcel they deliver, from the couriers' app: the
-- recipient's leave to put it at a safe place, say (see ../../../app/courierapp.go).
CREATE TABLE parcels.delivery_documents (
    reference    VARCHAR(40) NOT NULL,
    name         VARCHAR(200) NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    size_bytes   INTEGER NOT NULL,
    content      BYTEA NOT NULL,
    courier      VARCHAR(40) NOT NULL,
    attached_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (reference, name)
);
