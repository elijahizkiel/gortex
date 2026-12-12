# Source-comment relationship maps

Open a repository as a set of linked cards. Choose which relationships to draw and follow links on each card to explore the others. The HTTP-enabled daemon serves the viewer and its assets. No separate frontend process or AI provider is required.

## Start and navigate

Build the CLI from this checkout with the project's documented Go and CGO settings. From the repository to explore, run:

```sh
gortex daemon start --detach --http-addr 127.0.0.1:7411
gortex track --loading-wait 1m --wait .
```

Open `http://127.0.0.1:7411/v1/maps/ui`. If an existing daemon was started without HTTP, restart it with the listener option. The repository appears when its first map set is published. The viewer opens the Calls directory. Choose a relationship and search by component name. The directory shows each component’s kind and indexed file path so you can distinguish methods with the same name.

Select a card to open its direct relationships. Incoming neighbors appear on the left and outgoing neighbors on the right. On a narrow screen the groups stack vertically. Each neighbor label describes its relationship to the selected component. A reciprocal neighbor appears once with both directions, and a recursive call loops back to its own card.

Use Next page to see more neighbors of a busy component. The selected component stays in view. The URL records the repository, relationship, search, selected card and page. Browser Back restores the previous selection or directory page. Back to directory returns to the component search.

| View | Meaning of an arrow |
| --- | --- |
| Calls | Caller to callee. A repeated call shares an edge with the indexed call-site lines. |
| Types and methods | Ownership, implementation, inheritance, composition or override. Ownership points from owner to member. |
| Files and modules | Definition, containment and indexed package or workspace membership. |
| Imports | Import, re-export or module dependency. |

In Calls, open a class such as Checkout. Its Methods section can link Submit to its callee Charge even when the class itself makes no calls. Choose Types and methods on the same class to see the ownership edge. Related cards lists indexed relationships with direction and kind. A target outside the repository can have an identifier alone.

## Explanations and source lines

The indexing pipeline records comment wording, kind and inclusive, one-based line ranges. It uses syntax-tree comments, recognized Python docstrings and lexical rules for extractors without a grammar. Documentation attaches to declarations when the extractor or syntax supplies evidence. Body comments attach to the innermost indexed function or method that spans them. An unattributed comment belongs to the file. Language extractors differ in which constructs they represent as named nodes.

Open a source-lines link to read the original text, including its delimiters. The daemon checks the file's indexed digest before serving it. A concurrent edit may temporarily produce HTTP 409 until a new bundle is published. An indexed card without attached comments displays **No source comments**. **Comments not indexed yet** indicates that comment-index metadata is unavailable, including on older indexes and external cards. To backfill a tracked repository, run a full index from its root:

```sh
gortex call index_repository --arg path="$PWD"
```

## Publication and live updates

The existing daemon tracks files, resolves symbols and persists the graph. Its map worker listens to graph-change events, coalesces changes, and periodically checks tracked repositories and revisions. It builds all four views before publishing a repository bundle. SQLite supplies one committed snapshot for the build. A previous published bundle stays readable during regeneration. On daemon restart the worker reconstructs the in-memory views from the persisted index.

The browser fetches the manifest every three seconds. On a new revision it reloads the selected relationship and focused card. If the component was removed, the viewer offers a link back to the directory. Selecting a different relationship reads the existing bundle. Save-to-display time includes file watching, indexing, building and browser polling.

## HTTP interface

All routes use the existing daemon HTTP access controls. Discover the repository prefix and current opaque revision with `GET /v1/maps`. Treat revisions as opaque strings, including across restarts.

| GET route | Inputs and response |
| --- | --- |
| `/v1/maps` | Repository manifests with revision, view IDs and per-view card and edge counts. |
| `/v1/maps/view` | Required query parameters are `repo`, `revision` and `view` (calls, types, files or imports). Optional `q` searches names, `focus` selects a card and `offset` paginates. Pages contain up to 100 cards and their visible edges. Follow the returned `next` offset. A focused page adds cross-links and methods. |
| `/v1/maps/source` | Supply `repo`, `revision`, card `id`, and the exact `start` and `end` of an indexed comment. Returns plain text. |
| `/v1/maps/ui` | Embedded browser application. |

A superseded revision returns 409. Refresh the manifest and retry the view. A removed card or unknown source range returns 404.

## Browser verification

On Linux with Python Playwright and Chromium available, run the following from the checkout with a freshly built CLI. The test creates its own temporary repository and daemon, checks directory and graph navigation, and edits fixture files to verify live publication.

```sh
python3 scripts/test-map-viewer.py /path/to/gortex
```

See the [implementation report](source-comment-maps-report.md) for verification results and language coverage.
