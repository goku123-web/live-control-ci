# Live Control — Microscope Live View & Control Application

**Live Control** is a Linux desktop application (written in **Go**) that gives a technician full
control of a digital microscope system. It shows a **live camera feed** from a Basler scientific
camera on the left side of the window, and a **microscope stage control panel** on the right side —
stage movement (X/Y/Z), homing, autofocus, and whole-slide overview capture. The same feed is also
streamed to a **browser over WebRTC** through a built-in web server on port **8080**, where a doctor
can watch it live and drive the microscope remotely (see Sections 4.7–4.9).

---

## 1. What This Project Does (Functionality)

| # | Function | Description |
|---|----------|-------------|
| 1 | **Live Camera View** | Continuous 30 fps live preview from a Basler camera. Connects automatically when the app starts. Connect/Disconnect through a single button. |
| 2 | **Stage Movement (Relative)** | Move the microscope stage by a step value in X, Y or Z direction (X−, X+, Y−, Y+, Z−, Z+ buttons). |
| 3 | **Stage Movement (Absolute)** | Send the stage directly to an exact X, Y or Z position ("Go To" buttons). |
| 4 | **Homing** | Return the stage to its home position — Z axis homes first, then X and Y (safe order, avoids crashing the objective into the slide). |
| 5 | **Position Reading** | Read the current stage position (X, Y, Z in motor steps) any time with one button. |
| 6 | **Coarse Autofocus** | Automatically finds the tissue plane by sweeping the Z axis through a configured focus window and scoring each frame's sample visibility. Finishes with a fine refinement sweep. |
| 7 | **Fine Autofocus** | Small Z sweep (±400 steps) around the current position using image sharpness (Laplacian variance) to find the crispest focus. |
| 8 | **Overview Capture (Task 2)** | One-click whole-slide overview: homes the stage, sets LED brightness, captures and warms up the overview (USB) camera, applies gamma / crop / flip, saves `ws.jpg` + `ws_slot1.jpg`, and parks the stage back at the slide centre. |
| 9 | **LED Brightness Control** | Sets top LED and bottom main LED brightness through serial commands (used internally by capture & autofocus flows). |
| 10 | **Joystick Suspend/Resume** | Temporarily disables the manual joystick while the software moves the stage, then re-enables it. |
| 11 | **Remote Web Access (WebRTC)** | Built-in web server on :8080 streams the live feed to a doctor's browser (H.264) and carries remote stage / focus / home / capture commands over the same connection. Login-protected (email + access code), one doctor at a time. |

---

## 2. Hardware Required

- **Basler camera** (GigE/USB, controlled through the Basler **Pylon** SDK) — for the live view and focus frames.
- **Microscope controller board** (Micalys-style) connected on **serial/USB** — appears as `/dev/ttyACM0`.
- **USB overview camera** (index 0, e.g. 12 MP model) — used only by the Overview Capture function.
- **Linux PC with a display** (X11) — the GUI needs a real/attached display (see *Running over SSH* below).
- **Any modern browser** on the doctor's PC — for the remote WebRTC live view and control (nothing to install).

---

## 3. Project Structure (Actual)

