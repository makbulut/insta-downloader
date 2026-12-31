// Insta Downloader: paste an Instagram post URL, preview its images and
// videos, save the ones you pick to the Downloads folder.
package main

import (
	"fmt"
	"os"
	"runtime"
)

var version = "dev"

const appTitle = "Insta Downloader"

func init() {
	runtime.LockOSThread() // GTK and Win32 windows belong to the main thread
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version":
			fmt.Println(version)
			return
		case fetchFlag: // started by ourselves, see fetchPost
			if len(os.Args) == 3 && codeRE.MatchString(os.Args[2]) {
				runFetch(os.Args[2])
			}
			os.Exit(2)
		}
	}
	url, stop, err := startServer()
	if err != nil {
		fmt.Fprintln(os.Stderr, "insta-downloader:", err)
		os.Exit(1)
	}
	if os.Getenv("INSTA_DOWNLOADER_NO_WINDOW") != "" { // for tests
		fmt.Println(url)
		select {}
	}
	runWindow(url)
	stop()
}
