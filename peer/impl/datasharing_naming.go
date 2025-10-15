// peer/impl/datasharing_naming.go
package impl

import "golang.org/x/xerrors"

// Tag(name, mh) records name -> metahash in the naming store.
// Naming store values are []byte.
func (n *node) Tag(name, mh string) error {
	if n == nil || n.conf.Storage == nil { return xerrors.Errorf("tag: nil storage") }
	if name == "" || mh == "" { return xerrors.Errorf("tag: empty input") }
	ns := n.conf.Storage.GetNamingStore()
	if ns == nil { return xerrors.Errorf("tag: nil naming store") }
	// Set has no return value; store value as bytes.
	ns.Set(name, []byte(mh))
	return nil
}

// Resolve(name) returns the metahash as a string, or "" if not found.
func (n *node) Resolve(name string) string {
	if n == nil || n.conf.Storage == nil { return "" }
	ns := n.conf.Storage.GetNamingStore()
	if ns == nil { return "" }
	b := ns.Get(name) // single return: []byte (nil if missing)
	if b == nil { return "" }
	
	return string(b)
}