```
live-control/
│
├── cmd/
│   └── main.go                     # Application entry point
│
├── internal/
│   ├── app/
│   │   └── app.go                  # Boots Fyne app + Pylon SDK + SQLite DB + main window
│   │
│   ├── db_store/
│   │   ├── database.go             # SQLite connection + table creation (Section 4.10)
│   │   └── remote_user.go          # remote_user table queries (add / get / update / delete)
│   │
│   ├── gui/
│   │   ├── windows.go              # Creates the main window (700x450)
│   │   ├── dashboard.go            # Live preview panel, connect/disconnect logic
│   │   └── microscope_controls.go  # Stage panel: move / goto / home / focus / capture
│   │
│   ├── camera/
│   │   └── basler/
│   │       ├── camera.go           # Pylon SDK init, camera detect/open, pixel format
│   │       ├── capture.go          # Continuous acquisition (stream grabber, buffers)
│   │       └── features.go         # Read/write camera features (int/float/string)
│   │
│   ├── microscope/
│   │   ├── serialcam.go            # Serial port open/close, send/receive protocol
│   │   ├── livecontrolcmd.go       # Microscope commands (move, goto, home, LED, getpos)
│   │   ├── autofocus.go            # Coarse + fine autofocus algorithms (GoCV)
│   │   ├── pixel_calibration.go    # Pixel→stage fit for click-to-move (see Section 4.11)
│   │   └── overviewcapture.go      # Task 2: whole-slide overview capture (GoCV)
│   │
│   ├── server/
│   │   ├── httpserver.go           # HTTP server on :8080 — serves ./web + /ws endpoint
│   │   ├── websocket.go            # WebSocket signaling handler (auth, SDP, ICE, control)
│   │   ├── auth.go                 # Login validation against the SQLite database (Section 4.10)
│   │   ├── signalconfig.go         # SignalMessage — JSON signaling/control protocol
│   │   └── wscmds.go               # WS commands: microscope ops + slide image
│   │
│   ├── session/
│   │   └── manager.go              # Single-doctor session lock (one viewer at a time)
│   │
│   ├── streaming/
│   │   ├── config.go               # WebRTC API setup, STUN servers, H.264 track config
│   │   ├── peerconnection.go       # Per-session PeerConnection + video track creation
│   │   ├── baslersource.go         # Pylon grab loop → encoder input (frame pacing)
│   │   ├── h264encoder.go          # FFmpeg/libx264 encoder (cgo): raw frames → H.264
│   │   └── webrtcsink.go           # Broadcaster: encoded samples → WebRTC track
│   │
│   ├── data/
│   │   └── microscope.db           # SQLite login database — created automatically (Section 4.10)
│   │
│   └── INPUT/
│       ├── data_move.json          # Machine configuration file (see Section 7)
│       └── ws.jpg                  # Latest captured overview image (output)
│
├── web/                            # Doctor's browser page (served at http://<ip>:8080)
│   ├── index.html                  # Login (email + code), live <video>, control panel
│   ├── css/style.css               # Page styling
│   └── js/
│       ├── app.js                  # Page wiring (login overlay, status helpers)
│       ├── webrtc.js               # WebSocket signaling + RTCPeerConnection + command sender
│       └── controls.js             # Control buttons, slide map, click-to-move sender
│
├── go.mod / go.sum                 # Go module definition and locked versions
├── run.sh                          # Run helper (sets DISPLAY for SSH sessions)
├── livecontrol                     # Pre-built binary (Linux x86_64)
└── README.md
```

---

## 4. How It Works

### 4.1 Application Flow

1. `cmd/main.go` → `app.Run()`.
2. `app.Run()` starts the **Fyne** application, initializes the **Pylon SDK** (`basler.New()`), and
   creates the microscope `Controller` (serial — connects later, on button press).
3. The main window opens the **dashboard**, which immediately tries to connect the Basler camera
   in a background goroutine and starts streaming frames into the preview.
4. Closing the app releases the camera and terminates Pylon (`camera.Close()`).

Alongside the GUI, `app.Run()` also opens the **SQLite login database**
(`internal/data/microscope.db`, Section 4.10) and starts a **background HTTP/WebSocket server
on :8080** — it serves the doctor's browser page and carries the WebRTC live stream
(Sections 4.7–4.9).

### 4.2 Live Camera Pipeline (Basler / Pylon — via cgo)

- The Pylon C SDK is linked **directly from Go** using **cgo**
  (`#cgo CFLAGS: -I/opt/pylon/include` and `LDFLAGS: -L/opt/pylon/lib ... -lpylonc -lpylonbase -lpylonutility`).
- **Connect**: enumerate devices → open first camera in Control+Stream mode → set pixel format
  **BGR8** (falls back to **Mono8** grayscale if the camera rejects color) → enable 30 fps frame
  rate → set auto exposure to `Continuous`.
- **Streaming** (`StartGrabbing`): configures `AcquisitionMode = Continuous`, opens a stream
  grabber, registers **5 memory buffers**, queues them, and starts acquisition.
- **Frame loop** (`RetrieveFrame`): waits up to 1 s for a frame → copies the camera buffer into
  Go memory → converts **BGR8 → RGBA** (or Mono8 → Gray) → re-queues the buffer so the camera can
  reuse it. A goroutine in the dashboard pulls frames continuously and pushes them to the UI via
  `fyne.Do(...)`.
- **Stop**: stops acquisition, flushes and frees all buffers, closes the stream grabber.

### 4.3 Microscope Stage Control (Serial)

- Connection: `/dev/ttyACM0`, **38400 baud, 8 data bits, no parity, 1 stop bit** (8N1),
  opened with the `go.bug.st/serial` library. A handshake `hello` command verifies the board
  responds before the connection is accepted.
- Commands are plain text lines (`\r\n` terminated), e.g.:

  | Command sent | Meaning |
  |---|---|
  | `move x10` / `goto z42500` | Relative / absolute movement |
  | `home z`, `home x y` | Homing |
  | `getpos` | Read current X/Y/Z position |
  | `setbrightness aled100` | Top LED brightness (aled/bled/cled = LED 1/2/3) |
  | `suspendjoystick` / `resumejoystick` | Disable/enable manual joystick |

- **Response protocol** (`readAll`): the board answers `Ok` when a command is accepted; movement
  commands are followed by `Done` when the motors physically finish. The read timeout is raised
  to 10 s while a movement is in progress, so long travels do not fail.
