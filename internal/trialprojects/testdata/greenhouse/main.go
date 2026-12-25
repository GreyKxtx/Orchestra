// Command greenhouse collects readings of the sensors and shows them.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"example.test/greenhouse/internal/climate"
	"example.test/greenhouse/internal/server"
)

func main() {
	addr := flag.String("addr", ":8090", "where to listen")
	web := flag.String("web", "", "the folder with the built page")
	file := flag.String("file", "readings.jsonl", "where readings are kept")
	flag.Parse()

	token := os.Getenv("GREENHOUSE_TOKEN")
	if token == "" {
		log.Fatal("GREENHOUSE_TOKEN is not set")
	}
	journal, old, err := climate.OpenJournal(*file, time.Now().Add(-climate.Keep))
	if err != nil {
		log.Fatal(err)
	}
	defer journal.Close()

	history := climate.NewHistory()
	for _, r := range old {
		history.Add(r)
	}
	log.Printf("%d readings from before", len(old))

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(history, journal, token, *web),
		ReadHeaderTimeout: 5 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		last, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(last)
	}()
	log.Printf("listening on %s", *addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Print(err)
	}
}
