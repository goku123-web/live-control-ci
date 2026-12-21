
const controlButtons = document.querySelectorAll("[data-command]");

const stepInput = document.getElementById("stepSize");
const controlStatus = document.getElementById("controlStatus");
const controlOverlay = document.getElementById("controlOverlay");
const controlOverlayText = document.getElementById("controlOverlayText");

let hasControl = false;

const slideMapImage = document.getElementById("slideMapImage");
const slideMapEmpty = document.getElementById("slideMapEmpty");
const slideMapMarker = document.getElementById("slideMapMarker");

function setControlStatus(text, isError) {

    if (!controlStatus) return;

    controlStatus.textContent = text;

    controlStatus.classList.toggle("error", Boolean(isError));

}

function setControlOverlay(text) {

    if (!controlOverlay) return;

    if (!text) {
        controlOverlay.hidden = true;
        return;
    }

    controlOverlayText.textContent = text;
    controlOverlay.hidden = false;
}

function setControlsEnabled(enabled) {

    controlButtons.forEach(button => {
        button.disabled = !enabled;
    });

    if (stepInput) {
        stepInput.disabled = !enabled;
    }
}

// Ownership updates pushed by the server: the doctor gets control
// at login, loses it when the technician takes over.
function onControlState(message) {

    if (message.type === "control-granted") {

        hasControl = true;
        setControlsEnabled(true);
        setControlOverlay(null);
        setControlStatus(message.message || "You have microscope control");

        return;
    }

    if (message.type === "control-state") {

        hasControl = false;
        setControlsEnabled(false);
        setControlOverlay("Control is with the technician — view only");

        return;
    }

    // control-lost
    hasControl = false;
    setControlsEnabled(false);
    setControlOverlay(
        message.message || "Control taken by technician"
    );

    setControlStatus(
        message.message || "Control taken by technician",
        true
    );
}

// Feedback for a previously sent command, called from the
// WebSocket message handler in webrtc.js. Successful responses
// carry the stage's slide-map position (x/y), which moves the
// red marker box.
function onControlResponse(message) {

    if (message.ok &&
        typeof message.x === "number" &&
        typeof message.y === "number") {

        positionSlideMarker(message.x, message.y);
    }

    if (message.ok) {

        setControlStatus(
            message.command + ": " + (message.message || "done")
        );

        return;
    }

    setControlStatus(
        message.command + " failed: " + (message.message || "unknown error"),
        true
    );

}

// Active camera pushed by the server: after login and after every
// switch. Message carries the camera name ("basler"/"webcam").
function onCameraState(message) {

    const isWebcam = message.message === "webcam";

    setControlStatus(
        isWebcam ? "Viewing: overview camera" : "Viewing: microscope camera"
    );

}

// Slide overview delivered from the server in response to a
// "getImage" request (see webrtc.js). Called from the WebSocket
// message handler; the image arrives as a data URL.
function onSlideImage(message) {

    if (!slideMapImage) return;

    if (message.ok && message.image) {

        slideMapImage.src = message.image;
        slideMapImage.hidden = false;

        if (slideMapEmpty) {
            slideMapEmpty.hidden = true;
        }

        return;
    }

    slideMapImage.hidden = true;
    slideMapImage.removeAttribute("src");

    hideSlideMarker();

    if (slideMapEmpty) {
        slideMapEmpty.hidden = false;
        slideMapEmpty.textContent =
            message.message || "No slide image yet";
    }

}

// Stage marker on the slide map. Placed in percentages of the
// image box so it tracks the panel Position.
function positionSlideMarker(px, py) {

    if (!slideMapMarker || !slideMapImage) return;
    if (slideMapImage.hidden || !slideMapImage.naturalWidth) return;

    if (px < 0 || py < 0 ||
        px > slideMapImage.naturalWidth ||
        py > slideMapImage.naturalHeight) {
        slideMapMarker.hidden = true;
        return;
    }

    slideMapMarker.style.left =
        (px / slideMapImage.naturalWidth) * 100 + "%";

    slideMapMarker.style.top =
        (py / slideMapImage.naturalHeight) * 100 + "%";

    slideMapMarker.hidden = false;

}

