package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"stormbridge/internal/app"
	"stormbridge/internal/domain"
	"stormbridge/internal/httpapi"
	"stormbridge/internal/planner"
	"stormbridge/internal/service"
	"stormbridge/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(exitCode(err))
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usageError("missing command")
	}
	switch args[0] {
	case "serve":
		return serve(args[1:])
	case "seed":
		return seed(args[1:])
	case "incident":
		return incidentCommand(args[1:])
	case "inventory":
		return inventoryCommand(args[1:])
	case "route":
		return routeCommand(args[1:])
	case "convoy":
		return convoyCommand(args[1:])
	case "report":
		return reportCommand(args[1:])
	case "selfcheck":
		return selfcheck(args[1:])
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		return usageError("unknown command %q", args[0])
	}
}

func printUsage() {
	fmt.Println(`stormbridge commands:
  serve      start the HTTP API
  seed       populate a database with a response exercise
  incident   create or inspect an incident
  inventory  reserve supplies
  route      rank route candidates
  convoy     assign a convoy
  report     print the operational dashboard
  selfcheck  run an isolated persistence and service check`)
}

type usageFailure struct{ message string }

func (e usageFailure) Error() string { return e.message }

func usageError(format string, args ...any) error {
	return usageFailure{message: fmt.Sprintf(format, args...)}
}

func exitCode(err error) int {
	var usage usageFailure
	switch {
	case errors.As(err, &usage):
		return 2
	case errors.Is(err, domain.ErrInvalid):
		return 3
	case errors.Is(err, domain.ErrNotFound):
		return 4
	case errors.Is(err, domain.ErrDuplicate), errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrCapacityExceeded), errors.Is(err, domain.ErrInsufficientStock), errors.Is(err, domain.ErrShelterRequired):
		return 5
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return 6
	default:
		return 1
	}
}

func openDatabase(path string) (*store.Store, error) {
	return store.Open(path)
}

func serve(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	database := flags.String("db", "./data/stormbridge.json", "snapshot path")
	address := flags.String("addr", ":8080", "listen address")
	if err := flags.Parse(args); err != nil {
		return usageFailure{message: err.Error()}
	}
	db, err := openDatabase(*database)
	if err != nil {
		return err
	}
	defer db.Close()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	server := &http.Server{
		Addr:              *address,
		Handler:           httpapi.New(db, logger).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	shutdownDone := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdownContext, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		shutdownDone <- server.Shutdown(shutdownContext)
	}()
	logger.Info("stormbridge listening", "address", *address, "database", *database)
	err = server.ListenAndServe()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	if shutdownErr := <-shutdownDone; shutdownErr != nil {
		return shutdownErr
	}
	return nil
}

func seed(args []string) error {
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	database := flags.String("db", "./data/stormbridge.json", "snapshot path")
	if err := flags.Parse(args); err != nil {
		return usageFailure{message: err.Error()}
	}
	db, err := openDatabase(*database)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := app.Seed(db); err != nil {
		return err
	}
	report, err := service.NewReportService(db).Dashboard()
	if err != nil {
		return err
	}
	return printJSON(report)
}

func incidentCommand(args []string) error {
	if len(args) == 0 {
		return usageError("incident requires create or get")
	}
	switch args[0] {
	case "create":
		flags := flag.NewFlagSet("incident create", flag.ContinueOnError)
		database := flags.String("db", "./data/stormbridge.json", "snapshot path")
		id := flags.String("id", "", "incident id")
		title := flags.String("title", "", "incident title")
		county := flags.String("county", "", "county")
		township := flags.String("township", "", "township")
		severity := flags.String("severity", string(domain.SeverityHigh), "severity")
		population := flags.Int("population", 0, "population at risk")
		if err := flags.Parse(args[1:]); err != nil {
			return usageFailure{message: err.Error()}
		}
		db, err := openDatabase(*database)
		if err != nil {
			return err
		}
		defer db.Close()
		item, err := service.NewIncidentService(db).Report("cli", service.ReportIncidentInput{
			ID: *id, Title: *title, County: *county, Township: *township,
			Severity: domain.Severity(*severity), PopulationAtRisk: *population,
		})
		if err != nil {
			return err
		}
		return printJSON(item)
	case "get":
		flags := flag.NewFlagSet("incident get", flag.ContinueOnError)
		database := flags.String("db", "./data/stormbridge.json", "snapshot path")
		id := flags.String("id", "", "incident id")
		if err := flags.Parse(args[1:]); err != nil {
			return usageFailure{message: err.Error()}
		}
		db, err := openDatabase(*database)
		if err != nil {
			return err
		}
		defer db.Close()
		item, err := db.Incident(*id)
		if err != nil {
			return err
		}
		return printJSON(item)
	default:
		return usageError("unknown incident command %q", args[0])
	}
}

