package importer

// protoReader é um leitor mínimo de Protobuf, suficiente para o payload de
// migração do Google Authenticator.
type protoReader struct {
	b   []byte
	pos int
}

func (r *protoReader) atEnd() bool { return r.pos >= len(r.b) }

func (r *protoReader) varint() (uint64, bool) {
	var result uint64
	var shift uint
	for r.pos < len(r.b) {
		c := r.b[r.pos]
		r.pos++
		result |= uint64(c&0x7F) << shift
		if c&0x80 == 0 {
			return result, true
		}
		shift += 7
		if shift > 63 {
			return 0, false
		}
	}
	return 0, false
}

func (r *protoReader) bytes() ([]byte, bool) {
	n, ok := r.varint()
	if !ok || n > uint64(len(r.b)-r.pos) {
		return nil, false
	}
	out := r.b[r.pos : r.pos+int(n)]
	r.pos += int(n)
	return out, true
}

func (r *protoReader) skip(wire uint64) bool {
	switch wire {
	case 0:
		_, ok := r.varint()
		return ok
	case 1:
		if r.pos+8 > len(r.b) {
			return false
		}
		r.pos += 8
		return true
	case 2:
		_, ok := r.bytes()
		return ok
	case 5:
		if r.pos+4 > len(r.b) {
			return false
		}
		r.pos += 4
		return true
	}
	return false
}
