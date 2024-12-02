package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/urfave/cli/v2"

	cliActions "github.com/salmanmorshed/simplelinkshortener/internal/cli"
	"github.com/salmanmorshed/simplelinkshortener/internal/utils"
)

func setupLogger() {
	level := slog.LevelInfo
	switch os.Getenv("LOG_LEVEL") {
	case "DEBUG", "debug":
		level = slog.LevelDebug
	case "WARN", "warn", "warning":
		level = slog.LevelWarn
	case "ERROR", "error":
		level = slog.LevelError
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})))
}

func main() {
	setupLogger()
	app := &cli.App{
		Usage:     "Create a personal link shortening service",
		ArgsUsage: " ",
		Version:   utils.GetAppVersion(),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "config",
				Value: "config.yml",
				Usage: "path to config file",
			},
		},
		HideHelpCommand: true,
		Commands: []*cli.Command{
			{
				Name:     "init",
				Usage:    "Initialize a config file",
				Category: "Configuration",
				Action: func(c *cli.Context) error {
					cfgPath := c.Value("config").(string)
					return cliActions.InitializeConfigFile(c.Context, cfgPath)
				},
			},
			{
				Name:     "start",
				Usage:    "Start the web server",
				Category: "Server",
				Action: func(c *cli.Context) error {
					cfgPath := c.Value("config").(string)
					return cliActions.StartServer(c.Context, cfgPath)
				},
			},
			{
				Name:     "useradd",
				Usage:    "Add a new user",
				Category: "User management",
				Action: func(c *cli.Context) error {
					cfgPath := c.Value("config").(string)
					username := c.Args().First()
					return cliActions.AddUser(c.Context, cfgPath, username, false)
				},
			},
			{
				Name:     "usermod",
				Usage:    "Modify user details",
				Category: "User management",
				Action: func(c *cli.Context) error {
					cfgPath := c.Value("config").(string)
					username := c.Args().First()
					return cliActions.ModifyUser(c.Context, cfgPath, username)
				},
			},
			{
				Name:     "userdel",
				Usage:    "Delete a user",
				Category: "User management",
				Action: func(c *cli.Context) error {
					cfgPath := c.Value("config").(string)
					username := c.Args().First()
					return cliActions.DeleteUser(c.Context, cfgPath, username)
				},
			},
		},
	}

	sigintCh := make(chan os.Signal, 1)
	signal.Notify(sigintCh, syscall.SIGINT, syscall.SIGTERM)
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		<-sigintCh
		cancel()
		fmt.Printf("\nWarm shutdown. Please wait.\n")
	}()

	err := app.RunContext(ctx, os.Args)
	if err != nil {
		fmt.Println(err)
		if !errors.Is(err, cliActions.ErrAborted) {
			os.Exit(1)
		}
	}
}
