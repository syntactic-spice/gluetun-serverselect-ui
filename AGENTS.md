# Gluetun ServerSelect

Use mise for tool versions and project tasks. Run `mise run setup` after changing the lockfile and `mise run check` before handing off changes. Browser tests must target mock mode.

Never open, print, source or inspect real environment files or credentials. The checked-in `.env.example` is safe to read and update. Use `mise run docker:validate` with dummy values. Keep Gluetun settings and control credentials on the backend. Preserve the server catalog allowlist, least-privilege Compose configuration, and rollback tests.

When updating pinned gluetun version in compose, update other references to the version as well.
