//go:build !windows

package collect

type gpuSampler struct{}

func newGPUSampler() *gpuSampler { return nil }

func (*gpuSampler) sample() float64 { return 0 }