- All serial access is serialized behind a mutex, and GUI actions run serial I/O in background
  goroutines so the UI never freezes.

### 4.4 Autofocus (GoCV / OpenCV)

Both autofocus modes take live frames from the Basler preview stream, so you can **watch the
sweep happen live**. A global lock prevents two sweeps from running at the same time.

**Coarse focus** — finds the tissue plane over the whole configured Z window:
1. Reads the focus window (`focus.Z` top → `focus.lowerZ` bottom) from `data_move.json`.
2. Moves Z top → bottom in **20 equal steps**.
3. At every stop it computes a **sample score**: adaptive Gaussian threshold → ratio of
   black pixels to non-black pixels (higher = more tissue visible).
4. Early exit once the score has clearly peaked and dropped > 15 %.
5. Returns to the best-scoring Z, then runs a **fine sweep** (±400 steps, step 20) to sharpen.

**Fine focus** — sharpens around the current position:
1. Sweeps from `Z+400` down to `Z−400` in **steps of 80** (settling 50 ms at each stop).
2. Scores each frame with **Laplacian variance** (edge energy — the classic sharpness measure).
3. Early exit when sharpness drops > 1.5 % from its previous value (and the sample score agrees).
4. Parks the stage at the sharpest Z found.

### 4.5 Overview Capture — "Task 2" (GoCV)

1. Loads machine config from `INPUT/data_move.json`.
2. Stage preparation: suspend joystick → home Z (→ home XY if enabled) → set top & bottom LED
   brightness → move to camera centre position.
3. Opens the **USB overview camera** (`gocv.OpenVideoCapture(0)`) and applies settings based on
   the configured camera type (`"camera": 4` → resolution 3840×2160, manual exposure/focus/white
   balance; types 2/3 → 3264×2448; else 1920×1080).
4. Warm-up: reads `frame_count` frames and keeps the last one (auto-exposure stabilization).
5. Post-processing per camera type: optional **gamma correction** (LUT), **crop**
   (`frame_crop4 = [y1, y2, x1, x2]`), and **180° flip**.
6. Saves `ws_raw.jpg` (debug, before crop), `ws_slot1.jpg` and `ws.jpg` into the INPUT folder.
7. Cleanup: LEDs back to safe values → stage parked at slide centre → joystick resumed.

### 4.6 GUI Layout (Fyne)

- Window: **"Live Control"**, 700×450, split 50/50:
  - **Left** — header (status + message), live preview canvas, one Connect/Disconnect button
    (auto-connects on startup).
  - **Right** — scrollable microscope panel: Connect Microscope, Capture, Home,
    Coarse Focus / Fine Focus, Relative Movement (step entry + 6 direction buttons),
    Absolute Position (X/Y/Z entries + Go To buttons), Get Position.
- All long-running work (serial moves, focus sweeps, camera connect) runs in goroutines; results
  come back to the UI thread through `fyne.Do(...)`.

### 4.7 WebRTC Live Streaming — Media Pipeline (Pylon → H.264 → RTP)

The desktop app is also a **streaming server**: `app.Run()` starts an HTTP server on **:8080**
(`internal/server/httpserver.go`) that serves the doctor's page from `web/` and exposes the
WebSocket signaling endpoint `/ws`. A doctor on the same network watches the **same live feed in a
browser** and can drive the microscope remotely. Only **one doctor at a time** is allowed — the
session manager (`internal/session/manager.go`) rejects a second login with
*"another doctor is already connected"*.

Video path (`internal/streaming/`):

```
Pylon grab loop (BaslerSource)      30 fps target — extra frames dropped if the camera free-runs
   └─► raw frame: GRAY8 (Mono8) or RGBA (BGR8 camera)
        └─► swscale → YUV420P        FFmpeg libs, linked by cgo (h264encoder.go)
             └─► libx264 encode      preset=ultrafast, tune=zerolatency, 2 Mbps,
                                      keyframe every second (GOP = fps)
                  └─► H.264 access unit → Broadcaster → track.WriteSample()
                        └─► RTP packets (pion/webrtc — H.264 baseline 42e01f, 90 kHz clock)
                             └─► DTLS/SRTP → doctor's browser <video> element
```

- The encoder consumes the camera's padded rows **in place** (via `linesize`) — frame bytes are
  never copied into extra buffers.
- The Broadcaster starts **once per session** (`sync.Once`) when the first SDP offer arrives, and
  its context is cancelled when the browser disconnects.
- The track is a `TrackLocalStaticSample` (`streaming/config.go`): H.264, `packetization-mode=1`,
  profile `42e01f`, stream `microscope`, track `video`.

### 4.8 Signaling Flow (WebSocket `/ws`)

Everything is negotiated over **one JSON WebSocket connection**; the message struct is
`SignalMessage` (`server/signalconfig.go`). Sequence for one doctor session:

