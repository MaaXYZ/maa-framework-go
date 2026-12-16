package maa

import (
	"errors"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

// ConfigInitOption initializes the toolkit option file under userPath. If
// <userPath>/config/maa_option.json does not exist, it is created from
// defaultJson; when the file already exists, defaultJson is ignored.
// defaultJson must be a valid JSON object whose keys are all optional:
// logging, save_draw, save_on_error, stdout_level, and draw_quality. The
// loaded options are applied to the global framework configuration,
// including the log directory <userPath>/debug when logging is enabled.
// An error is returned when defaultJson is not valid JSON or does not
// match the option schema, or when the file cannot be written or loaded.
func ConfigInitOption(userPath, defaultJson string) error {
	if !native.MaaToolkitConfigInitOption(userPath, defaultJson) {
		return errors.New("failed to init toolkit config option")
	}
	return nil
}
