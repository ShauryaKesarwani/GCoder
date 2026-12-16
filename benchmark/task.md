Build and verify a minimal Notes app in this empty Linux workspace, autonomously.
Create `notes` with `loco new` using the REST configuration below (SQLite,
async workers and no asset framework). Cargo may fetch project dependencies.
Inspect the generated project and implement the changes yourself.

* Persist notes with id, title, body and created_at. Accept JSON title and body.
* Implement POST and GET /api/notes, GET, PUT and DELETE /api/notes/:id.
  Return a JSON note for create, get and update, an array for list, and 404
  for a missing note. Keep the demo local, without sign-in for these endpoints.
* Serve a minimal browser page at / from the same server, using the real API
  to list, create, edit and delete notes. Plain HTML and JavaScript are enough.
* Write meaningful tests for each endpoint. Run cargo test and fix failures
  until passing. Keep the tests and the actual implementation in the project.
* Start the server with bash operation start, timeout 0. Run gcoder-check
  (provided on PATH) for real curl requests: it waits for readiness, fetches
  the page, creates a note, checks list/get/update/persistence and deletion
  using the returned ID. Inspect failures, stop before restarting and recheck
  after fixes. Always stop your server. Report test and HTTP evidence and any
  unverified behavior. An HTML response alone does not prove browser interaction.

Use native file tools. These exact shell commands are authorized:
