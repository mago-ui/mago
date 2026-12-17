//go:build !unix && !windows

package secret

import "errors"

var errNoStore = unavailable(errors.New("no secret store on this system"))

func set(string, string, []byte) error   { return errNoStore }
func get(string, string) ([]byte, error) { return nil, errNoStore }
func del(string, string) error           { return errNoStore }
func available() error                   { return errNoStore }
