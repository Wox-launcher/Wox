package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	switch command {
	case "plugin":
		runPlugin()
	case "theme":
		runTheme()
	case "release":
		runRelease()
	case "validate-plugin-pr":
		runValidatePluginPR(os.Args[2:])
	default:
		fmt.Printf("Unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage: go run . <command>")
	fmt.Println("")
	fmt.Println("Commands:")
	fmt.Println("  plugin              Check and update plugin store versions")
	fmt.Println("  theme               Check and update theme store versions")
	fmt.Println("  release             Create a new release from CHANGELOG.md")
	fmt.Println("  validate-plugin-pr  Validate added or modified store-plugin.json entries in a PR")
}
