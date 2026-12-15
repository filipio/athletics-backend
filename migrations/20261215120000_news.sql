-- Create "news" table
CREATE TABLE "news" (
  "id" bigserial NOT NULL,
  "created_at" timestamptz NULL,
  "updated_at" timestamptz NULL,
  "slug" text NOT NULL,
  "title" text NOT NULL,
  "excerpt" text NOT NULL DEFAULT '',
  "content" text NOT NULL,
  "image_url" text NULL,
  "category" text NOT NULL DEFAULT 'inne',
  "status" text NOT NULL DEFAULT 'draft',
  "published_at" timestamptz NULL,
  "author_id" bigint NULL,
  "author_name" text NOT NULL DEFAULT '',
  "calendar_event_id" bigint NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "uni_news_slug" UNIQUE ("slug"),
  CONSTRAINT "fk_news_author" FOREIGN KEY ("author_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE SET NULL,
  CONSTRAINT "fk_news_calendar_event" FOREIGN KEY ("calendar_event_id") REFERENCES "calendar_events" ("id") ON UPDATE NO ACTION ON DELETE SET NULL
);
-- Create index "idx_news_calendar_event_id" to table: "news"
CREATE INDEX "idx_news_calendar_event_id" ON "news" ("calendar_event_id");
-- Create index "idx_news_category" to table: "news"
CREATE INDEX "idx_news_category" ON "news" ("category");
-- Create index "idx_news_status_published_at" to table: "news"
CREATE INDEX "idx_news_status_published_at" ON "news" ("status", "published_at");
