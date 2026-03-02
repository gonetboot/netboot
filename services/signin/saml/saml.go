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

// Package saml signs people in at a SAML 2.0 identity provider. Their browser is sent there
// with a request and comes back with an answer, a signed document that says who they are. It
// counts when the provider signed it, for this server, a moment ago, to answer the request
// that this very browser was sent with.
//
// A signature covers a part of a document. What goes wrong with SAML is mostly that another
// part is read, so an answer has to be plain before anything looks at its signature: one
// assertion, in its place, and nothing that two readers could take for two things.
package saml
