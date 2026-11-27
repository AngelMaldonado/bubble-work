package devices

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// A person's collectors follow their Report as it changes: it beeps when the
// Report starts waiting, shows each answer as it is given, and clears when it
// is published (record hooks: at once, not at the next minute). Reminders beep
// again 20 and 40 minutes after the checkout (counted from it, so nothing is
// stored to remember them). A device that connects is sent what is current,
// without a beep. Reports are read here, never written (internal/report is
// their writer).

// beepAt are the minutes after the checkout a still-waiting Report beeps again.
var beepAt = map[int]bool{20: true, 40: true}

// follow sends a person's collectors their Report whenever it is created or
// changes: a new waiting one beeps; an answer or the publishing updates them.
func follow(app core.App) {
	send := func(r *core.Record, beep bool) {
		mu.Lock()
		on := broker != nil
		mu.Unlock()
		if !on {
			return
		}
		now := time.Now()
		for _, d := range devicesOf(app, r.GetString("person")) {
			publish(d.Id, "report", stateOf(r, beep, now))
		}
	}
	app.OnRecordAfterCreateSuccess("reports").BindFunc(func(e *core.RecordEvent) error {
		send(e.Record, e.Record.GetString("status") != "published")
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess("reports").BindFunc(func(e *core.RecordEvent) error {
		send(e.Record, false)
		return e.Next()
	})
}

// ReportState is what a collector shows.
type ReportState struct {
	MsgID     string `json:"msg_id"`
	Report    string `json:"report,omitempty"`
	Day       string `json:"day,omitempty"`
	Waiting   int    `json:"waiting"`  // questions not answered yet
	Required  int    `json:"required"` // of them, required ones
	ExpiresAt string `json:"expires_at,omitempty"`
	Published bool   `json:"published,omitempty"`
	Beep      bool   `json:"beep"`
}

func stateOf(r *core.Record, beep bool, now time.Time) ReportState {
	var qs []struct {
		ID       string `json:"id"`
		Required bool   `json:"required"`
	}
	answers, own := map[string]string{}, map[string]string{}
	_ = json.Unmarshal([]byte(r.GetString("questions")), &qs)
	_ = json.Unmarshal([]byte(r.GetString("answers")), &answers)
	_ = json.Unmarshal([]byte(r.GetString("own_answers")), &own)
	s := ReportState{MsgID: fmt.Sprintf("%s-%d", r.Id, now.Unix()), Report: r.Id, Day: r.GetString("day"),
		ExpiresAt: r.GetDateTime("expires_at").Time().UTC().Format(time.RFC3339), Beep: beep,
		Published: r.GetString("status") == "published"}
	for _, q := range qs {
		if answers[q.ID] == "" && own[q.ID] == "" {
			s.Waiting++
			if q.Required {
				s.Required++
			}
		}
	}
	return s
}

func devicesOf(app core.App, person string) []*core.Record {
	rows, _ := app.FindRecordsByFilter("devices", "owner = {:o}", "", 0, 0, dbx.Params{"o": person})
	return rows
}

// Remind runs every minute: the reminders that are due.
func Remind(app core.App, now time.Time) {
	mu.Lock()
	on := broker != nil
	mu.Unlock()
	if !on {
		return
	}
	waiting, _ := app.FindRecordsByFilter("reports", "status != 'published' && checkout_at != ''", "", 200, 0)
	for _, r := range waiting {
		m := int(now.Sub(r.GetDateTime("checkout_at").Time()).Minutes())
		if !beepAt[m] {
			continue
		}
		for _, d := range devicesOf(app, r.GetString("person")) {
			publish(d.Id, "report", stateOf(r, true, now))
		}
	}
}

// hello sends a device that just connected its person's newest Report.
func hello(app core.App, id string) {
	d, err := app.FindRecordById("devices", id)
	if err != nil {
		return
	}
	rows, _ := app.FindRecordsByFilter("reports", "person = {:p}", "-day", 1, 0, dbx.Params{"p": d.GetString("owner")})
	now := time.Now()
	if len(rows) == 0 {
		publish(id, "report", ReportState{MsgID: fmt.Sprintf("none-%d", now.Unix()), Published: true})
		return
	}
	publish(id, "report", stateOf(rows[0], false, now))
}
