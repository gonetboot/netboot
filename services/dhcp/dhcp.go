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

// Package dhcp tells machines that boot over the network what to boot. It does so as one of
// two things. A proxy is for a network that has a DHCP server: that one gives out addresses,
// this one adds what to boot, and a machine puts the two answers together. A server is for a
// network that has none, and gives out addresses too, which it has from whoever starts it.
// Machines reach either by themselves or through a relay.
//
// A machine asks twice. First its firmware does, and is sent iPXE. Then iPXE does, and is
// sent the script that says what to boot.
package dhcp
