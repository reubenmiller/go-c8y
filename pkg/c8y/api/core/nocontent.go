package core

// NoContent is the result type of a request which returns no body (a 204, for
// example, of a delete). The result holds no data, only the response and its
// status.
type NoContent []byte
