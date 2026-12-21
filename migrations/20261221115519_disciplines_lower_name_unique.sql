-- Discipline names are unique ignoring case (the athlete import matches them that way)
CREATE UNIQUE INDEX "idx_disciplines_lower_name" ON "disciplines" ((lower(name)));
