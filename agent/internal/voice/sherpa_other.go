// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package voice

import "errors"

// Voice commands run on Windows only.

var errUnsupported = errors.New("voice commands need Windows")

func Supported() bool { return false }

type Engine struct{}

func Load(p Paths) (*Engine, error)                            { return nil, errUnsupported }
func LoadHeavy(p Paths) (*Engine, error)                       { return nil, errUnsupported }
func (e *Engine) Transcribe(samples []float32) (string, error) { return "", errUnsupported }
func (e *Engine) NewVAD() (*VAD, error)                        { return nil, errUnsupported }
func (e *Engine) Close()                                       {}

type VAD struct{}

func (v *VAD) Accept(samples []float32) {}
func (v *VAD) Speaking() bool           { return false }
func (v *VAD) Reset()                   {}
func (v *VAD) Close()                   {}
