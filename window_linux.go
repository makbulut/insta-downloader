package main

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <stdlib.h>
void run_window(const char *url, const char *title);
void run_hidden(const char *url, const char *script);
void hidden_navigate(const char *url);
*/
import "C"

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var hiddenMessage func(string)

//export goHiddenMessage
func goHiddenMessage(text *C.char) { hiddenMessage(C.GoString(text)) }

func runWindow(url string) { C.run_window(C.CString(url), C.CString(appTitle)) }

// runHidden opens url in an invisible browser with an empty profile.
func runHidden(url, script string, nav <-chan string, onMessage func(string)) {
	hiddenMessage = onMessage
	go func() {
		for url := range nav {
			C.hidden_navigate(C.CString(url))
		}
	}()
	C.run_hidden(C.CString(url), C.CString(script))
}

func downloadsDir() (string, error) {
	if out, err := exec.Command("xdg-user-dir", "DOWNLOAD").Output(); err == nil {
		if dir := strings.TrimSpace(string(out)); filepath.IsAbs(dir) {
			return dir, nil
		}
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Downloads"), err
}
