// Copyright Netboot Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package actor is who something is done by, for what is written down about it: the log, and
// the history. It travels with the context of a request, so that nothing on the way has to
// hand it on.
//
// What somebody may do does not hang on it. That is decided where a request comes in.
package actor

import (
	"context"
	"log/slog"
)

// Actor is somebody who is signed in, or a script with a token of theirs. The one without a
// name is nobody: the server by itself, or a machine that is booting.
type Actor struct {
	User  string
	Token string // what its owner calls it
}

type key struct{}

// With has a context say who it is for.
func With(ctx context.Context, who Actor) context.Context {
	return context.WithValue(ctx, key{}, who)
}

// From is who a context is for.
func From(ctx context.Context) Actor {
	who, _ := ctx.Value(key{}).(Actor)
	return who
}

// Named has a logger name them on every line that is written with their context.
func Named(next slog.Handler) slog.Handler { return handler{next} }

type handler struct{ slog.Handler }

func (h handler) Handle(ctx context.Context, record slog.Record) error {
	if who := From(ctx); who.User != "" {
		record = record.Clone()
		record.AddAttrs(slog.String("by", who.User))
		if who.Token != "" {
			record.AddAttrs(slog.String("through", who.Token))
		}
	}
	return h.Handler.Handle(ctx, record)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{h.Handler.WithAttrs(attrs)}
}

func (h handler) WithGroup(name string) slog.Handler { return handler{h.Handler.WithGroup(name)} }
