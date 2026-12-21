package microscope

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Configuration structures

type Task2Config struct {
	EnableXYHome    int     `json:"enable_xyhome"`
	Brightness      float64 `json:"brightness_value"`
	Exposure        float64 `json:"exposure_value"`
	WhiteBalance    float64 `json:"white_balance"`
	Camera          int     `json:"camera"`
	FrameCrop1      []int   `json:"frame_crop1"`
	FrameCrop2      []int   `json:"frame_crop2"`
	FrameCrop3      []int   `json:"frame_crop3"`
	FrameCrop4      []int   `json:"frame_crop4"`
	Gamma           float64 `json:"gamma"`
	FocusValue      float64 `json:"focus_value"`
	ImageResolution []int   `json:"image_resolution"`
	FrameCount      int     `json:"frame_count"`
}

type PositionConfig struct {
	CameraCentre0 []float64 `json:"cameraCentre_0"`
	SlideCentre   []float64 `json:"slideCentre"`
}

type LEDConfig struct {
	TopLED        []int `json:"topled"`
	BottomMainLED []int `json:"bottom_mainLED"`
}

// FocusConfig is the absolute course-focus window from data_move.json.
type FocusConfig struct {
	TopZ   float64 `json:"Z"`
	LowerZ float64 `json:"lowerZ"`
}

type PixelStageConfig struct {
	PixelX []float64 `json:"pixel_x"`
	StageX []float64 `json:"stage_x"`
	PixelY []float64 `json:"pixel_y"`
	StageY []float64 `json:"stage_y"`
}

// type CameraConfig struct {
// 	MTX  [][]float64 `json:"mtx"`
// 	Dist []float64   `json:"dist"`
// }

type DataConfig struct {
	Position              PositionConfig   `json:"position"`
	Task2                 Task2Config      `json:"task2"`
	LED                   LEDConfig        `json:"LED"`
	PixelStageCalibration PixelStageConfig `json:"pixel_stage_calibration"`
	Focus                 FocusConfig      `json:"focus"`
	// Cam2      CameraConfig   `json:"cam2"`
}

// InputFolder: the bundled INPUT template; the INPUT_FOLDER env var
// overrides it (AppImage, deb and Windows launchers point it at a
// writable per-user copy of the template).
func InputFolder() string {
	if folder := os.Getenv("INPUT_FOLDER"); folder != "" {
		return folder
	}
	return "INPUT/"
}

// DataFilePath: runtime-written files go to DATA_FOLDER when set
// (AppImage), otherwise INPUT/ for local runs.
func DataFilePath(name string) string {
	if dir := os.Getenv("DATA_FOLDER"); dir != "" {
		return filepath.Join(dir, name)
	}
	return filepath.Join(InputFolder(), name)
}

// loadConfig reads and parses data_move.json - the one loader every
// feature goes through.
func loadConfig() (DataConfig, error) {
	var data DataConfig

	content, err := os.ReadFile(filepath.Join(InputFolder(), "data_move.json"))
	if err != nil {
		return data, err
	}

	if err := json.Unmarshal(content, &data); err != nil {
		return data, err
	}

	return data, nil
}
