-- Rename "events" to "typer_events" (the calendar has events too), keeping the rows and ids
ALTER TABLE "events" RENAME TO "typer_events";
ALTER SEQUENCE "events_id_seq" RENAME TO "typer_events_id_seq";
ALTER INDEX "events_pkey" RENAME TO "typer_events_pkey";
ALTER TABLE "questions" RENAME CONSTRAINT "fk_events_questions" TO "fk_typer_events_questions";
-- Birthdays of athletes are not used; "wa_id" (World Athletics id) is the key of athlete imports
ALTER TABLE "athletes" DROP COLUMN "birthday", ADD COLUMN "wa_id" text NULL;
ALTER TABLE "athletes" ADD CONSTRAINT "uni_athletes_wa_id" UNIQUE ("wa_id");
