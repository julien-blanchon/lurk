// lurk reads Discord as your own account: servers, channels, messages, search.
// It only ever sends GET requests.
package main

import (
	"os"

	"github.com/julien-blanchon/lurk/cmd"
)

func main() { os.Exit(cmd.Execute()) }
