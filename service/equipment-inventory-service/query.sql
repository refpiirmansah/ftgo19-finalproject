-- 1. Buat database (jika belum ada)
-- CREATE DATABASE db_equipment;
-- \c db_equipment;

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 2. Tabel Kategori Alat Medis
CREATE TABLE IF NOT EXISTS categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL UNIQUE,
    description TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Tabel Master Alat Medis
CREATE TABLE IF NOT EXISTS equipments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    category_id UUID NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    sku VARCHAR(60) NOT NULL UNIQUE,
    name VARCHAR(180) NOT NULL,
    brand VARCHAR(100) DEFAULT '',
    model VARCHAR(100) DEFAULT '',
    description TEXT DEFAULT '',
    specs JSONB NOT NULL DEFAULT '{}'::jsonb,
    monthly_rate NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (monthly_rate >= 0),
    yearly_rate NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (yearly_rate >= 0),
    total_stock INT NOT NULL DEFAULT 0 CHECK (total_stock >= 0),
    available_stock INT NOT NULL DEFAULT 0 CHECK (available_stock >= 0),
    maintenance_stock INT NOT NULL DEFAULT 0 CHECK (maintenance_stock >= 0),
    status VARCHAR(30) NOT NULL DEFAULT 'AVAILABLE'
        CHECK (status IN ('AVAILABLE', 'LOW_STOCK', 'OUT_OF_STOCK', 'MAINTENANCE', 'ARCHIVED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

-- 4. Tabel Audit Log Mutasi Stok
CREATE TABLE IF NOT EXISTS stock_movements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    equipment_id UUID NOT NULL REFERENCES equipments(id) ON DELETE CASCADE,
    action VARCHAR(30) NOT NULL
        CHECK (action IN ('ADJUST', 'RESERVE', 'RELEASE', 'MAINTENANCE_IN', 'MAINTENANCE_OUT')),
    quantity INT NOT NULL CHECK (quantity > 0),
    reference_id VARCHAR(120) DEFAULT '',
    notes TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_equipments_category_id ON equipments(category_id);
CREATE INDEX IF NOT EXISTS idx_equipments_status ON equipments(status);
CREATE INDEX IF NOT EXISTS idx_equipments_deleted_at ON equipments(deleted_at);
CREATE INDEX IF NOT EXISTS idx_stock_movements_eq_id ON stock_movements(equipment_id);
CREATE INDEX IF NOT EXISTS idx_stock_movements_ref_action ON stock_movements(reference_id, action);

ALTER TABLE stock_movements ADD COLUMN IF NOT EXISTS release_id VARCHAR(120) NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS uq_stock_movements_release
    ON stock_movements(reference_id, equipment_id, release_id)
    WHERE action = 'RELEASE' AND release_id <> '';

-- 5. Seed Data Dummy
INSERT INTO categories (id, name, description) VALUES
    ('11111111-1111-1111-1111-111111111111', 'ICU & Monitoring', 'Patient monitor, ventilator, syringe pump'),
    ('22222222-2222-2222-2222-222222222222', 'Radiologi & Imaging', 'USG, X-Ray mobile, CT Scanner'),
    ('33333333-3333-3333-3333-333333333333', 'Terapi Pernapasan', 'Oxygen concentrator, CPAP, nebulizer')
ON CONFLICT (name) DO NOTHING;

INSERT INTO equipments (
    id, category_id, sku, name, brand, model, description, specs,
    monthly_rate, yearly_rate, total_stock, available_stock, maintenance_stock, status
) VALUES
    (
        'aaaa1111-1111-1111-1111-111111111111',
        '11111111-1111-1111-1111-111111111111',
        'ICU-MR-001',
        'Patient Monitor 5-Parameter',
        'Mindray',
        'iPM12',
        'Monitor tanda vital 12 inci untuk ruang ICU',
        '{"screen":"12 inch TFT","battery_hours":4,"weight_kg":4.2}'::jsonb,
        4500000.00, 48000000.00, 10, 10, 0, 'AVAILABLE'
    ),
    (
        'bbbb2222-2222-2222-2222-222222222222',
        '22222222-2222-2222-2222-222222222222',
        'RAD-GE-001',
        'USG Doppler Portable',
        'GE Healthcare',
        'Logiq e',
        'USG portabel resolusi tinggi untuk klinik dan RS',
        '{"probes":["Convex","Linear"],"display":"15 inch LED"}'::jsonb,
        12000000.00, 130000000.00, 2, 2, 0, 'LOW_STOCK'
    ),
    (
        'cccc3333-3333-3333-3333-333333333333',
        '33333333-3333-3333-3333-333333333333',
        'RES-PH-001',
        'Oxygen Concentrator 5L',
        'Philips Respironics',
        'EverFlo',
        'Konsentrator oksigen hemat daya',
        '{"flow_rate":"0.5-5 LPM","power_watt":350}'::jsonb,
        2200000.00, 24000000.00, 8, 6, 2, 'AVAILABLE'
    )
ON CONFLICT (sku) DO NOTHING;