1. **Connect + auth** — the page opens `ws://<instrument>:8080/ws` and sends
   `{type:"auth", email, code}`. This must be the **first** message on the socket. The server
   validates the pair against the SQLite login database (`server/auth.go`, Section 4.10); a wrong
   email/code — or any other first message — is refused with `{type:"unauthorized"}` and the
   connection is closed before any signaling happens. On success the server replies
   `{type:"auth-ok"}` and only then does the browser leave the login screen and start negotiating
   video.
2. **Session claim + control hand-off** — the server calls `Sessions.Start(...)`. If a doctor is
   already connected it replies `{type:"error"}` and closes the connection. The fresh login is
   then handed control: the doctor receives `{type:"control-granted"}`, or
   `{type:"control-state", owner:"technician"}` if the instrument operator currently holds
   control — in that case the page stays video-only until control is released.
3. **Peer setup (server)** — creates a pion **PeerConnection** with an H.264 **send-only video
   track**, and registers `OnICECandidate` and `OnConnectionStateChange` callbacks.
4. **Offer** — the browser adds a **recvonly** video transceiver (the doctor's PC has no camera;
   without this the SDP offer has no video section and the server track is never negotiated),
   runs `createOffer()` and sends `{type:"offer", sdp}`.
5. **Answer** — the server runs `SetRemoteDescription` → `CreateAnswer` → `SetLocalDescription`,
   sends `{type:"answer", sdp}`, and on the **first** offer also starts the Broadcaster (4.7)
   feeding the track.
6. **ICE exchange** — both sides trickle candidates (`{type:"candidate", ...}`) over the same
   WebSocket as they are discovered (details in 4.9).
7. **Connected** — when ICE/DTLS completes, the server sends `{type:"connected"}`; the page status
   switches to *Microscope Connected* and H.264 frames start playing in the `<video>` element.
8. **Remote control** — buttons send `{type:"control", command, value}`. The server maps the
   command (`server/wscmds.go`) and runs it **in a goroutine** — a stage move blocks for seconds
   and must not stall the signaling read loop. A **busy guard** (`TryLock`) answers immediately
   with *"another command is still running"* if a command is already executing; the result comes
   back as `{type:"control-response", ok, message}`.

   | Command | Action | Value |
   |---|---|---|
   | `move-x` / `move-y` | Relative stage move | signed step (non-zero) |
   | `coarse-focus` / `fine-focus` | Autofocus sweep; reports the settled Z | — |
   | `home` | Home Z first, then home X/Y | — |
   | `capture-overview` | Whole-slide overview capture (Task 2) | — |
   | `gotopx-XY` | Click-to-move: absolute move so the clicked slide-map point lands under the objective (Section 4.11) | `x`, `y` — click position in ws.jpg pixels |
   | `position` | Read current X/Y — lets the UI place the stage marker on the slide map | — |

   Every successful command also echoes the stage's slide-map position back in the
   `control-response` (`x`, `y` in ws.jpg pixels, from the inverse calibration fit) so the marker
   on the map follows the stage.

   The serial link itself is opened by the **instrument operator** in the desktop GUI; if it is
   not connected, web commands fail with *"microscope is not connected on the instrument"*.
9. **Slide Map** — on connect (and again after every successful `capture-overview`) the browser
   sends `{type:"getImage"}`; the server reads the overview the instrument wrote
   (`INPUT_FOLDER`/`ws.jpg`) and replies `{type:"slide-image", ok, image}` where `image` is a
   `data:image/jpeg;base64,…` URL rendered directly in the Slide Map panel. Clicking anywhere on
   the map sends `gotopx-XY` with the click converted to natural-size image pixels, and the stage
   drives there through the pixel-to-stage calibration (setup: Section 4.11).
10. **Teardown** — the browser closing the page (or dropping the WebSocket) triggers
   `Sessions.Stop(...)`, closes the PeerConnection and cancels the streaming goroutine; the slot
   is free for the next doctor.

Full picture:

```
 Doctor's browser                          Instrument (Go desktop app)
 ─────────────────                         ───────────────────────────
 http://<ip>:8080  ───────────────────────► HTTP :8080 ──► serves web/ page
 ws://<ip>:8080/ws  ── auth(email, code) ─► session claim (one doctor max)
 RTCPeerConnection + recvonly transceiver
 offer (SDP) ─────────────────────────────► answer (SDP) + start Broadcaster
 candidate ◄────────────  same WS  ───────► candidate      (STUN srflx + host)
           ╲  DTLS / SRTP path established  ╱
 ◄═════════ H.264 over RTP (video) ════════  Pylon → x264 → track
 control {move-x, home, …} ───────────────► goroutine → serial → stage
 ◄───────────────────────────────────────── control-response
 getImage ────────────────────────────────► read INPUT/ws.jpg
 ◄───────────────────────────────────────── slide-image (base64 data URL)
```

