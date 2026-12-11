# Gortex daemon and relationship map implementation report

The HTTP-enabled Gortex daemon serves a code atlas at `/v1/maps/ui`. Its indexing engine supplies the components and relationships. The text on each card comes from comments in the repository, including supported docstrings. A reader chooses which relationships to draw after the daemon has generated the maps.

## From a save to the browser

| Stage | What happens |
| --- | --- |
| Track | The existing tracking service watches each registered repository. Its indexer processes changed paths and persists extracted components and relationships. |
| Extract explanations | The shared extraction path records comment wording, source ranges and a file digest. It uses the language grammar or an extractor-specific lexical rule. Declaration documentation and body comments can attach to a symbol. The file card holds comments whose owner cannot be identified. |
| Build | A daemon worker listens for graph changes and checks tracked repositories every three seconds. It skips repositories undergoing reindexing. It reads a committed SQLite snapshot and builds calls, types and methods, files and modules, and imports together. |
| Publish | The worker swaps in a completed bundle under a new revision. Previously published cards stay available during a rebuild. On restart the worker reconstructs the maps from the persisted graph. |
| Display | The embedded web client polls the manifest every three seconds. After publication it refreshes the selected view and focused card. Switching views and following links read the published bundle. |
| Read source | A source link requests the indexed comment range. The daemon checks the range against the card and verifies the current file digest. A stale revision or changed source returns HTTP 409. |

## How to read a class card

In the verification project, the Checkout class owns Submit, and Submit calls Charge. In the types view the arrow runs from Checkout to Submit. In the calls view the class card lists Submit and links its call to Charge. Following the link opens the callee card. Browser Back returns to the class. This preserves which component actually made the call. Multiple indexed calls between the same components share an edge with their recorded call-site lines.

## Language coverage

The map builder reads the same graph representation for every registered extractor. A language supplies the relationship kinds that its extractor resolves. Missing call or ownership information in that graph limits the corresponding view.

| Verification | Coverage |
| --- | --- |
| Registry classification | The registry test enumerates all 275 registrations and requires an explicit classification for new ones. |
| Comments | 255 registrations have a fixture checking comment wording and the exact file line. Each fixture exercises a representative syntax. |
| Data-oriented inputs | 14 registrations exercise inputs expected to yield no comments. |
| Assets | Six registrations are classified as assets (image, PDF, data, PowerPoint, Excel and text). |
| Declaration ownership | Seventeen fixtures verify which symbol receives documentation or body comments. They cover Go, Python, Java, TypeScript, JavaScript, C#, Rust, C++, Kotlin, Swift, Dart, PHP, CeeSafe, Vue, Svelte, Astro and Razor. |

The registry fixtures establish a baseline for each supported input. Coverage of declaration ownership, embedded grammars and alternate comment forms varies by language. An older index needs a full reindex to populate comment metadata for untouched files.

## Verification

- The parser, HTTP server and graph-view suites passed. The map HTTP integration test covers ownership direction, calls made by methods, repeated call sites, source-range validation, changed source, a missing focused card and stale revisions.
- In Chromium on a small Go repository, all four views loaded after a daemon restart. The test followed a method call from the class card, returned with Back and compared the source link with the file on disk.
- A comment-only save updated the open card in 3.39 seconds in one local run. Adding a function increased the calls count from three to four. Renaming its file updated the card path. Deleting it returned the count to three. This timing includes the watcher, indexer, map worker and browser poll.
- Eight saves spaced 50 milliseconds apart converged to the final comment on the open card. The previous revision returned 409. Deleting the focused symbol produced 404 on the newly published revision.
- On the Gortex checkout, Chromium loaded all four views, paged and searched the cards, followed a call from a method on Registry, navigated back and verified the original source lines. The observed bundle contained 160,520 call edges, 44,385 type and method edges, 90,386 file and module edges, and 18,190 import edges. After restart, the worker logged 19.15 seconds building a bundle from the persisted graph. The whole daemon reached approximately 2.3 GiB peak resident memory during this verification. These are single-run observations for this checkout.
- The worker rebuilds the repository bundle as a unit and holds the published maps in daemon memory. Large repositories can take substantially longer to publish than the small fixture. Page requests return up to 100 cards.

For launch instructions, the API and how to backfill an existing index, see the [source-comment maps guide](source-comment-maps.md). The checked-in language fixtures are in [source_map_comments_test.go](../internal/parser/languages/source_map_comments_test.go) and the HTTP contract is exercised in [source_maps_test.go](../internal/server/source_maps_test.go).
