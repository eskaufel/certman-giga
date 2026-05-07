package main

import (
	"flag"
	"fmt"
	"os"
)

const version = "0.1.0"

func main() {
	helpFlag := flag.Bool("help", false, "Show help information")
	versionFlag := flag.Bool("version", false, "Show version")

	flag.Usage = printHelp
	flag.Parse()

	if *versionFlag {
		fmt.Printf("certman-giga version %s\n", version)
		return
	}

	if *helpFlag || flag.NArg() == 0 {
		printHelp()
		return
	}

	switch flag.Arg(0) {
	case "help":
		printHelp()
	case "serve":
		fmt.Fprintln(os.Stderr, "serve command not yet implemented")
		os.Exit(1)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", flag.Arg(0))
		printHelp()
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Printf(`certman-giga %s - Webhook service for updating DNS records from Certman for Gigahost

USAGE:
  certman-giga [flags] <command>

COMMANDS:
  serve       Start the webhook HTTP server
  help        Show this help message

FLAGS:
  --help      Show this help message
  --version   Show version information

EXAMPLES:
  certman-giga serve
  certman-giga --help

For more information, see https://github.com/eskaufel/certman-giga
`, version)
}
