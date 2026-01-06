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

package api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type health struct {
	Status    string `json:"status"` // ok, or degraded
	Version   string `json:"version"`
	Database  string `json:"database"` // ok, or unreachable
	Interface bool   `json:"interface"`
}

// getHealth says whether this server can do its work, for whatever watches over it.
func getHealth(version string, gdb *gorm.DB, withInterface bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		body := health{Status: "ok", Version: version, Database: "ok", Interface: withInterface}
		status := http.StatusOK
		if err := ping(c.Request.Context(), gdb); err != nil {
			body.Status, body.Database, status = "degraded", "unreachable", http.StatusServiceUnavailable
		}
		// From a cache, it would say that a dead server is well.
		c.Header("Cache-Control", "no-store")
		c.JSON(status, body)
	}
}

func ping(ctx context.Context, gdb *gorm.DB) error {
	pool, err := gdb.DB()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return pool.PingContext(ctx)
}
