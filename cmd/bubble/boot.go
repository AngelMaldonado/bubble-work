package main

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/AngelMaldonado/bubble-work/internal/boot"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// bootCommand starts the server in a way that lets an update be undone.
//
//	bubble boot --http 0.0.0.0:8090 --dir /data/pb_data
//
// It is what the service runs. This process serves nothing: it installs the
// version it carries if there was none — or if it is newer than the one in
// force, which is how an update arrives when an orchestrator changes the
// image —, launches the one in force as a child and watches it.
// If the new version never answers, it goes back to the last one that did.
//
// The one undoing can never be the one that was updated — that is why there
// are two processes, and why the outer one is the one a person installed and
// only changes when a person changes it.
func bootCommand(version string) *cobra.Command {
	c := &cobra.Command{
		Use:   "boot [serve flags]",
		Short: "Serve, and be able to undo an update that does not work",
		// The flags are passed to the child as they are: they are not parsed
		// here, only two are read to know where the data is and where to ask.
		DisableFlagParsing: true,
		SilenceUsage:       true,
		RunE: func(cmd *cobra.Command, args []string) error {
			data := flagOf(args, "--dir", os.Getenv("BUBBLE_DATA"))
			addr := flagOf(args, "--http", os.Getenv("BUBBLE_HTTP"))

			store := boot.Store{Dir: boot.Dir(data)}
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			// An image newer than the one in force is an update, and is treated
			// like the button's: the database is copied first, because the
			// migration runs on start and going back returns the binary, not the
			// schema.
			if store.Adopts(version) {
				if data == "" {
					data = "pb_data" // the same default as `serve`
				}
				name := fmt.Sprintf("antes-de-%s.zip", version)
				if err := boot.Snapshot(data, name); err != nil {
					return i18n.Errorf("could not copy the database before adopting %s, so not adopting it: %v", version, err)
				}
				log.Printf("boot: the image carries %s, newer than %s; database copied to backups/%s",
					version, store.Current(), name)
			}
			if err := store.Seed(exe, version); err != nil {
				return err
			}
			s := &boot.Supervisor{
				Store:  store,
				Args:   append([]string{"serve"}, args...),
				Health: boot.HealthURL(addr),
				// A minute to start answering: PocketBase applies the migrations
				// on start, and a big one on a big database takes longer than a
				// `hello`.
				Grace: time.Minute,
				// And half a minute holding it. A version that answers once and
				// dies in a loop is not a good version, and marking it as one
				// would leave the instance nowhere to go back to.
				Settle: 30 * time.Second,
			}
			return s.Run()
		},
	}
	return c
}

// flagOf takes a flag's value out of an argument list without parsing it.
// Accepts the two forms people write.
func flagOf(args []string, name, def string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
		if v, ok := strings.CutPrefix(a, name+"="); ok {
			return v
		}
	}
	return def
}
