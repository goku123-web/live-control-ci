
const loginForm = document.getElementById("loginForm");

const loginOverlay = document.getElementById("loginOverlay");
const microscopeApp = document.getElementById("microscopeApp");

const navSession = document.getElementById("navSession");
const topNav = document.getElementById("topNav");

const loginError = document.getElementById("loginError");

const doctorEmail = document.getElementById("doctorEmail");

const disconnectBtn = document.getElementById("disconnectBtn");

const video = document.getElementById("video");


/* Access-code entry: six one-digit boxes that behave like an OTP
   field — auto-advance on digit, backspace hops to the previous
   box, pasting a code fills every box. The joined value lands in
   the hidden #code input the form submits. */

const otpBoxes = document.querySelectorAll(".otp-box");
const codeField = document.getElementById("code");

function syncOtp() {
    codeField.value = Array.from(otpBoxes)
        .map(box => box.value)
        .join("");
}

otpBoxes.forEach((box, index) => {

    box.addEventListener("input", () => {
        // Keep only the last digit typed
        box.value = box.value.replace(/\D/g, "").slice(-1);
        syncOtp();

        if (box.value && index < otpBoxes.length - 1) {
            otpBoxes[index + 1].focus();
        }
    });

    box.addEventListener("keydown", (event) => {

        if (event.key === "Backspace" && !box.value && index > 0) {
            otpBoxes[index - 1].focus();
            otpBoxes[index - 1].value = "";
            syncOtp();
            event.preventDefault();
        }

        if (event.key === "ArrowLeft" && index > 0) {
            otpBoxes[index - 1].focus();
        }

        if (event.key === "ArrowRight" && index < otpBoxes.length - 1) {
            otpBoxes[index + 1].focus();
        }
    });

    box.addEventListener("paste", (event) => {
        event.preventDefault();

        const digits = (event.clipboardData.getData("text") || "")
            .replace(/\D/g, "")
            .slice(0, otpBoxes.length);

        digits.split("").forEach((digit, i) => {
            otpBoxes[i].value = digit;
        });

        syncOtp();
        otpBoxes[Math.min(digits.length, otpBoxes.length - 1)].focus();
    });
});


/* ---- Microscope app UI ---- */
/* Session timer: counts up while connected, resets on disconnect */

const sessionTimer = document.getElementById("sessionTimer");

let sessionInterval = null;

function startSessionTimer() {

    stopSessionTimer();

    const startedAt = Date.now();

    sessionInterval = setInterval(() => {

        const elapsed = Math.floor((Date.now() - startedAt) / 1000);

        const minutes = String(Math.floor(elapsed / 60))
            .padStart(2, "0");

        const seconds = String(elapsed % 60).padStart(2, "0");

        sessionTimer.textContent = minutes + ":" + seconds;

    }, 1000);

}

function stopSessionTimer() {

    clearInterval(sessionInterval);
    sessionInterval = null;

    sessionTimer.textContent = "00:00";

}


/* Transient toast over the video */

const videoToast = document.getElementById("videoToast");

let videoToastTimeout = null;

function showVideoToast(text, milliseconds) {

    videoToast.textContent = text;
    videoToast.hidden = false;

    clearTimeout(videoToastTimeout);

    videoToastTimeout = setTimeout(() => {
        videoToast.hidden = true;
    }, milliseconds || 2500);

}


/* Frame download: saves the current live video frame as a clean
   PNG at the stream's native resolution, with no overlays burned
   in. Client-side only; nothing is sent to the instrument. */

const downloadFrameBtn = document.getElementById("downloadFrameBtn");

downloadFrameBtn.addEventListener("click", function () {

    if (!video.videoWidth || !video.videoHeight) {
        showVideoToast("No live frame to download yet");
        return;
    }

    const canvas = document.createElement("canvas");
    canvas.width = video.videoWidth;
    canvas.height = video.videoHeight;

    const ctx = canvas.getContext("2d");

    ctx.drawImage(video, 0, 0, canvas.width, canvas.height);

    // Filename carries the capture time
    const now = new Date();

    const pad2 = function (n) {
        return String(n).padStart(2, "0");
    };

    const stamp = Math.floor(now.getTime() / 1000);

    const link = document.createElement("a");

    link.download = "micalys-" + stamp + ".png";
    link.href = canvas.toDataURL("image/png");
    link.click();

    showVideoToast("Frame downloaded");
});

/* Slide request/revoke: one toggle button — the request opens a
   take-control modal on the Fyne side over the WebSocket, the
   revoke closes it again */

const requestSlideBtn = document.getElementById("requestSlideBtn");

const slideRequestLabel =
    requestSlideBtn.querySelector('[data-state="request"]');
const slideRevokeLabel =
    requestSlideBtn.querySelector('[data-state="revoke"]');

let slideRequested = false;

/* setSlideButton flips the toggle button between its two states:
   filled "Request slide" and outlined "Revoke request". */
function setSlideButton(requested) {

    slideRequested = requested;

    slideRequestLabel.hidden = requested;
    slideRevokeLabel.hidden = !requested;

    requestSlideBtn.classList.toggle("request-btn", !requested);
    requestSlideBtn.classList.toggle("revoke-btn", requested);

}

requestSlideBtn.addEventListener("click", () => {

    if (slideRequested) {

        sendSocketMessage({
            type: "slide-revoke"
        });

        setSlideButton(false);

        return;

    }

    sendSocketMessage({
        type: "slide-request"
    });

    setSlideButton(true);

});


loginForm.addEventListener("submit", async function (event) {

    event.preventDefault();

    const email = document.getElementById("email").value.trim();
    const code = document.getElementById("code").value.trim();

    if (!email || !code) {
        loginError.textContent = "Please enter email and access code.";
        return;
    }

    loginError.textContent = "";

    const connectBtn = loginForm.querySelector(".connect-btn");

    connectBtn.disabled = true;
    connectBtn.textContent = "Connecting...";

    // Initialize WebRTC connection. The login credentials travel
    // to the server as the first WebSocket message; the streaming
    // screen and microscope panel are only revealed when the
    // server accepts them ("Connected" status is set later, when
    // the server reports the peer connection is up).
    try {

        await connectWebRTC(email, code);

        doctorEmail.textContent = email;
        startSessionTimer();

        loginOverlay.classList.add("hidden");
        topNav.classList.remove("hidden");
        navSession.classList.remove("hidden");
        microscopeApp.classList.remove("hidden");

    } catch (error) {

        console.error("WebRTC connection error:", error);

        // Unauthorized or unreachable — stay on the login page.
        disconnectWebRTC();
        loginError.textContent =
            error.message || "Connection failed";

    } finally {

        connectBtn.disabled = false;
        connectBtn.textContent = "Connect";

    }

});


/* endDoctorSession is the one routine that returns the page to
   the login state — used by the Disconnect button and by the
   server's session-ended message (Revoke / Disconnect from the
   lab side). */

function endDoctorSession(reason) {

    disconnectWebRTC();

    microscopeApp.classList.add("hidden");
    loginOverlay.classList.remove("hidden");
    topNav.classList.add("hidden");
    navSession.classList.add("hidden");
    stopSessionTimer();

    // reset() clears the OTP boxes too; sync so #code follows suit
    loginForm.reset();
    syncOtp();

    // Slide request state does not carry across sessions
    setSlideButton(false);

    doctorEmail.textContent = "";

    if (reason) {
        loginError.textContent = reason;
    }

}

disconnectBtn.addEventListener("click", function () {
    endDoctorSession();
});
