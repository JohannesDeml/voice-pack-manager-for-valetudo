// Package sounds knows the sounds of Roborock voice packs: a readable title
// and a category for each file name.
//
// The titles are inferred from the file names and from Roborock's error
// codes; they help find a sound, while the file name stays the real
// identifier. Unknown names get a title made from the name itself.
package sounds

import (
	"sort"
	"strings"
)

// Category groups related sounds.
type Category struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Categories in display order. Unknown sounds go to "other".
var Categories = []Category{
	{"cleaning", "Cleaning"},
	{"areas", "Rooms, zones & spots"},
	{"dock", "Dock & battery"},
	{"navigation", "Navigation & map"},
	{"maintenance", "Dustbin"},
	{"errors", "Errors"},
	{"system", "System"},
	{"tones", "Tones"},
	{"other", "Other"},
}

// Info describes one sound.
type Info struct {
	Title    string `json:"title"`
	Category string `json:"category"`
	// Known is false for file names this package does not know.
	Known bool `json:"known"`
}

type entry struct{ title, category string }

// known maps a file name without ".wav" to its title and category.
var known = map[string]entry{
	"start":                               {"Cleaning started", "cleaning"},
	"clean_finish":                        {"Cleaning finished", "cleaning"},
	"finish":                              {"Task finished", "cleaning"},
	"pause":                               {"Paused", "cleaning"},
	"resume_clean":                        {"Resuming cleaning", "cleaning"},
	"power_resume_clean":                  {"Resuming cleaning after charging", "cleaning"},
	"restart_clean":                       {"Restarting cleaning", "cleaning"},
	"restart_clean_fromdock":              {"Restarting cleaning from the dock", "cleaning"},
	"restart_clean_nodock":                {"Restarting cleaning without the dock", "cleaning"},
	"restart_clean_ignore_forbidden_zone": {"Restarting cleaning, ignoring no-go zones", "cleaning"},
	"stop_clean":                          {"Cleaning stopped", "cleaning"},
	"timed_clean":                         {"Scheduled cleaning started", "cleaning"},
	"stop_scheduled_clean":                {"Scheduled cleaning stopped", "cleaning"},
	"room":                                {"Cleaning rooms", "areas"},
	"room_complete":                       {"Room cleaning finished", "areas"},
	"room_failed":                         {"Room cleaning failed", "areas"},
	"room_partialdone":                    {"Rooms partly cleaned", "areas"},
	"resume_room":                         {"Resuming room cleaning", "areas"},
	"stop_room":                           {"Room cleaning stopped", "areas"},
	"zone":                                {"Cleaning zones", "areas"},
	"zone_complete":                       {"Zone cleaning finished", "areas"},
	"zone_failed":                         {"Zone cleaning failed", "areas"},
	"zone_partialdone":                    {"Zones partly cleaned", "areas"},
	"resume_zone":                         {"Resuming zone cleaning", "areas"},
	"stop_zone":                           {"Zone cleaning stopped", "areas"},
	"spot":                                {"Spot cleaning", "areas"},
	"resume_spot":                         {"Resuming spot cleaning", "areas"},
	"stop_spot":                           {"Spot cleaning stopped", "areas"},
	"restart_spot_ignore_forbidden_zone":  {"Restarting spot cleaning, ignoring no-go zones", "areas"},
	"no_spot_on_dock":                     {"Can't spot clean on the dock", "areas"},
	"home":                                {"Returning to the dock", "dock"},
	"resume_home":                         {"Resuming return to the dock", "dock"},
	"resume_backtodock":                   {"Resuming return to the dock (after pause)", "dock"},
	"restart_backtodock_ignore_forbidden_zone": {"Returning to the dock, ignoring no-go zones", "dock"},
	"back_dock_failed":                         {"Couldn't return to the dock", "dock"},
	"return_yes":                               {"Returning to the dock: yes", "dock"},
	"return_no":                                {"Returning to the dock: no", "dock"},
	"charging":                                 {"Charging", "dock"},
	"no_power":                                 {"Battery low", "dock"},
	"no_power_charging":                        {"Battery too low, charging first", "dock"},
	"goto":                                     {"Going to target", "navigation"},
	"goto_complete":                            {"Target reached", "navigation"},
	"goto_failed":                              {"Couldn't reach target", "navigation"},
	"stop_goto":                                {"Going to target stopped", "navigation"},
	"positioning":                              {"Finding position", "navigation"},
	"relocate_failed":                          {"Couldn't find position", "navigation"},
	"map_restore":                              {"Restoring map", "navigation"},
	"saving_map":                               {"Saving map", "navigation"},
	"bin_in":                                   {"Dustbin inserted", "maintenance"},
	"bin_out":                                  {"Dustbin removed", "maintenance"},
	"clean_bin":                                {"Please empty the dustbin", "maintenance"},
	"binout_error10":                           {"Dustbin removed (error 10)", "maintenance"},
	"error1":                                   {"Error 1: laser distance sensor", "errors"},
	"error2":                                   {"Error 2: bumper stuck", "errors"},
	"error3":                                   {"Error 3: wheels lifted", "errors"},
	"error4":                                   {"Error 4: cliff sensors", "errors"},
	"error5":                                   {"Error 5: main brush jammed", "errors"},
	"error6":                                   {"Error 6: side brush jammed", "errors"},
	"error7":                                   {"Error 7: wheels jammed", "errors"},
	"error8":                                   {"Error 8: robot trapped", "errors"},
	"error9":                                   {"Error 9: no dustbin", "errors"},
	"error10":                                  {"Error 10: filter blocked", "errors"},
	"error11":                                  {"Error 11: magnetic field", "errors"},
	"error12":                                  {"Error 12: low battery", "errors"},
	"error13":                                  {"Error 13: charging problem", "errors"},
	"error14":                                  {"Error 14: battery problem", "errors"},
	"error15":                                  {"Error 15: wall sensor dirty", "errors"},
	"error16":                                  {"Error 16: robot tilted", "errors"},
	"error17":                                  {"Error 17: side brush", "errors"},
	"error18":                                  {"Error 18: suction fan", "errors"},
	"error21":                                  {"Error 21: laser sensor pressed", "errors"},
	"error22":                                  {"Error 22: dock contacts", "errors"},
	"error23":                                  {"Error 23: dock signal", "errors"},
	"error24":                                  {"Error 24: no-go zone", "errors"},
	"error_internal":                           {"Internal error", "errors"},
	"findme":                                   {"Find me", "system"},
	"remote":                                   {"Remote control started", "system"},
	"remote_complete":                          {"Remote control ended", "system"},
	"power_off":                                {"Shutting down", "system"},
	"power_off_rejected":                       {"Can't shut down now", "system"},
	"wifi_reset":                               {"Wi-Fi reset", "system"},
	"sysupd_start":                             {"Update started", "system"},
	"sysupd_wip":                               {"Update in progress", "system"},
	"sysupd_complete":                          {"Update finished", "system"},
	"sysupd_failed":                            {"Update failed", "system"},
	"sysupd_notready":                          {"Update not possible right now", "system"},
	"di":                                       {"Short beep", "tones"},
	"ding":                                     {"Ding", "tones"},
}

// Lookup returns the title and category of a sound file such as
// "clean_finish.wav".
func Lookup(fileName string) Info {
	base := strings.TrimSuffix(strings.ToLower(fileName), ".wav")
	if e, ok := known[base]; ok {
		return Info{Title: e.title, Category: e.category, Known: true}
	}
	return Info{Title: humanize(base), Category: "other"}
}

// Names returns the file names of all known sounds, sorted.
func Names() []string {
	names := make([]string, 0, len(known))
	for n := range known {
		names = append(names, n+".wav")
	}
	sort.Strings(names)
	return names
}

// humanize turns "some_file-name" into "Some file name".
func humanize(base string) string {
	s := strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(base))
	if s == "" {
		return "Unnamed sound"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
