package engine

import (
	"encoding/binary"
	"hash/maphash"
	"strconv"

	C "github.com/metacubex/mihomo/constant"
)

// This process-local cache tag is never persisted. Only omit node arrays when
// the caller has the same ordered names and types, including dynamic providers.
// Selection, traffic and health are always current. Keep no extra copies in Go.
var nodeSeed = maphash.MakeSeed()

func (s *State) fillNodes(members map[string][]C.Proxy, previous string) {
	var h maphash.Hash
	h.SetSeed(nodeSeed)
	field := func(name string, n int) {
		var sizes [8]byte
		binary.LittleEndian.PutUint32(sizes[:4], uint32(len(name)))
		binary.LittleEndian.PutUint32(sizes[4:], uint32(n))
		h.Write(sizes[:])
		h.WriteString(name)
	}
	field(s.Current, len(s.Groups))
	for _, g := range s.Groups {
		list := members[g.Name]
		field(g.Name, len(list))
		for _, node := range list {
			field(node.Name(), int(node.Type()))
		}
	}
	s.NodeVersion = strconv.FormatUint(h.Sum64(), 16)
	if previous == s.NodeVersion {
		s.NodesUnchanged = true
		return
	}
	for i := range s.Groups {
		g := &s.Groups[i]
		nodes := members[g.Name]
		g.Nodes = make([]Choice, len(nodes))
		for j, node := range nodes {
			g.Nodes[j] = Choice{Name: node.Name(), Kind: node.Type().String(), Eligible: eligible(node)}
		}
	}
}
