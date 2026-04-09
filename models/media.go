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

package models

import (
	"strings"
	"time"
)

// MediaSource is a way that a system comes to this server.
type MediaSource string

// The ways.
const (
	MediaMirror  MediaSource = "mirror"  // its few boot files, from where its makers publish them
	MediaUpload  MediaSource = "upload"  // an image from somebody's own computer
	MediaAddress MediaSource = "address" // an image from an address that somebody gave
	MediaServer  MediaSource = "server"  // an image that was put on this server by hand
)

// MediaState is how it is.
type MediaState string

// The states.
const (
	MediaComing MediaState = "coming" // it is on its way
	MediaReady  MediaState = "ready"
	MediaFailed MediaState = "failed" // it did not get here the last time that somebody got it
)

// Origin is where a system comes from, and who had it come.
type Origin struct {
	Source MediaSource `gorm:"column:source;size:16;not null" json:"source"`
	// From is what exactly it comes from: an address, or the name of an image.
	From string `gorm:"column:came_from;type:text;not null" json:"from"`
	// By is their name, also when they are no longer here.
	By string `gorm:"column:got_by;size:255;not null" json:"by"`
}

// Shown is what somebody may read of it. After the question mark of an address there can be a
// key to what is there.
func (o Origin) Shown() Origin {
	if o.Source == MediaAddress {
		o.From, _, _ = strings.Cut(o.From, "?")
	}
	return o
}

// Media is a system that this server has for machines to boot, or is about to have.
type Media struct {
	ID uint64 `gorm:"column:id;primaryKey"`

	// Name is for people: Debian 13. Slug is the folder that its files are in, and part of
	// every address of them, so it never changes: debian-13-x86_64.
	Name string `gorm:"column:name;size:255;not null"`
	Slug string `gorm:"column:slug;size:255;not null;uniqueIndex:uidx_media_slug"`

	// System is what the catalogue calls it, or other.
	System  string `gorm:"column:system_name;size:64;not null"`
	Version string `gorm:"column:version;size:64;not null"`
	Arch    Arch   `gorm:"column:arch;size:16;not null"`
	Icon    string `gorm:"column:icon;size:32;not null"`

	// What machines can have of it. That is nothing until all of it is here, and while it is
	// got again it is what was here before.
	Origin Origin `gorm:"embedded"`
	Files  int    `gorm:"column:files;not null"`
	Bytes  int64  `gorm:"column:bytes;not null"`
	// Note is what somebody has to know of it, because its image did not say.
	Note string `gorm:"column:note;type:text;not null"`

	// How it went the last time that somebody got it, and why it did not get here. Again is
	// where it comes from when it is here already.
	State  MediaState `gorm:"column:state;size:16;not null"`
	Reason string     `gorm:"column:reason;type:text;not null"`
	Again  *Origin    `gorm:"column:again;type:text;serializer:json"`
	// Came is how much of it did, in bytes, and All how much there is, if anybody knows.
	Came      int64      `gorm:"column:came;not null"`
	All       int64      `gorm:"column:all_bytes;not null"`
	StartedAt time.Time  `gorm:"column:started_at;not null"`
	EndedAt   *time.Time `gorm:"column:ended_at"`
}

// TableName is the name of the table.
func (Media) TableName() string { return "media" }

// Here reports whether machines can have it.
func (m Media) Here() bool { return m.Files > 0 }

// Coming is where it comes from this time.
func (m Media) Coming() Origin {
	if m.Again != nil {
		return *m.Again
	}
	return m.Origin
}
