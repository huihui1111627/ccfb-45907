package sim

import (
	"hash/fnv"
	"math/rand"
)

// keyedRand 用“场景种子 + 业务键”派生独立随机源，
// 保证同一个人/同一渠道/同一环节的响应结果在不同策略推演之间可复现、可对比。
type keyedRand struct {
	baseSeed int64
}

func newKeyedRand(seed int64) *keyedRand {
	return &keyedRand{baseSeed: seed}
}

func (k *keyedRand) rng(parts ...any) *rand.Rand {
	h := fnv.New64a()
	// 基础种子先混入
	var b [8]byte
	v := uint64(k.baseSeed)
	for i := 0; i < 8; i++ {
		b[i] = byte(v >> (i * 8))
	}
	h.Write(b[:])
	for _, p := range parts {
		switch x := p.(type) {
		case string:
			h.Write([]byte(x))
		case int:
			var bb [8]byte
			vv := uint64(x)
			for i := 0; i < 8; i++ {
				bb[i] = byte(vv >> (i * 8))
			}
			h.Write(bb[:])
		case int64:
			var bb [8]byte
			vv := uint64(x)
			for i := 0; i < 8; i++ {
				bb[i] = byte(vv >> (i * 8))
			}
			h.Write(bb[:])
		}
		h.Write([]byte{0})
	}
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

// roll 以固定概率返回是否响应
func (k *keyedRand) roll(prob float64, parts ...any) bool {
	if prob <= 0 {
		return false
	}
	if prob >= 1 {
		return true
	}
	return k.rng(parts...).Float64() < prob
}

// latency 在 [lo, hi] 分钟内取一个均匀分布的响应耗时
func (k *keyedRand) latency(lo, hi float64, parts ...any) float64 {
	if hi <= lo {
		return lo
	}
	return lo + k.rng(parts...).Float64()*(hi-lo)
}
