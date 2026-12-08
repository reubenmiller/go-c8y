// Package artifact provides parsing of artifact file names such as software
// and firmware package names.
//
// It is used by the repository services.
//
// ParseName drops the directory, the extension and a trailing version:
//
//	name := artifact.ParseName("/tmp/my-agent_1.0.0.deb")
//	fmt.Println(name) // my-agent
package artifact
