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

package render

import (
	"errors"

	"github.com/nikolalohinski/gonja/v2/builtins"
	controlStructures "github.com/nikolalohinski/gonja/v2/builtins/control_structures"
	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/nodes"
	"github.com/nikolalohinski/gonja/v2/parser"
	"github.com/nikolalohinski/gonja/v2/tokens"

	"github.com/gonetboot/netboot/services/names"
)

// orders is what a {% %} can say here, of all that the engine knows. What is left out makes
// one template out of others, which has no end when one is made out of itself and takes the
// whole server with it, or is about languages.
var orders = []string{"autoescape", "break", "continue", "do", "filter", "for", "if", "include", "raw", "set", "with"}

// functions is what of the engine's can be called. How it counts is left out: see count.
var functions = []string{"cycler", "dict", "joiner", "namespace"}

// newEngine is the engine with what this server adds to it. What it comes with is shared by
// all that use it, and is left as it is.
func newEngine() *exec.Environment {
	known := exec.NewControlStructureSet(map[string]parser.ControlStructureParser{})
	for _, name := range orders {
		parse, _ := builtins.ControlStructures.Get(name)
		must(known.Register(name, guarded(name, parse)))
	}

	called := exec.EmptyContext()
	for _, name := range functions {
		function, _ := builtins.GlobalFunctions.Get(name)
		called.Set(name, function)
	}
	called.Set("range", count)

	filters := exec.NewFilterSet(map[string]exec.FilterFunction{}).Update(builtins.Filters)
	must(filters.Register("octal", onString(octal)))
	must(filters.Register("oneline", onString(oneline)))
	must(filters.Register("slug", onString(names.Slug)))

	return &exec.Environment{
		Context: called, Filters: filters, Tests: builtins.Tests, ControlStructures: known, Methods: builtins.Methods,
	}
}

func must(err error) {
	if err != nil {
		panic(err) // The engine has something of its own by that name now.
	}
}

// onString is a filter that makes one text of another.
func onString(change func(string) string) exec.FilterFunction {
	return func(_ *exec.Evaluator, in *exec.Value, _ *exec.VarArgs) *exec.Value {
		if in.IsError() {
			return in
		}
		return exec.AsSafeValue(change(in.String()))
	}
}

// newConfig is how templates are read. All that is made here is a file in which a line is a
// statement, and an empty one can end a command early. So a tag that has a line to itself
// takes the line with it, and what ends with a line break still does.
func newConfig() *config.Config {
	c := config.New()
	c.TrimBlocks = true
	c.LeftStripBlocks = true
	c.KeepTrailingNewline = true
	return c
}

// mostNumbers is how many range gives. A loop writes down all that it goes through before it
// begins, so a number that is too long by a few digits would fill the memory.
const mostNumbers = 10_000

// What the engine is told, which puts the line to it. See plain.
var (
	errTurns   = errors.New("its loops go round too often")
	errTooMuch = errors.New("there is too much in this, or it is inside itself")

	errRange  = errors.New("range takes one number, two or three")
	errWhole  = errors.New("range takes whole numbers")
	errSteps  = errors.New("range gets nowhere in steps of 0")
	errTooFar = errors.New("range gives 10,000 numbers at most")
)

// count is range: the numbers up to one, or from one to another, in steps if need be.
func count(_ *exec.Evaluator, given *exec.VarArgs) ([]int, error) {
	from, to, step := 0, 0, 1
	into := [][]*int{1: {&to}, 2: {&from, &to}, 3: {&from, &to, &step}}
	if n := len(given.Args); n < 1 || n >= len(into) {
		return nil, errRange
	}
	for i, number := range into[len(given.Args)] {
		if !given.Args[i].IsInteger() {
			return nil, errWhole
		}
		*number = given.Args[i].Integer()
	}
	if step == 0 {
		return nil, errSteps
	}
	numbers := []int{}
	for n := from; (step > 0 && n < to) || (step < 0 && n > to); n += step {
		if len(numbers) == mostNumbers {
			return nil, errTooFar
		}
		numbers = append(numbers, n)
	}
	return numbers, nil
}

// guarded is how the engine reads an order, with what it leaves out.
func guarded(order string, parse parser.ControlStructureParser) parser.ControlStructureParser {
	return func(p, args *parser.Parser) (nodes.ControlStructure, error) {
		begins, first := p.Current().Pos, args.Current().Val
		read, err := parse(p, args)
		if err != nil {
			return nil, err
		}
		switch order {
		case "for":
			body := read.(*controlStructures.ForControlStructure).BodyWrapper
			at := body.Position()
			ask := &nodes.Output{Start: at, Expression: turn{at, p.Current().Pos - begins}, End: at}
			body.Nodes = append([]nodes.Node{ask}, body.Nodes...)
		case "include":
			return including{read.(exec.ControlStructure)}, nil
		case "set":
			return setting{read.(exec.ControlStructure), first}, nil
		}
		return read, nil
	}
}

// turn is what a loop has in front of all that it goes through: it asks whether it may go
// round. The engine has no end to its patience, and a loop in a loop in a loop would keep a
// processor for days.
type turn struct {
	at   *tokens.Token
	size int // how long the loop is in the template
}

// atEachTurn is where a loop finds what to ask. No template can say such a name.
const atEachTurn = "at each turn"

func (t turn) Position() *tokens.Token { return t.at }
func (t turn) String() string          { return "turn" }

// Evaluate gives nothing to write, or stops the loop.
func (t turn) Evaluate(e *exec.Evaluator) *exec.Value {
	ask, _ := e.Environment.Context.Get(atEachTurn)
	if err := ask.(func(int) error)(t.size); err != nil {
		return exec.AsValue(err)
	}
	return exec.AsValue("")
}

// including is an {% include %} that keeps what the snippet sets inside of it. A snippet can
// use all that the template has set, and the template does not have to know what a snippet
// calls its own.
type including struct{ exec.ControlStructure }

func (i including) Execute(r *exec.Renderer, tag *nodes.ControlStructureBlock) error {
	return i.ControlStructure.Execute(r.Inherit(), tag)
}

// setting is a {% set %} that looks at what comes of it. Something that is put inside itself
// has no end, and the engine would look for one until the server has no more room, which is
// the end of the server. And something that is put after itself is twice as long each time.
type setting struct {
	exec.ControlStructure
	name string // of what is set, also where that is only a part of it
}

func (s setting) Execute(r *exec.Renderer, tag *nodes.ControlStructureBlock) error {
	if err := s.ControlStructure.Execute(r, tag); err != nil {
		return err
	}
	value, _ := r.Environment.Context.Get(s.name)
	if left := room; !fits(value, &left) {
		return errTooMuch
	}
	return nil
}
