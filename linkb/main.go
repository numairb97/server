package main

import (
	"flag"
	"log"
	"os"

	"github.com/gotify/server/v2/linkb/api"
	"github.com/gotify/server/v2/linkb/config"
	"github.com/gotify/server/v2/linkb/database"
)

func main() {
	configFile := flag.String("config", "linkb-config.yml", "path to config file")
	flag.Parse()

	conf, err := config.Load(*configFile)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	db, err := database.New(conf.Database.Path)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	server := api.NewServer(conf, db)

	addr := conf.Server.ListenAddr + ":" + conf.Server.Port
	log.Printf("Starting Link-B translator service on %s", addr)
	log.Printf("Upstream Gotify server: %s", conf.Upstream.URL)

	if err := server.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
		os.Exit(1)
	}
}
