//go:build !windows

package main

import "errors"

var errSoWindows = errors.New("isto só existe no Windows")

func porNoInicio([]string) error { return errSoWindows }
func tirarDoInicio() error       { return errSoWindows }
func semJanela(opcoes) error     { return errSoWindows }
