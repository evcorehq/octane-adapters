package csms

import "log/slog"

// LogCommand returns a CommandDone for an adapter: it logs the outcome of a
// command that outlived its control call.
func LogCommand(logger *slog.Logger) func(stationID, action string, err error) {
	return func(stationID, action string, err error) {
		logger.Info("command finished", "station", stationID,
			"action", action, "error", err)
	}
}
