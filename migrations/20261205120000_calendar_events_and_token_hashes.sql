-- Drop demo "pokemons" table
DROP TABLE "pokemons";
-- Refresh tokens are now stored as sha256 hashes; existing (bcrypt) tokens can't be looked up, users have to log in again
DELETE FROM "refresh_tokens";
DROP INDEX "idx_refresh_tokens_token_hash";
CREATE UNIQUE INDEX "idx_refresh_tokens_token_hash" ON "refresh_tokens" ("token_hash");
-- Verification tokens are now stored as sha256 hashes; pending registrations have to be requested again
DELETE FROM "pending_registrations";
DROP INDEX "idx_pending_registrations_verification_token";
ALTER TABLE "pending_registrations" DROP COLUMN "verification_token", DROP COLUMN "verified", ADD COLUMN "verification_token_hash" text NOT NULL;
CREATE UNIQUE INDEX "idx_pending_registrations_verification_token_hash" ON "pending_registrations" ("verification_token_hash");
-- Create "calendar_events" table
CREATE TABLE "calendar_events" (
  "id" bigserial NOT NULL,
  "created_at" timestamptz NULL,
  "updated_at" timestamptz NULL,
  "title" text NOT NULL,
  "date" timestamptz NOT NULL,
  "description" text NULL,
  PRIMARY KEY ("id")
);
-- Create index "idx_calendar_events_date" to table: "calendar_events"
CREATE INDEX "idx_calendar_events_date" ON "calendar_events" ("date");