func inventoryCommand(args []string) error {
	if len(args) == 0 || args[0] != "reserve-batch" {
		return usageError("inventory requires reserve-batch")
	}
	flags := flag.NewFlagSet("inventory reserve-batch", flag.ContinueOnError)
	database := flags.String("db", "./data/stormbridge.json", "snapshot path")
	incident := flags.String("incident", "INC-FLOOD-001", "incident id")
	sku := flags.String("sku", "WATER-1L", "inventory sku")
	quantity := flags.Int64("quantity", 100, "quantity per request")
	requests := flags.Int("requests", 4, "request count")
	if err := flags.Parse(args[1:]); err != nil {
		return usageFailure{message: err.Error()}
	}
	db, err := openDatabase(*database)
	if err != nil {
		return err
	}
	defer db.Close()
	items := make([]service.ReserveRequest, *requests)
	for index := range items {
		items[index] = service.ReserveRequest{
			ReservationID: fmt.Sprintf("CLI-RSV-%03d", index+1),
			IncidentID:    *incident,
			SKU:           *sku,
			Quantity:      *quantity,
			RequestedBy:   "cli",
		}
	}
	results, err := service.NewInventoryService(db).ReserveBatch("cli", items)
	if err != nil {
		return err
	}
	granted := 0
	for _, result := range results {
		if result.Granted {
			granted++
		}
	}
	stock, err := db.InventoryItem(*sku)
	if err != nil {
		return err
	}
	return printJSON(map[string]any{"granted": granted, "rejected": len(results) - granted, "available": stock.Available(), "reserved": stock.Reserved})
}

func routeCommand(args []string) error {
	if len(args) == 0 || args[0] != "rank" {
		return usageError("route requires rank")
	}
	flags := flag.NewFlagSet("route rank", flag.ContinueOnError)
	delay := flags.Duration("delay", 0, "traffic observation delay")
	timeout := flags.Duration("timeout", 2*time.Second, "operation timeout")
	if err := flags.Parse(args[1:]); err != nil {
		return usageFailure{message: err.Error()}
	}
	now := time.Now().UTC()
	routes := []domain.RouteCandidate{
		{ID: "ROUTE-SLOW", Origin: "Depot", Destination: "Shelter", DistanceKM: 40, ExpectedMinutes: 80, FloodDepthCM: 10, BridgeRisk: 15, LandslideRisk: 10, LastObservedAt: now, ObservationSource: "patrol"},
		{ID: "ROUTE-FAST", Origin: "Depot", Destination: "Shelter", DistanceKM: 35, ExpectedMinutes: 55, FloodDepthCM: 18, BridgeRisk: 20, LandslideRisk: 12, LastObservedAt: now, ObservationSource: "drone"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	selected, err := planner.SelectRoute(ctx, routes, planner.DefaultPolicy(), now, *delay)
	if err != nil {
		return err
	}
	return printJSON(selected)
}

func convoyCommand(args []string) error {
	if len(args) == 0 || args[0] != "assign" {
		return usageError("convoy requires assign")
	}
	flags := flag.NewFlagSet("convoy assign", flag.ContinueOnError)
	database := flags.String("db", "./data/stormbridge.json", "snapshot path")
	incident := flags.String("incident", "", "incident id")
	convoy := flags.String("convoy", "", "convoy id")
	routes := flags.String("routes", "", "comma-separated route ids")
	if err := flags.Parse(args[1:]); err != nil {
		return usageFailure{message: err.Error()}
	}
	db, err := openDatabase(*database)
	if err != nil {
		return err
	}
	defer db.Close()
	assignment, err := service.NewConvoyService(db, planner.DefaultPolicy()).Assign(context.Background(), "cli", service.AssignmentRequest{
		IncidentID: *incident, ConvoyID: *convoy, RouteIDs: splitList(*routes), IssuedBy: "cli",
	})
	if err != nil {
		return err
	}
	return printJSON(assignment)
}

func reportCommand(args []string) error {
	flags := flag.NewFlagSet("report", flag.ContinueOnError)
	database := flags.String("db", "./data/stormbridge.json", "snapshot path")
	if err := flags.Parse(args); err != nil {
		return usageFailure{message: err.Error()}
	}
	db, err := openDatabase(*database)
	if err != nil {
		return err
	}
	defer db.Close()
	report, err := service.NewReportService(db).Dashboard()
	if err != nil {
		return err
	}
	return printJSON(report)
}

func selfcheck(args []string) error {
	flags := flag.NewFlagSet("selfcheck", flag.ContinueOnError)
	database := flags.String("db", "", "optional snapshot path")
	if err := flags.Parse(args); err != nil {
		return usageFailure{message: err.Error()}
	}
	path := *database
	cleanup := func() {}
	if path == "" {
		file, err := os.CreateTemp("", "stormbridge-selfcheck-*.json")
		if err != nil {
			return err
		}
		path = file.Name()
		_ = file.Close()
		_ = os.Remove(path)
		cleanup = func() { _ = os.Remove(path) }
	}
	defer cleanup()
	db, err := openDatabase(path)
	if err != nil {
		return err
	}
	if err := app.Seed(db); err != nil {
		_ = db.Close()
		return err
	}
	before, err := service.NewReportService(db).Dashboard()
	if err != nil {
		_ = db.Close()
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	reopened, err := openDatabase(path)
	if err != nil {
		return err
	}
	defer reopened.Close()
	after, err := service.NewReportService(reopened).Dashboard()
	if err != nil {
		return err
	}
	if before.OpenIncidents != after.OpenIncidents || before.ShelterCapacity != after.ShelterCapacity {
		return fmt.Errorf("persistence selfcheck mismatch")
	}
	return printJSON(map[string]any{"ok": true, "database": path, "revision": after.Revision, "open_incidents": after.OpenIncidents})
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func printJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func parseInt64(value string) (int64, error) {
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not an integer", domain.ErrInvalid, value)
	}
	return parsed, nil
}
