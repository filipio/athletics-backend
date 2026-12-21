// Used by the Railway pre-deploy command inside the image, where atlas.hcl cannot run (no Go toolchain).
env "railway" {
  url = getenv("DB_URL")
  migration {
    dir              = "file:///migrations"
    revisions_schema = "public"
  }
}
