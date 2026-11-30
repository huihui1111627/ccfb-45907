package sim

import "hash/fnv"

func fnvHash(s string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(s))
	return h.Sum64()
}

// shortHash 返回 5 位十六进制短哈希，用于生成事件 ID
func shortHash(s string) string {
	h := fnvHash(s)
	const hex = "0123456789ABCDEF"
	out := make([]byte, 5)
	for i := range out {
		out[i] = hex[(h>>(uint(i)*4))&0xF]
	}
	return string(out)
}
