/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Command cmd renders the controller module's install manifest to standard
// output, with the kernel that the tree's Go module files pin.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/open-platform-model/opm-controller/hack/controller-module/manifest"
)

const (
	defaultDir    = "modules/opm_controller"
	defaultValues = "hack/controller-module/defaults.cue"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command with its arguments (without the program name) and its
// streams. It returns the exit code: 0 when the whole manifest is on stdout,
// 1 when the call or the render failed, with one message on stderr and
// nothing on stdout. The manifest is built in memory and copied to stdout
// only when all of it is there.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("manifest", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dir := fs.String("dir", defaultDir, "module directory to render")
	version := fs.String("version", "", "published version of the controller module to render in place of the directory")
	values := fs.String("values", defaultValues, "values file")
	if err := fs.Parse(args); err != nil {
		return fail(stderr, err)
	}
	if fs.NArg() > 0 {
		return fail(stderr, fmt.Errorf("unexpected argument %q", fs.Arg(0)))
	}

	objs, err := manifest.Render(ctx, manifest.Source{Dir: *dir, Version: *version, Values: *values})
	if err != nil {
		return fail(stderr, err)
	}
	var buf bytes.Buffer
	if err := manifest.Write(&buf, objs); err != nil {
		return fail(stderr, err)
	}
	if _, err := stdout.Write(buf.Bytes()); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// fail writes err as one message on stderr and returns the failure code.
func fail(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "manifest: %v\n", err)
	return 1
}
