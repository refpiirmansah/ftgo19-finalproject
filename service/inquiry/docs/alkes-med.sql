CREATE TYPE "status" AS ENUM (
  'PENDING',
  'NEGOTIATING',
  'DEAL',
  'REJECTED',
  'CANCELLED'
);

CREATE TABLE "inquiries" (
  "id" uuid PRIMARY KEY NOT NULL,
  "hospital_id" uuid NOT NULL,
  "hospital_email" varchar(255) NOT NULL,
  "hospital_name" varchar(255) NOT NULL,
  "status" varchar(255) NOT NULL DEFAULT 'PENDING',
  "agreed_price" bigint,
  "notes" text,
  "created_at" timestamp NOT NULL DEFAULT (now()),
  "updated_at" timestamp NOT NULL DEFAULT (now()),
  "closed_by" uuid,
  "closed_at" timestamp
);

CREATE TABLE "inquiry_items" (
  "id" uuid PRIMARY KEY NOT NULL,
  "inquiry_id" uuid NOT NULL,
  "equipment_id" uuid NOT NULL,
  "equipment_name" varchar(255) NOT NULL,
  "base_price" bigint NOT NULL,
  "quantity" int NOT NULL,
  "billing_cycle" varchar(20) NOT NULL,
  "duration" int NOT NULL
);

CREATE TABLE "inquiry_offers" (
  "id" uuid PRIMARY KEY NOT NULL,
  "inquiry_id" uuid NOT NULL,
  "sender_user_id" uuid NOT NULL,
  "sender_role" varchar(30) NOT NULL,
  "proposed_price" bigint NOT NULL,
  "message" text,
  "created_at" timestamp NOT NULL DEFAULT (now())
);

CREATE TABLE "email_logs" (
  "id" uuid PRIMARY KEY NOT NULL,
  "inquiry_id" uuid NOT NULL,
  "recipient_email" varchar(255) NOT NULL,
  "subject" varchar(255) NOT NULL,
  "status" varchar(30) NOT NULL,
  "email_error" text,
  "created_at" timestamp NOT NULL DEFAULT (now())
);

ALTER TABLE "inquiry_items" ADD FOREIGN KEY ("inquiry_id") REFERENCES "inquiries" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "inquiry_offers" ADD FOREIGN KEY ("inquiry_id") REFERENCES "inquiries" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "email_logs" ADD FOREIGN KEY ("inquiry_id") REFERENCES "inquiries" ("id") DEFERRABLE INITIALLY IMMEDIATE;