function hideSlideMarker() {

    if (slideMapMarker) {
        slideMapMarker.hidden = true;
    }

}

// Ask where the stage currently sits so the marker can be drawn
// on a freshly loaded overview.
function requestStagePosition() {

    if (!hasControl) return;

    if (typeof sendMicroscopeCommand === "function") {
        sendMicroscopeCommand("position");
    }

}

// // Each new overview lands -> re-place the marker on it.
slideMapImage.addEventListener("load", requestStagePosition);

// Click-to-move: a click anywhere on the overview moves the stage
// so the clicked point lands under the objective. Coordinates go
// out in image pixels (natural size), not displayed size.
slideMapImage.addEventListener("click", function (event) {

    if (!hasControl) {

        setControlStatus("Control is with the technician", true);
        return;
    }

    if (slideMapImage.hidden || !slideMapImage.naturalWidth) return;

    const rect = slideMapImage.getBoundingClientRect();

    const px =
        (event.clientX - rect.left) / rect.width *
        slideMapImage.naturalWidth;

    const py =
        (event.clientY - rect.top) / rect.height *
        slideMapImage.naturalHeight;

    sendMicroscopeCommand("gotopx-XY", null, px, py);

    setControlStatus("moving to clicked position...");

});

controlButtons.forEach(button => {

    button.addEventListener("click", function () {

        const command = this.dataset.command;

        // Movement buttons carry a +/- direction; the value sent
        // to the stage is the step size times that direction.
        // Other commands (focus, home) carry no value.
        const direction = Number(this.dataset.direction || 0);

        let value = null;

        if (direction !== 0) {

            const step = parseFloat(stepInput.value);

            if (!isFinite(step) || step <= 0) {

                setControlStatus(
                    "Enter a valid movement step first",
                    true
                );

                return;
            }

            value = step * direction;

        }

        sendMicroscopeCommand(command, value);

        setControlStatus(command + " sent...");

    });

});


/* Keyboard stage/lens control: the arrow keys move the stage
   (X/Y) and W/S move the lens (Z), mirroring the D-pad and Z
   buttons — same commands, same Step value. */

const KEY_COMMANDS = {
    "ArrowUp": { command: "move-y", direction: -1, label: "stage up" },
    "ArrowDown": { command: "move-y", direction: 1, label: "stage down" },
    "ArrowLeft": { command: "move-x", direction: -1, label: "stage left" },
    "ArrowRight": { command: "move-x", direction: 1, label: "stage right" },
    "w": { command: "move-z", direction: -1, label: "lens up" },
    "s": { command: "move-z", direction: 1, label: "lens down" }
};

// Named appContainer, not microscopeApp — app.js already owns that
// top-level name, and classic scripts share one global scope.
const appContainer = document.getElementById("microscopeApp");

document.addEventListener("keydown", function (event) {

    // Letters bind case-insensitively (W/w), arrows keep their name
    const key = event.key.length === 1
        ? event.key.toLowerCase()
        : event.key;

    const binding = KEY_COMMANDS[key];

    if (!binding) {
        return;
    }

    // Never steal keystrokes from a field (step box, login form)
    const target = event.target;

    if (target.tagName === "INPUT" ||
        target.tagName === "TEXTAREA" ||
        target.isContentEditable) {
        return;
    }

    // Only while the microscope app is on screen
    if (!appContainer || appContainer.classList.contains("hidden")) {
        return;
    }

    // The arrow keys belong to the stage while the app is open —
    // keep them from scrolling the page.
    event.preventDefault();

    // Holding a key auto-repeats; one command per press, matching
    // the server's one-command-at-a-time design.
    if (event.repeat) {
        return;
    }

    if (!hasControl) {
        setControlStatus("Control is with the technician", true);
        return;
    }

    const step = parseFloat(stepInput.value);

    if (!isFinite(step) || step <= 0) {
        setControlStatus(
            "Enter a valid movement step first",
            true
        );

        return;
    }

    sendMicroscopeCommand(binding.command, step * binding.direction);

    setControlStatus("Keyboard: " + binding.label + " sent...");

});
