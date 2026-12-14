-- Read by sqlc only. At runtime the engine creates each module's schema before
-- running its migrations (see platform.Migrate), so the migrations themselves
-- contain no CREATE SCHEMA.
CREATE SCHEMA platform;
CREATE SCHEMA tenancy;
CREATE SCHEMA ar;