Message protocol summary (all JSON, one WebSocket):

| `type` | Direction | Carries | Meaning |
|---|---|---|---|
| `auth` | browser → server | `email`, `code` | Login — first message, checked against the SQLite `remote_user` table (4.10) |
| `auth-ok` | server → browser | — | Credentials accepted — login page closes, negotiation starts |
| `unauthorized` | server → browser | `message` | Wrong email/code — socket is closed |
| `error` | server → browser | `sdp` (error text) | Session occupied / failure |
| `control-granted` | server → browser | — | Doctor holds control at login |
| `control-state` | server → browser | `owner`, `message` | Control is elsewhere (`technician` or doctor email) |
| `offer` | browser → server | `sdp` | SDP offer (recvonly video) |
| `answer` | server → browser | `sdp` | SDP answer |
| `candidate` | both ways | `candidate` | Trickle ICE candidate |
| `connected` | server → browser | — | Media path up — video starts |
| `control` | browser → server | `command`, `value` or `x`, `y` | Remote microscope command |
| `control-response` | server → browser | `ok`, `message`, `x`, `y` | Command result + stage's slide-map position |
| `getImage` | browser → server | — | Request current slide overview |
| `slide-image` | server → browser | `ok`, `message`, `image` | Overview as base64 data URL |

### 4.9 ICE / Connectivity Flow

- **STUN on both ends**: the server configuration (`PeerConfiguration()` in
  `streaming/config.go`) and the browser (`iceServers` in `web/js/webrtc.js`) both use
  `stun:stun.l.google.com:19302`. Each side gathers **host** candidates (local interfaces —
  the browser reports mDNS `.local` names) and **srflx** candidates (public `IP:port` learned
  from the STUN server).
- **Trickle ICE**: candidates are sent as soon as they are discovered, in both directions, over
  the signaling WebSocket.
- **Ordering**: the browser queues candidates that arrive **before** the answer is applied
  (`pendingCandidates` array) and flushes them right after `setRemoteDescription`; on the Go
  side pion buffers remote candidates until the remote description exists, so no extra
  handling is needed there.
- **Path selection**: on the same LAN the peers almost always pair **host ↔ host** and connect
  directly; across NATs the srflx candidates are used. **No TURN server is configured** — a
  doctor behind a symmetric NAT would need one (e.g. coturn) added to `ICEServers` / `iceServers`.
- **Security**: once a path is picked, pion completes the **DTLS handshake** and all media flows
  as **SRTP**; the `connected` message is only sent after
  `PeerConnectionStateConnected` is reached.

### 4.10 Login Authentication (SQLite)

The doctor's login is stored in a small **SQLite** database managed by `internal/db_store/`,
using the pure-Go driver `modernc.org/sqlite` — no CGO and no system SQLite package required.

**Database & schema** — `internal/data/microscope.db` (relative to the folder the app is run
from). On every startup `app.Run()` calls `dbstore.Connect()` → `dbstore.CreateTables()`, which
create the file and the table automatically when missing:

```sql
CREATE TABLE IF NOT EXISTS remote_user (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    email TEXT NOT NULL UNIQUE,
    access_code TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
```

**How it works** (`internal/server/auth.go` + step 1 in Section 4.8):

1. The browser sends `{type:"auth", email, code}` as the first WebSocket message. The server
   reads the stored login (`dbstore.GetRemoteUser()` — the single `remote_user` row) and compares
   email and code exactly (case-sensitive). It is one shared credential pair, not a per-user
   account system.
2. The row is re-read on **every login attempt** — changing it takes effect on the next login,
   no app restart needed.
3. A wrong pair (or any first message that is not `auth`) gets `{type:"unauthorized"}` and the
   WebSocket is closed — no video is ever negotiated for an unauthenticated socket.
4. On success the server sends `{type:"auth-ok"}`; `web/js/webrtc.js` waits for it before creating
   the `RTCPeerConnection`, and `index.html` only dismisses the login overlay then. Login errors
   are shown inside the login card.
5. If the database cannot be opened or the `remote_user` table is empty, **every** login fails
   with *"credentials unavailable"* — run the app from the project root (the DB path is
   relative: `internal/data/microscope.db`) and insert the login row as shown below.

**Setting / changing the credentials** — with the `sqlite3` CLI (install with
`sudo apt install sqlite3` if missing; can be done any time, even while the app runs):

```bash
sqlite3 internal/data/microscope.db
```

```sql
-- first-time setup (the app creates the DB and table, but not the login row):
INSERT INTO remote_user (email, access_code) VALUES ('rutvik@medprimetech.com', '123456');

-- change the access code (this is the value the browser sends as `code`):
UPDATE remote_user SET access_code = 'newcode' WHERE email = 'rutvik@medprimetech.com';

-- replace the login with a different doctor:
DELETE FROM remote_user;
INSERT INTO remote_user (email, access_code) VALUES ('doctor@hospital.com', '654321');
```

