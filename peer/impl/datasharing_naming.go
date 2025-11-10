package impl

import "golang.org/x/xerrors"

// Tag(name, mh) records name -> metahash in the naming store.
func (n *node) Tag(name, mh string) error {
	if n == nil || n.conf.Storage == nil {
		return xerrors.Errorf("storage is nil")
	}
	if name == "" || mh == "" {
		return xerrors.Errorf("input is empty")
	}
	ns := n.conf.Storage.GetNamingStore()
	if ns == nil {
		return xerrors.Errorf("naming store is nil")
	}

	ns.Set(name, []byte(mh))
	return nil
}

// Resolve(name) returns the metahash as a string, or "" if not found.
func (n *node) Resolve(name string) string {
	if n == nil || n.conf.Storage == nil {
		return ""
	}
	ns := n.conf.Storage.GetNamingStore()
	if ns == nil {
		return ""
	}
	b := ns.Get(name) // single return: []byte (nil if missing)
	if b == nil {
		return ""
	}

	return string(b)
}
