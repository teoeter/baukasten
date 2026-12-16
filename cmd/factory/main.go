// Command factory resolves what each step of a software factory loads and
// runs its gates, from the Federated Gate Contracts of its installed packages.
package main

import (
	"os"

	"software-factory-components/internal/cli"
)

func main() {
	os.Exit(cli.App{Stdout: os.Stdout, Stderr: os.Stderr}.Run(os.Args[1:]))
}
