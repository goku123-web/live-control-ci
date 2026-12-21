
let peerConnection = null;
let ws = null;
let pendingCandidates = [];

// const WS_URL = `ws://${window.location.host}/ws`;

function hideStreamLoader() {
    document.getElementById("streamLoader").hidden = true;
}

function getWebSocketURL() {

    const protocol = location.protocol === "https:" ? "wss:" : "ws:";

    return `${protocol}//${location.host}/ws`;
}

async function connectWebRTC(email, code) {

    const video = document.getElementById("video");

    // Cover the video area until the first frame renders;
    // ICE negotiation and buffering can take a while.
    document.getElementById("streamLoader").hidden = false;

    // 1. Establish single WebSocket connection
    ws = new WebSocket(
        getWebSocketURL()
    );

    await new Promise((resolve, reject) => {

        ws.onopen = resolve;

        ws.onerror = () => {
            reject(new Error("WebSocket connection failed"));
        };

    });

    console.log("WebSocket connected");

    // 2. Authenticate first and wait for the server's verdict.
    // No session is negotiated until auth-ok arrives; the caller
    // only gets past this await when the credentials are valid.
    await new Promise((resolve, reject) => {

        ws.onmessage = function (event) {

            const message = JSON.parse(event.data);

            if (message.type === "auth-ok") {
                resolve();

            } else if (
                message.type === "control-granted" ||
                message.type === "control-state"
            ) {
                // Sent right after auth-ok, before the main
                // message handler below exists.
                if (typeof onControlState === "function") {
                    onControlState(message);
                }

            } else {
                reject(new Error(
                    message.message || "Unauthorized"
                ));
            }

        };

        ws.onclose = function () {
            reject(new Error(
                "Connection closed during login"
            ));
        };

        ws.send(JSON.stringify({
            type: "auth",
            email: email,
            code: code
        }));

    });

    console.log("Authenticated");

    // 3. Create PeerConnection
    peerConnection = new RTCPeerConnection({
        iceServers: [
            {
                urls: "stun:stun.l.google.com:19302"
            },

            {
                urls: [
                    "turn:global.relay.metered.ca:80",
                    "turn:global.relay.metered.ca:80?transport=tcp"
                ],
                username: "0deb3a587e19ca6bf987a360",
                credential: "BIQuflduPfUz8LNC"
            }
        ]
    });

    // The browser has no camera to offer; without this recvonly
    // transceiver the offer contains no video section and the
    // server's H.264 track is never negotiated.
    peerConnection.addTransceiver("video", {
        direction: "recvonly"
    });

    // 4. Receive microscope video
    peerConnection.ontrack = function (event) {

        video.srcObject = event.streams[0];

        // "playing" fires once frames are actually rendering —
        // the negotiation is done, so drop the loading overlay.
        video.addEventListener("playing", hideStreamLoader, {
            once: true
        });

        video.play().catch(console.error);

    };

    // 5. Send local ICE candidates through SAME WebSocket
    peerConnection.onicecandidate = function (event) {

        if (event.candidate) {

            sendSocketMessage({
                type: "candidate",
                candidate: event.candidate
            });

        }

    };

    // 6. Handle all incoming WebSocket messages
    ws.onmessage = async function (event) {

        const message = JSON.parse(event.data);

        switch (message.type) {

            case "answer":

                await peerConnection.setRemoteDescription({
                    type: "answer",
                    sdp: message.sdp
                });

                // Apply candidates that arrived before the answer.
                for (const candidate of pendingCandidates) {

                    await peerConnection.addIceCandidate(
                        new RTCIceCandidate(candidate)
                    );

                }

                pendingCandidates = [];

                break;

            case "candidate":

                if (!message.candidate) break;

                if (peerConnection.remoteDescription) {

                    await peerConnection.addIceCandidate(
                        new RTCIceCandidate(message.candidate)
                    );

                } else {

                    pendingCandidates.push(message.candidate);

                }

                break;

            case "connected":

                // LIVE badge is only shown while the stream is up
                document.getElementById("livePill")
                    .classList.remove("hidden");

                // Session is up — ask for the current slide
                // overview for the Slide Map panel.
                sendSocketMessage({
                    type: "getImage"
                });

                break;

            case "control-response":

                console.log("Control response:", message);

                if (typeof onControlResponse === "function") {
                    onControlResponse(message);
                }

                // A fresh overview just saved on the instrument —
                // pull the updated slide map.
                if (message.command === "capture-overview" &&
                    message.ok) {

                    sendSocketMessage({
                        type: "getImage"
                    });
                }

                break;

            case "control-granted":
            case "control-state":
            case "control-lost":

                if (typeof onControlState === "function") {
                    onControlState(message);
                }

                break;

            case "camera-state":

                if (typeof onCameraState === "function") {
                    onCameraState(message);
                }

                break;

            case "slide-image":

                if (typeof onSlideImage === "function") {
                    onSlideImage(message);
                }

                break;

            case "slide-request-closed":

                // The lab ended the request cycle without the doctor
                // revoking — the modal was closed (✕, outside tap or
                // Take Control). Restore the toggle to "Request
                // slide". app.js defines setSlideButton.
                if (typeof setSlideButton === "function") {
                    setSlideButton(false);
                }

                break;

            case "error":

                console.error("Server error:", message.sdp || message.message);

                document.getElementById("livePill")
                    .classList.add("hidden");

                break;

            case "unauthorized":

                console.error("Unauthorized:", message.message);

                document.getElementById("livePill")
                    .classList.add("hidden");

                // The server drops the socket right after this
                // message; stop negotiating a session.
                if (ws) ws.close();

                break;

            case "session-ended":

                // The lab ended the session (Revoke in Fyne) —
                // run the same routine as the Disconnect button,
                // which returns the page to the login screen.
                // app.js defines endDoctorSession.
                if (typeof endDoctorSession === "function") {
                    endDoctorSession(message.message ||
                        "Access ended by the technician");
                }

                break;

            default:

                console.log("Unknown message:", message);

        }

    };

    // 7. Create and send SDP offer
    const offer = await peerConnection.createOffer();

    await peerConnection.setLocalDescription(offer);

    sendSocketMessage({
        type: "offer",
        sdp: peerConnection.localDescription.sdp
    });

    console.log("SDP offer sent");

}


// Shared WebSocket sender
function sendSocketMessage(message) {

    if (ws && ws.readyState === WebSocket.OPEN) {

        ws.send(JSON.stringify(message));

    } else {

        console.error("WebSocket is not connected");

    }

}


// Microscope control sender. x/y are optional slide-map pixel
// coordinates, used by click-to-move ("gotopx-XY").
function sendMicroscopeCommand(command, value = null, x, y) {

    const message = {
        type: "control",
        command: command,
        value: value
    };

    if (typeof x === "number" && typeof y === "number") {
        message.x = x;
        message.y = y;
    }

    sendSocketMessage(message);

}


// Disconnect everything
function disconnectWebRTC() {

    if (peerConnection) {

        peerConnection.close();
        peerConnection = null;

    }

    if (ws) {

        ws.close();
        ws = null;

    }

    pendingCandidates = [];

    document.getElementById("video").srcObject = null;

    document.getElementById("livePill")
        .classList.add("hidden");

    console.log("Microscope disconnected");

}
