package app

import (
	"fmt"
	"log"

	fyneapp "fyne.io/fyne/v2/app"

	"github.com/live-control/internal/camera/basler"
	"github.com/live-control/internal/camera/webcam"
	dbstore "github.com/live-control/internal/db_store"
	"github.com/live-control/internal/gui"
	"github.com/live-control/internal/gui/component"
	"github.com/live-control/internal/microscope"
	"github.com/live-control/internal/server"
	"github.com/live-control/internal/session"
	"github.com/live-control/internal/streaming"
)

func Run() error {

	// 1. Initialize Fyne application.
	myApp := fyneapp.New()

	// Pin the UI to the design's light theme — the desktop's
	// dark / light setting no longer changes how the app looks.
	myApp.Settings().SetTheme(component.NewLabTheme())

	// 2. Initialize Basler camera.
	camera, err := basler.New()

	if err != nil {
		return fmt.Errorf("camera initialization failed: %w", err)
	}

	defer func() {
		if err := camera.Close(); err != nil {
			log.Printf("Camera cleanup error: %v", err)
		}
	}()

	// 3. Initialize microscope controller.
	microscopeController := &microscope.Controller{}

	// 4. Initialize WebRTC API.
	webrtcAPI, err := streaming.NewWebRTCAPI()

	if err != nil {
		return fmt.Errorf("WebRTC initialization failed: %w", err)
	}

	// 5. Initialize session manager.
	sessionManager := session.NewManager()

	// 6. Initialize switchable camera + H264 streaming source.
	// Autofocus and the GUI feed keep the Basler; the webcam only
	// joins the live stream when the doctor switches to it.
	webcamCamera := webcam.NewFromEnv()

	defer func() {
		if err := webcamCamera.Close(); err != nil {
			log.Printf("Webcam cleanup error: %v", err)
		}
	}()

	switcher := streaming.NewSwitcher(camera, webcamCamera)

	source := streaming.NewCameraSource(switcher)

	broadcaster := streaming.NewBroadcaster(source, 30)

	// 7. Initialize HTTP + WebSocket server.
	appServer := &server.Server{
		API:         webrtcAPI,
		Sessions:    sessionManager,
		Broadcaster: broadcaster,
		Microscope:  microscopeController,
		Camera:      camera,
		Switcher:    switcher,
	}

	// 8. Initialize SQLite Database.
	err = dbstore.Connect()
	if err != nil {
		log.Fatal(err)
	}
	defer dbstore.DB.Close()

	err = dbstore.CreateTables()
	if err != nil {
		log.Fatal(err)
	}

	// 9. Start server in background.
	go func() {
		log.Println("WebRTC server starting on :8080")

		if err := appServer.Start(":8082"); err != nil {
			log.Printf("WebRTC server error: %v", err)
		}
	}()

	// 10. Create Fyne main window.
	mainWindow := gui.NewWindow(
		myApp,
		camera,
		microscopeController,
		sessionManager,
	)

	// 11. Display application.
	mainWindow.ShowAndRun()

	return nil
}
