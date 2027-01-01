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

// Package check is the few comparisons that every test makes, so that a test is what it does
// and what comes of it, and a failure always says what came and what was wanted.
package check

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
)

// OK ends a test when something it needs went wrong.
func OK(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("this should have worked: %v", err)
	}
}

// Must is the value of something that has to work for the test to go on.
func Must[T any](t testing.TB) func(T, error) T {
	return func(value T, err error) T {
		t.Helper()
		OK(t, err)
		return value
	}
}

// Equal compares anything with anything, down to what it holds.
func Equal(t testing.TB, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s\n got: %#v\nwant: %#v", what, got, want)
	}
}

// True checks something that is so or is not.
func True(t testing.TB, what string, so bool) {
	t.Helper()
	if !so {
		t.Errorf("this should be so, and is not: %s", what)
	}
}

// Contains checks for a part of a text.
func Contains(t testing.TB, text, part string) {
	t.Helper()
	if !strings.Contains(text, part) {
		t.Errorf("this should contain %q: %s", part, text)
	}
}

// Lacks checks that a text does not have a part, such as a password.
func Lacks(t testing.TB, text, part string) {
	t.Helper()
	if strings.Contains(text, part) {
		t.Errorf("this should not contain %q: %s", part, text)
	}
}

// Fails checks that something was refused, in words that have these among them.
func Fails(t testing.TB, err error, words ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("this should have been refused, with %q", words)
	}
	for _, word := range words {
		Contains(t, err.Error(), word)
	}
}

// Code checks that something was refused with this code.
func Code(t testing.TB, err error, want apierr.Code) {
	t.Helper()
	if got := apierr.CodeOf(err); got != want {
		t.Fatalf("this should have been refused as %q, and came as %q: %v", want, got, err)
	}
}

// Field checks that something was refused because of a field, in words that have this one
// among them.
func Field(t testing.TB, err error, name, word string) {
	t.Helper()
	said, found := apierr.FieldsOf(err)[name]
	if !found {
		t.Fatalf("this should have been refused because of %s, and came as: %v", name, err)
	}
	Contains(t, said, word)
}
