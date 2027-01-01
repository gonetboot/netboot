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

package saml

import "encoding/xml"

// Names are what the elements of a document are called, in their order.
func Names(raw []byte) ([]xml.Name, error) {
	doc, err := read(raw)
	if err != nil {
		return nil, err
	}
	return doc.root.names(), nil
}

func (e *element) names() []xml.Name {
	all := []xml.Name{e.name}
	for _, one := range e.within {
		all = append(all, one.names()...)
	}
	return all
}

// VerifyWithNothing asks a library about an answer that cannot stand that.
func VerifyWithNothing(answer []byte) error {
	_, err := verify(nil, answer, "")
	return err
}