The helpers in `internal/db_store/remote_user.go` (`AddRemoteUser`, `GetRemoteUser`,
`UpdateAccessCode`, `DeleteRemoteUser`) wrap these statements for future GUI / tooling use.

The login is a plain-text comparison over unencrypted HTTP/WS on port 8080 — intended for a
trusted hospital LAN; add a reverse proxy with TLS if it must be exposed further.

### 4.11 Pixel-to-Stage Calibration (Click-to-Move on the Slide Map)

Clicking anywhere on the Slide Map (`ws.jpg`) drives the stage so the clicked point lands under
the objective. The browser only knows **image pixels**; the mapping to **motor steps** comes from
a per-axis linear calibration stored in `INPUT/data_move.json`:

```json
"pixel_stage_calibration": {
    "note": "pixel-to-stage calibration for click-to-move on ws.jpg. Pixel arrays are raw ws.jpg pixel coordinates (same space the UI clicks arrive in). Calibrate per unit.",
    "pixel_x":  [490,    1693,    1695,    540],
    "pixel_y":  [263,    199,     644,     623],
    "stage_x":  [25232,  101523,  101881,  27986],
    "stage_y":  [66222,  62492,   90710,   89218]
}
```

The four arrays are **parallel**: index `i` of `pixel_x`/`pixel_y` and index `i` of
`stage_x`/`stage_y` describe the same physical point (its pixel position on `ws.jpg` and the
stage X/Y that puts it under the objective).

**How it is used** (`internal/microscope/pixel_calibration.go`):

- On every click the server fits a straight line per axis, `stage = slope × pixel + intercept`
  (least squares, `bestFit`), requiring **at least 2 points** per axis.
- `ConvertPXtoUM` applies the X and Y fits and issues an absolute `goto x… y…` — the response
  reports the stage coordinates it moved to.
- The inverse fit (`PixelPosition`) converts the current stage position **back** to ws.jpg pixels;
  that is what positions the stage marker on the map after every command.
- The fit is recomputed on each click, so edits to `data_move.json` apply without restarting
  anything — just reload the browser page.

**Calibrating a unit (setup procedure):**

1. Capture an overview first (`ws.jpg`) — calibration points are measured **on this exact image**.
   Recalibrate whenever the overview camera setup changes (position, zoom, `frame_crop`,
   flip, or the camera itself in `task2`).
2. Pick **3–4 well-spread features** on the slide (the four corners plus a centre point works
   well). More, widely separated points = a more accurate fit.
3. For each feature:
   - Move the stage (arrow buttons / Go To) until the feature sits centred under the objective —
     run **Fine Focus** first so the feature is crisp and easy to centre.
   - Press **Get Position** and note the stage **X** and **Y** (motor steps).
   - Note the feature's pixel coordinates on the overview — measured in **raw ws.jpg pixels**
     (top-left origin, natural image size, not the on-screen display size).
4. Fill the four arrays in `pixel_stage_calibration` — calibration point *i* uses the same index
   in all four arrays — and save `data_move.json`.
5. Reload the browser page and verify: click a feature and confirm the objective lands on it;
   the stage marker should sit on the clicked point after every move.

**If calibration is wrong or missing:**

| Symptom | Cause / fix |
|---|---|
| *"gotopx-XY needs pixel coordinates"* | Click arrived without X/Y — use the latest `web/js/controls.js` |
| *"X calibration: at least 2 points are required"* | Fewer than 2 entries in the arrays |
| *"cannot calculate slope: all X values are identical"* | All calibration pixels share one coordinate — spread the points out |
| Clicks move the stage the wrong way / to odd positions | Points not measured on the current `ws.jpg` (recapture changed the image) — recalibrate |

Calibration is **per unit and per overview camera** — the shipped numbers are a working example
from one instrument, not defaults.

---

## 5. Technologies & Libraries Used

### 5.1 Go libraries (from `go.mod`)

