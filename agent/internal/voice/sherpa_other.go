// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin && !linux

package voice

import "errors"

// Voice commands run on Windows, macOS and Linux only.

var errUnsupported = errors.New("voice commands need Windows, a Mac or Linux")

func Supported() bool { return false }

type Engine struct{}

func Load(p Paths) (*Engine, error)                            { return nil, errUnsupported }
func LoadModel(string, Model, string) (*Engine, error)         { return nil, errUnsupported }
func (e *Engine) Transcribe(samples []float32) (string, error) { return "", errUnsupported }
func (e *Engine) NewVAD() (*VAD, error)                        { return nil, errUnsupported }
func (e *Engine) Close()                                       {}
func (e *Engine) SideBySide() bool                             { return false }

type VAD struct{}

func (v *VAD) Accept(samples []float32) {}
func (v *VAD) Speaking() bool           { return false }
func (v *VAD) Reset()                   {}
func (v *VAD) Close()                   {}

func (e *Engine) TranscribeLang([]float32, string) (string, error)    { return "", errUnsupported }
func (e *Engine) TranscribeWords([]float32) (string, []WordAt, error) { return "", nil, errUnsupported }
