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

package widgets_test

import (
	"context"
	"errors"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/services/widgets"
	"github.com/gonetboot/netboot/testsupport"
)

func newService(t *testing.T) *widgets.Service {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return widgets.New(gdb, testsupport.Logger())
}

func TestCreateGetUpdateDelete(t *testing.T) {
	ctx := context.Background()
	svc := newService(t)

	w, err := svc.Create(ctx, widgets.Input{Name: "  first  ", Description: "one"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if w.Name != "first" {
		t.Fatalf("name was not trimmed: %q", w.Name)
	}

	got, err := svc.Get(ctx, w.ID)
	if err != nil || got.Name != "first" {
		t.Fatalf("Get = %+v, %v", got, err)
	}

	if _, err := svc.Update(ctx, w.ID, widgets.Input{Name: "renamed"}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if err := svc.Delete(ctx, w.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := svc.Get(ctx, w.ID); !isCode(err, apierr.CodeNotFound) {
		t.Fatalf("Get after delete = %v, want not_found", err)
	}
}

func TestCreateRejects(t *testing.T) {
	ctx := context.Background()
	svc := newService(t)

	if _, err := svc.Create(ctx, widgets.Input{Name: " "}); !isCode(err, apierr.CodeValidation) {
		t.Fatalf("blank name = %v, want validation_failed", err)
	}

	if _, err := svc.Create(ctx, widgets.Input{Name: "dup"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Create(ctx, widgets.Input{Name: "dup"}); !isCode(err, apierr.CodeConflict) {
		t.Fatalf("duplicate name = %v, want conflict", err)
	}
}

func TestListSearchAndPaging(t *testing.T) {
	ctx := context.Background()
	svc := newService(t)

	for _, name := range []string{"alpha", "beta", "gamma"} {
		if _, err := svc.Create(ctx, widgets.Input{Name: name}); err != nil {
			t.Fatalf("Create %s: %v", name, err)
		}
	}

	items, total, err := svc.List(ctx, widgets.ListOptions{Search: "ALP", Limit: 10})
	if err != nil || total != 1 || len(items) != 1 || items[0].Name != "alpha" {
		t.Fatalf("search = %v items, total %d, err %v", items, total, err)
	}

	items, total, err = svc.List(ctx, widgets.ListOptions{Limit: 2, Offset: 1})
	if err != nil || total != 3 || len(items) != 2 || items[0].Name != "beta" {
		t.Fatalf("page = %v items, total %d, err %v", items, total, err)
	}
}

func isCode(err error, code apierr.Code) bool {
	var e *apierr.Error
	return errors.As(err, &e) && e.Code == code
}
