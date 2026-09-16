package models

import (
	"github.com/buya-v/godo/internal/orm/registry"
)

// BUS-001f: bus.presence, the presence row the reference's
// bus.presence.update_presence writes. The reference stores one row per
// (internal) user with the fields below plus guest_id for live-chat guests,
// which godo does not model. status is the status the update wrote; last_poll
// is when the user last polled and last_presence is when the user was last
// active, i.e. last_poll minus the client-reported inactivity.
func init() {
	busPresenceFields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"user_id":       registry.NewField("user_id", "many2one", "Users", false, false, false, "res.users", "", "", "", nil),
		"last_poll":     registry.NewField("last_poll", "datetime", "Last Poll", false, false, false, "", "", "", "", nil),
		"last_presence": registry.NewField("last_presence", "datetime", "Last Presence", false, false, false, "", "", "", "", nil),
		"status": registry.NewField("status", "selection", "IM Status", false, false, false, "", "", "", "", nil).
			SetSelection("online", "Online", "away", "Away", "offline", "Offline"),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("bus.presence", "bus_presence", "User Presence", "", busPresenceFields),
	); err != nil {
		panic(err)
	}
}
