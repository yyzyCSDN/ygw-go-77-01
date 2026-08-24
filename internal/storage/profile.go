package storage

type Profile struct {
	chargeRate    float64
	dischargeRate float64
}

func NewProfile(chargeRate, dischargeRate float64) *Profile {
	return &Profile{
		chargeRate:    chargeRate,
		dischargeRate: dischargeRate,
	}
}

func (p *Profile) ChargeRate(soc float64) float64 {
	if soc >= 90 {
		return p.chargeRate * 0.5
	}
	return p.chargeRate
}

func (p *Profile) DischargeRate(soc float64) float64 {
	if soc <= 15 {
		return p.dischargeRate * 0.4
	}
	return p.dischargeRate
}

func (c *Controller) Rate(m Mode) float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.profile == nil {
		return 0
	}
	switch m {
	case ModeCharge:
		return c.profile.ChargeRate(c.soc)
	case ModeDischarge:
		return c.profile.DischargeRate(c.soc)
	default:
		return 0
	}
}
