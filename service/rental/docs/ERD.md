# ERD Service Rental

```mermaid
erDiagram
    contracts ||--o{ contract_items : "berisi"
    contracts ||--o{ invoices : "punya"
    invoices ||--o{ transactions : "dibayar lewat"
    transactions ||--o{ transaction_histories : "riwayat"
    transactions ||--o{ webhook_logs : "notifikasi"
    invoices ||--o| reminders : "diingatkan"
    contracts ||--o{ contract_histories : "riwayat"
    invoices ||--o{ invoice_histories : "riwayat"

    contract_histories {
        uuid id PK
        uuid contract_id FK
        string status
        uuid actor_id
        string source
        timestamptz created_at
    }
    invoice_histories {
        uuid id PK
        uuid invoice_id FK
        string status
        uuid actor_id
        string source
        timestamptz created_at
    }
    webhook_logs {
        uuid id PK
        uuid transaction_id FK
        text payload
        timestamptz created_at
    }
    reminders {
        uuid invoice_id PK, FK
        timestamptz sent_at
    }
    contracts {
        uuid id PK
        uuid inquiry_id UK "dari layanan Tawar"
        uuid hospital_id "dari layanan Akun"
        bigint price "total harga paket"
        string period
        int duration
        date start_date
        date end_date
        string status
        timestamptz updated_at
        boolean stock_reserved
        boolean stock_released
        timestamptz created_at
    }
    contract_items {
        uuid contract_id PK, FK
        uuid equipment_id PK "dari layanan Alat"
        int quantity
    }
    invoices {
        uuid id PK
        uuid contract_id FK
        int sequence
        bigint amount
        date due_date
        string status
        timestamptz updated_at
    }
    transactions {
        uuid id PK
        uuid invoice_id FK
        string order_id UK
        string name
        bigint amount
        uuid user_id "dari layanan Akun"
        timestamptz transaction_date
        string status
        timestamptz updated_at
        string payment_url
    }
    transaction_histories {
        uuid id PK
        uuid transaction_id FK
        string status
        uuid actor_id
        string source
        timestamptz created_at
    }
```
