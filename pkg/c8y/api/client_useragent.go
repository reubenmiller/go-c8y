package api

import (
	"runtime"
	"runtime/debug"
	"sync"
)

// sdkModulePath is the module path of the SDK, used to find its version in the
// build information of the program.
const sdkModulePath = "github.com/reubenmiller/go-c8y/v2"

var (
	buildVersionOnce sync.Once
	buildVersion     string
)

// moduleVersion returns the version of the SDK module in the build information
// of the program, "(devel)" when it is not a released version (a build inside
// the module, a local replace).
func moduleVersion() string {
	buildVersionOnce.Do(func() {
		buildVersion = "(devel)"
		info, ok := debug.ReadBuildInfo()
		if !ok {
			return
		}
		mod := &info.Main
		if mod.Path != sdkModulePath {
			mod = nil
			for _, dep := range info.Deps {
				if dep.Path == sdkModulePath {
					if dep.Replace != nil {
						dep = dep.Replace
					}
					mod = dep
					break
				}
			}
		}
		if mod != nil && mod.Version != "" {
			buildVersion = mod.Version
		}
	})
	return buildVersion
}

// defaultUserAgent returns the User-Agent which clients send when
// ClientOptions.UserAgent is empty: go-c8y/<module version> (<go version>;
// <GOOS>/<GOARCH>).
func defaultUserAgent() string {
	return "go-c8y/" + moduleVersion() + " (" + runtime.Version() + "; " + runtime.GOOS + "/" + runtime.GOARCH + ")"
}
