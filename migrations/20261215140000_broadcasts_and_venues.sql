-- Create "venues" table
CREATE TABLE "venues" (
  "id" bigserial NOT NULL,
  "created_at" timestamptz NULL,
  "updated_at" timestamptz NULL,
  "slug" text NOT NULL,
  "name" text NOT NULL,
  "city" text NOT NULL,
  "description" text NOT NULL DEFAULT '',
  "photo_url" text NULL,
  "photo_author" text NULL,
  "photo_licence" text NULL,
  "lekko_city" text NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "uni_venues_slug" UNIQUE ("slug")
);
-- Create "broadcasts" table
CREATE TABLE "broadcasts" (
  "id" bigserial NOT NULL,
  "created_at" timestamptz NULL,
  "updated_at" timestamptz NULL,
  "calendar_event_id" bigint NOT NULL,
  "channel" text NOT NULL,
  "starts_at" timestamptz NOT NULL,
  "ends_at" timestamptz NULL,
  "url" text NULL,
  "note" text NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "fk_calendar_events_broadcasts" FOREIGN KEY ("calendar_event_id") REFERENCES "calendar_events" ("id") ON UPDATE NO ACTION ON DELETE CASCADE
);
-- Create index "idx_broadcasts_calendar_event_id" to table: "broadcasts"
CREATE INDEX "idx_broadcasts_calendar_event_id" ON "broadcasts" ("calendar_event_id");
-- Create index "idx_broadcasts_starts_at" to table: "broadcasts"
CREATE INDEX "idx_broadcasts_starts_at" ON "broadcasts" ("starts_at");
