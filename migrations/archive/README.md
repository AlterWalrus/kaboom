# Parked migrations

`000001_init` and `000002_rework` are the golang-migrate versioned files that
were written while the schema was still moving. They are **not applied by any
service** right now: the development database is rebuilt from
`../schema.sql`.

Keep them as the starting point for when the project goes back to versioned
migrations (before the first deployment), or delete this folder if that plan
changes.
