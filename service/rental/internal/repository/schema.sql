-- Tabel dibuat otomatis saat aplikasi dijalankan.
CREATE TABLE IF NOT EXISTS contracts (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  inquiry_id     UUID NOT NULL UNIQUE,
  hospital_id    UUID NOT NULL,
  price          BIGINT NOT NULL,
  period         VARCHAR(10) NOT NULL,
  duration       INT NOT NULL,
  start_date     DATE NOT NULL,
  end_date       DATE NOT NULL,
  status         VARCHAR(20) NOT NULL,
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  stock_reserved BOOLEAN NOT NULL DEFAULT FALSE,
  stock_released BOOLEAN NOT NULL DEFAULT FALSE,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS contract_items (
  contract_id  UUID NOT NULL,
  equipment_id UUID NOT NULL,
  quantity     INT NOT NULL,
  PRIMARY KEY (contract_id, equipment_id),
  FOREIGN KEY (contract_id) REFERENCES contracts (id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS invoices (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  contract_id UUID NOT NULL,
  sequence    INT NOT NULL,
  amount      BIGINT NOT NULL,
  due_date    DATE NOT NULL,
  status      VARCHAR(20) NOT NULL,
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (contract_id, sequence),
  FOREIGN KEY (contract_id) REFERENCES contracts (id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS transactions (
  id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  invoice_id       UUID NOT NULL,
  order_id         VARCHAR(50) NOT NULL UNIQUE,
  name             VARCHAR(255) NOT NULL,
  amount           BIGINT NOT NULL,
  user_id          UUID NOT NULL,
  transaction_date TIMESTAMPTZ NOT NULL,
  status           VARCHAR(20) NOT NULL,
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  payment_url      VARCHAR(500) NOT NULL DEFAULT '',
  FOREIGN KEY (invoice_id) REFERENCES invoices (id)
);

CREATE TABLE IF NOT EXISTS reminders (
  invoice_id UUID PRIMARY KEY,
  sent_at    TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (invoice_id) REFERENCES invoices (id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS contract_histories (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  contract_id  UUID NOT NULL,
  status     VARCHAR(20) NOT NULL,
  actor_id   UUID,
  source     VARCHAR(10) NOT NULL DEFAULT 'SYSTEM',
  created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (contract_id) REFERENCES contracts (id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS invoice_histories (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  invoice_id   UUID NOT NULL,
  status     VARCHAR(20) NOT NULL,
  actor_id   UUID,
  source     VARCHAR(10) NOT NULL DEFAULT 'SYSTEM',
  created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (invoice_id) REFERENCES invoices (id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS transaction_histories (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  transaction_id UUID NOT NULL,
  status         VARCHAR(20) NOT NULL,
  actor_id       UUID,
  source         VARCHAR(10) NOT NULL DEFAULT 'SYSTEM',
  created_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (transaction_id) REFERENCES transactions (id)
);

CREATE TABLE IF NOT EXISTS webhook_logs (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  transaction_id UUID NOT NULL,
  payload        TEXT NOT NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (transaction_id) REFERENCES transactions (id)
);

CREATE INDEX IF NOT EXISTS contracts_hospital_id ON contracts (hospital_id);
CREATE INDEX IF NOT EXISTS contracts_status ON contracts (status);
CREATE INDEX IF NOT EXISTS invoices_status_due_date ON invoices (status, due_date);
CREATE INDEX IF NOT EXISTS transactions_status ON transactions (status);
CREATE INDEX IF NOT EXISTS transactions_transaction_date ON transactions (transaction_date);

-- updated_at diisi otomatis setiap baris diubah.
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at = CURRENT_TIMESTAMP;
  RETURN NEW;
END
$$ LANGUAGE plpgsql;

CREATE OR REPLACE TRIGGER contracts_updated BEFORE UPDATE ON contracts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE OR REPLACE TRIGGER invoices_updated BEFORE UPDATE ON invoices FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE OR REPLACE TRIGGER transactions_updated BEFORE UPDATE ON transactions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
