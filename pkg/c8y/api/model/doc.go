// Package model covers request side models: typed fragments, the request types of
// applications, features, managed objects, microservices and operations,
// bulk registration records and the inventory query builder. The typed enums
// (alarm severity and status, application type, retention rule data type,
// trusted certificate status) are in package types.
// Fragments are passed to the Create options of the services.
//
// Use it in the options of the services.
//
// Example, with a client and ctx in scope:
//
//	fragments := []model.Fragment{
//		model.Frag("c8y_Restart", map[string]any{}),
//	}
//	fmt.Println(len(fragments))
package model
