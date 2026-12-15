-- Reshape "calendar_events" to the shape used by the web app:
-- title -> name, date (timestamptz) -> start_date / end_date (calendar dates), new slug and classification columns.
-- "description" is kept as it is.
ALTER TABLE "calendar_events" RENAME COLUMN "title" TO "name";
ALTER TABLE "calendar_events"
  ADD COLUMN "slug" text NULL,
  ADD COLUMN "start_date" date NULL,
  ADD COLUMN "end_date" date NULL,
  ADD COLUMN "location" text NOT NULL DEFAULT '',
  ADD COLUMN "country" text NULL,
  ADD COLUMN "category" text NOT NULL DEFAULT 'other',
  ADD COLUMN "environment" text NULL,
  ADD COLUMN "tier" text NULL,
  ADD COLUMN "details_url" text NULL,
  ADD COLUMN "results_url" text NULL,
  ADD COLUMN "lekko_competition_slugs" text[] NOT NULL DEFAULT '{}',
  ADD COLUMN "medal_note" text NULL;
-- Existing events: the day in Poland becomes the start date, the location is unknown (empty), the category is "other"
UPDATE "calendar_events" SET "start_date" = ("date" AT TIME ZONE 'Europe/Warsaw')::date;
-- Existing events get a slug from the name and the year, e.g. "memorial-kamili-skolimowskiej-2027" (-2, -3, ... for duplicates)
WITH "bases" AS (
  SELECT "id", COALESCE(NULLIF(trim(BOTH '-' FROM regexp_replace(lower(translate("name", 'ąĄáÁàÀâÂäÄãÃåÅćĆčČçÇďĎđĐęĘéÉèÈêÊëËěĚíÍìÌîÎïÏłŁľĽĺĹńŃňŇñÑóÓòÒôÔöÖõÕøØřŘŕŔśŚšŠşŞťŤţŢúÚùÙûÛüÜůŮýÝÿŸźŹżŻžŽ', 'aaaaaaaaaaaaaaccccccddddeeeeeeeeeeeeiiiiiiiillllllnnnnnnoooooooooooorrrrssssssttttuuuuuuuuuuyyyyzzzzzz')), '[^a-z0-9]+', '-', 'g')), ''), 'zawody')
    || '-' || EXTRACT(YEAR FROM "start_date")::int AS "base"
  FROM "calendar_events"
), "numbered" AS (
  SELECT "id", "base", row_number() OVER (PARTITION BY "base" ORDER BY "id") AS "n" FROM "bases"
)
UPDATE "calendar_events" SET "slug" = CASE WHEN "numbered"."n" = 1 THEN "numbered"."base" ELSE "numbered"."base" || '-' || "numbered"."n" END
FROM "numbered" WHERE "numbered"."id" = "calendar_events"."id";
-- Dropping "date" drops "idx_calendar_events_date" too
ALTER TABLE "calendar_events"
  ALTER COLUMN "slug" SET NOT NULL,
  ALTER COLUMN "start_date" SET NOT NULL,
  DROP COLUMN "date",
  ADD CONSTRAINT "uni_calendar_events_slug" UNIQUE ("slug");
-- Create index "idx_calendar_events_start_date" to table: "calendar_events"
CREATE INDEX "idx_calendar_events_start_date" ON "calendar_events" ("start_date");