| Library | Version | Purpose |
|---|---|---|
| [`fyne.io/fyne/v2`](https://fyne.io) | v2.8.2 | Cross-platform GUI toolkit (windows, buttons, canvas image preview) |
| [`go.bug.st/serial`](https://github.com/bugst/go-serial) | v1.8.0 | Serial port communication with the microscope controller |
| [`gocv.io/x/gocv`](https://gocv.io) | v0.31.0 | OpenCV 4 bindings for Go — autofocus scoring, overview capture, image saving |
| [`github.com/pion/webrtc/v4`](https://github.com/pion/webrtc) | v4.2.27 | Pure-Go WebRTC stack — PeerConnection, SDP, ICE, DTLS/SRTP and the RTP video track that streams the microscope feed to the browser |
| [`github.com/gorilla/websocket`](https://github.com/gorilla/websocket) | v1.5.3 | WebSocket server for signaling and remote control over `/ws` |
| [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) | v1.64.0 | Pure-Go SQLite driver for the doctor login database (`internal/data/microscope.db`, Section 4.10) |

Everything else in `go.mod` (GLFW, OpenGL bindings, i18n, etc.) is pulled in **indirectly** by
Fyne and GoCV — you never install those manually.

### 5.2 External (non-Go) dependencies — REQUIRED on the PC

| Dependency | Why it is needed |
|---|---|
| **Basler Pylon SDK** (`/opt/pylon`) | The Basler camera driver/C API. Linked directly by cgo — the app will not build or run without it. |
| **OpenCV 4** (system library, `libopencv-dev`) | Required by GoCV (autofocus + capture). On this PC: OpenCV **4.6.0**. |
| **FFmpeg dev libraries** (`libavcodec`, `libswscale`, `libavutil` — package `libffmpeg-dev`) + **libx264** | H.264 encoding of the WebRTC live stream (`internal/streaming/h264encoder.go`), linked directly by cgo (`-lavcodec -lswscale -lavutil`). On this PC: FFmpeg **6.1.1**. The app will not build without them. |
| **GCC / build-essential** | cgo compiles the C glue for Pylon and OpenCV during `go build`. |
| **X11 / OpenGL dev packages** | Compile-time requirements of Fyne (GL window rendering). |
| **Linux `dialout` group membership** | Permission to open `/dev/ttyACM0` (serial microscope). |

---

## 6. Installation Guide (First Time)

This section has two parts: **(A)** what is **already available on this PC**, and **(B)** what you
would need to install on a **fresh PC**.

### 6. A) Status on THIS PC (verified — nothing to install)

| Component | Status on this PC |
|---|---|
| Ubuntu 24.04, GCC 13.3.0 | ✅ Installed |
| Go **1.26.4** | ✅ Installed (`go version`) |
| Basler **Pylon SDK** | ✅ Installed at `/opt/pylon` |
| OpenCV **4.6.0** | ✅ Installed (visible via `pkg-config --modversion opencv4`) |
| FFmpeg dev libs (`libavcodec` / `libswscale` / `libavutil`) + libx264 | ✅ Installed — FFmpeg **6.1.1** (needed by the WebRTC H.264 encoder) |
| Fyne build deps (`libgl1-mesa-dev`, `libx11-dev`, `libxcursor-dev`, `libxrandr-dev`, `libxinerama-dev`, `libxi-dev`, `libxxf86vm-dev`, `xorg-dev`) | ✅ All installed |
| Serial permission — user `medprime` in `dialout` group | ✅ Yes |
| Go module cache (fyne, gocv, serial + indirect deps) | ✅ Already downloaded in `~/go/pkg/mod` — **no internet needed** to build |

**So on this PC you can build and run immediately:**

```bash
cd ~/Desktop/"Live Control Demo Files"/live-control
go run ./cmd          # compile + run
# or build once and use the binary:
go build -o livecontrol ./cmd && ./livecontrol
```

> If the PC was freshly reinstalled or `~/go/pkg/mod` was cleared, run `go mod download` once
> (needs internet) to re-fetch the Go libraries.

### 6. B) Fresh PC — full install steps (Ubuntu 22.04 / 24.04)

**Step 1 — System packages + compiler:**
```bash
sudo apt update
sudo apt install -y build-essential pkg-config git wget
```

**Step 2 — X11/OpenGL dev libraries (needed by Fyne):**
```bash
sudo apt install -y libgl1-mesa-dev libx11-dev libxcursor-dev \
    libxrandr-dev libxinerama-dev libxi-dev libxxf86vm-dev xorg-dev
```

**Step 3 — OpenCV (needed by GoCV):**
```bash
sudo apt install -y libopencv-dev
```
> This project uses gocv **v0.31.0**, which pairs with **OpenCV 4.6.x** (the version Ubuntu 24.04
> ships). If your distribution provides a much newer OpenCV and the build fails, install
> OpenCV 4.6.0 from source, or adjust the gocv version to match.

**Step 4 — Basler Pylon SDK:**
1. Download the **pylon Camera Software Suite for Linux x86_64** from the Basler website
   (https://www.baslerweb.com/en/downloads/ — *pylon Linux* installer, `.tar.gz` or `.deb`).
2. Install it so that it lives at **`/opt/pylon`** (the default target, and the exact path the
   cgo flags expect):
   ```bash
   # for the .tar.gz package:
   tar -xzf pylon_*.tar.gz -C /tmp
   sudo /tmp/pylon*/setup-usb.sh     # USB cameras: install udev rules
   # for the .deb package:
   sudo apt install ./pylon_*.deb
   ```
3. Verify: `ls /opt/pylon/include/pylonc/PylonC.h` must exist.

**Step 5 — Go (1.26 or newer):**
```bash
# easiest way (installs latest Go):
sudo apt install -y golang-go
# or download from https://go.dev/dl/ and follow its install instructions
```

**Step 6 — Download the project's Go libraries** (from the project folder, needs internet once):
```bash
cd live-control
go mod download
```

**Step 7 — Serial port permission** (log out & back in afterwards):
```bash
sudo usermod -aG dialout $USER
```

**Step 8 — Build & run:**
```bash
go run ./cmd
```

---

## 7. Configuration — `INPUT/data_move.json`

The whole machine is configured through one JSON file. Key sections:

| Section | Fields | Used by |
|---|---|---|
| `task2` | `camera` (1–4 selects camera type/settings profile), `image_resolution`, `brightness_value`, `exposure_value`, `white_balance`, `focus_value`, `gamma`, `frame_count` (warm-up frames), `frame_crop1..4` (`[y1, y2, x1, x2]` per camera type), `enable_xyhome` | Overview capture |
| `LED` | `topled: [type, brightness]`, `bottom_mainLED: [type, brightness]` | Overview capture / stage prep |
| `focus` | `Z` (top of coarse sweep window), `lowerZ` (bottom) — in motor steps. **Calibrate per device.** | Coarse autofocus |
| `position` | `slideCentre [x, y]`, `cameraCentre_0 [x, y, z]` | Overview capture park/prep positions |
| `pixel_stage_calibration` | `pixel_x`, `pixel_y`, `stage_x`, `stage_y` — parallel arrays of paired points | Click-to-move on the Slide Map (**calibrate per unit** — Section 4.11) |
| `cam2` | Camera calibration matrix `mtx` + distortion `dist` (kept for future undistortion) | Reserved |

Login credentials live in the SQLite database at `internal/data/microscope.db`
(Section 4.10) — not in this config folder.

**Outputs written into the same folder:** `ws.jpg`, `ws_slot1.jpg` (final overview image),
`ws_raw.jpg` (debug frame before crop).

> You can point the app at a different config folder with the environment variable
> `INPUT_FOLDER=/path/to/folder` (default: `INPUT/` relative to where the app runs).

---

## 8. Running the Application

**On the machine directly (display attached):**
```bash
cd live-control
go run ./cmd
```
or use the pre-built binary: `./livecontrol`.

**Startup behaviour:** the app opens and automatically connects the Basler camera and starts the
live feed. Use **Connect Microscope** on the right panel to open the serial link to the stage.

**Remote access from a browser:** the web server on **:8080** starts automatically with the app.
On the doctor's PC (same network) open `http://<instrument-ip>:8080`, log in with the email +
access code stored in the login database (Section 4.10), and the live feed appears over WebRTC — the
on-page buttons move the stage, autofocus, home and capture the overview remotely, and clicking
the Slide Map moves the stage to that point (flow details: Sections 4.7–4.11).

---

## 9. Troubleshooting

| Problem | Likely cause / fix |
|---|---|
| `no Basler camera detected` | Camera not connected / not powered; or Pylon SDK missing. Check with Basler's `pylonviewer` tool if available. |
| Build error: `pylonc/PylonC.h: No such file` | Pylon SDK not installed at `/opt/pylon`, or wrong path in the `#cgo` flags in `internal/camera/basler/*.go`. |
| Build error about `opencv` / undefined gocv symbols | `libopencv-dev` not installed, or OpenCV version doesn't match gocv v0.31.0 (needs 4.6.x). |
| `serial connection failed: permission denied` | Your user is not in the `dialout` group → `sudo usermod -aG dialout $USER`, then log out/in. |
| `microscope hello failed` / no response | Controller board off, wrong port (`/dev/ttyACM0` is hard-coded in `internal/microscope/serialcam.go`), or another program holds the port. |
| Blank window / GUI won't start over SSH | Run through `./run.sh` (sets `DISPLAY=:1`) or run on the machine's own session. |
| Overview capture saves a black image | USB overview camera index busy or exposure too low — increase `frame_count` warm-up frames / `brightness_value` in `data_move.json`. |
| Every login fails with *"credentials unavailable"* | `internal/data/microscope.db` missing / unreadable, app not started from the project root (relative DB path), or the `remote_user` table is empty — insert the login row (Section 4.10). |
| Every login fails with *"invalid username or access code"* | Credentials don't match the `remote_user` row — check spelling and capitalization (Section 4.10). |
| Click-to-move errors about the calibration fit | `pixel_stage_calibration` in `data_move.json` has too few / collinear points — recalibrate (Section 4.11). |
| Clicks land the objective in the wrong place | Calibration points were measured on an older overview image — recalibrate on the current `ws.jpg` (Section 4.11