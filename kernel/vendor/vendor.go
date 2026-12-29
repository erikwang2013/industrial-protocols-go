// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package vendor

import "sync"

// VendorProfile 厂商参数预设。
type VendorProfile struct {
	Make     string
	Model    string
	Defaults map[string]any
}

func cloneProfile(p *VendorProfile) *VendorProfile {
	if p == nil {
		return nil
	}
	c := *p
	if p.Defaults != nil {
		c.Defaults = make(map[string]any, len(p.Defaults))
		for k, v := range p.Defaults {
			c.Defaults[k] = v
		}
	}
	return &c
}

// Registry 厂商注册表，线程安全。
type Registry struct {
	mu     sync.RWMutex
	byName map[string]*VendorProfile
}

// NewRegistry 创建注册表。
func NewRegistry() *Registry {
	return &Registry{byName: make(map[string]*VendorProfile)}
}

// Register 注册一个厂商预设（保存副本）。
func (r *Registry) Register(p VendorProfile) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byName[p.Make+"/"+p.Model] = cloneProfile(&p)
}

// Find 查找厂商预设，返回副本，调用方修改不影响注册表。
func (r *Registry) Find(make, model string) (*VendorProfile, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.byName[make+"/"+model]
	if !ok {
		return nil, false
	}
	return cloneProfile(p), true
}
