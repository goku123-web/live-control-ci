# Single-binary build — embed `web/` + portable `INPUT/`

Goal: build one binary that runs anywhere, without needing the repo
or a `./web` folder beside it.

---

## Decision

| Folder | Embed? | Why |
|---|---|---|
| `web/` | **Yes** | Static UI assets, read-only, shipped with the app. Perfect fit for `go:embed`. |
| `INPUT/` | **No** | Mutable runtime data — the app *writes* into it, and calibration is per-machine. |

### Why `INPUT/` must stay on disk

- `internal/microscope/overviewcapture.go:183-191` **writes**
  `ws_raw.jpg`, `ws_slot1.jpg`, `ws.jpg` into it at runtime
  (overview capture). Embedded files are frozen at build time and
  read-only — runtime writes would be lost.
- `data_move.json` is microscope-specific calibration. Baking it into
  the binary would ship one unit's calibration to every unit.
- `ws.jpg` may legitimately not exist yet ("no slide image yet —
  capture an overview first", `internal/server/wscmds.go:143`).

---

## Step 1 — embed the web assets

`go:embed` patterns are relative to the directory of the `.go` file
holding the directive; `..` and absolute paths are forbidden. So the
directive must live **inside** `web/` — a tiny package next to the
assets.

### NEW FILE: `web/embed.go`

```go
// Package web holds the doctor-facing UI assets. They are embedded
// into the binary at build time so it runs without a ./web folder
// beside it.
package web

import "embed"

// Files serves the UI root: index.html, js/ and css/.
//
//go:embed index.html js css
var Files embed.FS
```

Notes:

- `//go:embed` must sit directly above a package-level `embed.FS`
  var, with no blank line between the comment and `var`.
- Because `embed.go` is inside `web/`, the FS is already rooted at
  the site root (`/` → `index.html`, `/js/app.js`) — no `fs.Sub`
  stripping needed.
- Files starting with `.` or `_` are skipped silently. If you ever
  add such files, use the `all:` prefix: `//go:embed all:js`.

### CHANGE: `internal/server/httpserver.go`

Line 3-5 (imports) — add the web package:

```go
import (
	"net/http"

	"github.com/live-control/web"
)
```

Line 11-13 (route) — swap `http.Dir` for `http.FS`:

```go
	// Doctor webpage, embedded at build time. Still wrapped with
	// no-cache headers so the browser never pairs a rebuilt server
	// with stale scripts.
	mux.Handle("/", noCache(http.FileServer(http.FS(web.Files))))
```

`http.FS` adapts an `embed.FS` to what `http.FileServer` expects.
The `noCache` wrapper stays — it still matters for the browser cache.

---

## Step 2 — make `INPUT/` resolution portable

Today the folder is hard-coded to `INPUT/` (an absolute path at the
filesystem root) in **four** places:

- `internal/server/auth.go:22-26`
- `internal/microscope/config.go:64-69`
- `internal/server/wscmds.go:134-137`
- `internal/microscope/overviewcapture.go:66`

Centralize it into one exported helper in `microscope` (the `server`
package already imports `microscope`, so no import cycle).

### CHANGE: `internal/microscope/config.go` (lines 64-69)

```go
// InputFolder resolves the INPUT folder holding auth.json,
// data_move.json and the captured slide images.
//
// Unlike the embedded web assets this data is mutable - overview
// captures are written here at runtime - so it stays on disk.
// Resolution order: $INPUT_FOLDER, then INPUT beside the working
// directory, then INPUT beside the executable.
func InputFolder() string {

	if folder := os.Getenv("INPUT_FOLDER"); folder != "" {
		return folder
	}

	if _, err := os.Stat("INPUT"); err == nil {
		return "INPUT"
	}

	if exe, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(exe), "INPUT")
		if _, err := os.Stat(beside); err == nil {
			return beside
		}
	}

	return "INPUT"
}
```

Resolution order and why:

1. `$INPUT_FOLDER` — explicit override, already supported today.
2. `INPUT` beside the **working directory** — keeps `run.sh`
   (`go run ./cmd` from the repo root) working unchanged.
3. `INPUT` beside the **executable** — the run-anywhere case: copy
   `livecontrol` + `INPUT/` into any folder and launch it.

> Why isn't the executable dir checked first? Under `go run` the
> "executable" is a temporary binary inside the Go build cache, so
> that path would never contain `INPUT`. CWD-first avoids breaking
> the dev workflow.

### CHANGE: `internal/microscope/overviewcapture.go` (line 66)

```go
	inputFolder := InputFolder()
```

### CHANGE: `internal/server/auth.go`

Imports — add `microscope`, drop `"os"` and `"path/filepath"` if
now unused (check: `os` and `filepath` are only used by the removed
block, so both go):

```go
import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/live-control/internal/microscope"
)
```

Body (lines 22-26) — replace the env block:

```go
	inputFolder := microscope.InputFolder()
```

### CHANGE: `internal/server/wscmds.go` (lines 134-137)

Same replacement:

```go
	inputFolder := microscope.InputFolder()
```

---

## Step 3 — build and deploy

```bash
# Build the self-contained binary
cd "/home/medprime/Desktop/Live Control Demo Files/live-control"
go build -o livecontrol/livecontrol ./cmd
```

Deployment layout on any machine (no repo, no `web/` folder):

```
somewhere/
├── livecontrol      # the binary — UI is inside it
└── INPUT/           # runtime data: auth.json, data_move.json, ws.jpg…
```

Run:

```bash
cd somewhere && ./livecontrol
```

- `web/` is served from memory — delete it, the binary doesn't care.
- `INPUT/` is found beside the binary (step 2, rule 3).
- Per-machine override still works: `INPUT_FOLDER=/data/input ./livecontrol`

---

## Trade-offs to be aware of

- **Rebuild after every UI edit.** `embed.FS` is a snapshot at build
  time. Today you can edit `web/js/app.js` and just refresh the
  browser; after this change every edit needs `go build` again.
  (Stale-server mismatches become impossible, which is what the
  existing `noCache` comment is guarding against.)
- **Binary grows** by the size of `web/` (a few KB — negligible).
- **Calibration stays deployable.** Because `data_move.json` is not
  embedded, swapping a microscope's calibration is a file copy, not
  a rebuild.
- Fyne + gocv need cgo, so this is a native build for the target
  machine's OS/arch — build on/for the microscope PC, no plain
  `GOOS=...` cross-compile.
