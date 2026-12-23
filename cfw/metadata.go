package cfw

import (
	"errors"
	"log/slog"
	"os"

	"grout/cfw/muos"
	"grout/gamelist"
)

// esRestartFlag is watched by the EmulationStation frontend, which reloads its
// gamelists when it appears. The path is relative to the directory grout was
// launched from, which is where the frontend expects it.
const esRestartFlag = "./es_restart_request"

// scheduleESRestart asks the frontend to reload, so metadata just written shows
// up without the user restarting the device.
func scheduleESRestart() {
	file, err := os.Create(esRestartFlag)
	if err != nil {
		slog.Default().Debug("Unable to schedule ES restart", "error", err)
		return
	}
	file.Close()
}

// AddGroutToGamelist adds grout's launcher entry to the frontend's game list.
// Only the EmulationStation family has somewhere to put it.
func AddGroutToGamelist(c CFW) {
	f := Lookup(c)
	path, launcher := f.GroutGamelist(), f.GroutLauncherPath()
	if path == "" || launcher == "" {
		return
	}

	gamelist.AddGroutEntry(path, launcher)
	scheduleESRestart()
}

// FillGamesMetadata writes game metadata in the form the firmware reads.
func FillGamesMetadata(entries []gamelist.RomGameEntry) {
	logger := slog.Default()
	f := ActiveFirmware()

	switch f.Gamelist() {
	case GamelistEmulationStation:
		if err := gamelist.AddRomGamesToGamelist(entries, gamelist.GameListFileName, f.gamelistOptions()); err != nil {
			logger.Warn("Failed to add games to ES gamelist.xml", "error", err)
		}
		if f.gamelistPath == nil {
			scheduleESRestart()
		}

	case GamelistMiyoo:
		if err := gamelist.AddRomGamesToGamelist(entries, gamelist.MiyooGameListFileName, nil); err != nil {
			logger.Warn("Failed to add games to miyoogamelist.xml", "error", err)
		}

	case GamelistMuOSText:
		for _, entry := range entries {
			if err := muos.AddGameDescription(entry); err != nil {
				logger.Warn("Failed to write muOS game description", "error", err)
			}
		}

	case GamelistNone:
	}

	if err := ActiveFirmware().RescanLibrary(); err != nil {
		logger.Warn("Failed to ask the frontend to rescan its library", "error", err)
	}
}

// HasGamesMetadata reports whether the firmware reads game metadata grout can
// write.
func HasGamesMetadata() bool {
	return ActiveFirmware().Gamelist() != GamelistNone
}

// RefreshGamesMetadata rewrites the metadata of games already on the device.
//
// Unlike FillGamesMetadata it keeps what the frontend recorded about each game
// in a gamelist, such as play count or favourites, and only replaces what
// grout writes. muOS keeps grout's text in files of its own, which are simply
// rewritten.
//
// It returns how many entries were written, with every failure joined: one
// game or platform failing does not stop the rest.
func RefreshGamesMetadata(entries []gamelist.RomGameEntry) (int, error) {
	switch ActiveFirmware().Gamelist() {
	case GamelistEmulationStation:
		written, err := gamelist.RefreshRomGamesInGamelist(entries, gamelist.GameListFileName, ActiveFirmware().gamelistOptions())
		if written > 0 {
			scheduleESRestart()
		}
		return written, err

	case GamelistMiyoo:
		return gamelist.RefreshRomGamesInGamelist(entries, gamelist.MiyooGameListFileName, nil)

	case GamelistMuOSText:
		written := 0
		var errs []error
		for _, entry := range entries {
			if err := muos.AddGameDescription(entry); err != nil {
				errs = append(errs, err)
				continue
			}
			written++
		}
		return written, errors.Join(errs...)
	}
	return 0, nil
}

// gamelistOptions points the writer at the firmware's own gamelist tree, or
// returns nil to keep gamelists beside the roms.
func (f *Firmware) gamelistOptions() *gamelist.AddRomGamesToGamelistOptions {
	if f == nil || f.gamelistPath == nil {
		return nil
	}
	return &gamelist.AddRomGamesToGamelistOptions{
		PathResolver: func(entry gamelist.RomGameEntry, filename gamelist.FileName) string {
			return f.gamelistPath(entry.RomDirectory, string(filename))
		},
	}
}
