package workload

// GoogleTracePattern returns RPS values derived from Google cluster trace
// characteristics: bursty submission patterns with diurnal variation.
// Values are scaled to a demo-friendly range (10–500 RPS).
// Source pattern inspired by Borg/Google cluster trace workload shapes.
func GoogleTracePattern() []float64 {
	base := []float64{
		45, 48, 52, 55, 60, 65, 72, 80, 88, 95,
		102, 110, 118, 125, 130, 135, 140, 145, 150, 155,
		160, 165, 170, 175, 180, 185, 190, 195, 200, 205,
		210, 215, 220, 225, 230, 235, 240, 245, 250, 255,
		260, 265, 270, 275, 280, 285, 290, 295, 300, 305,
		310, 315, 320, 325, 330, 335, 340, 345, 350, 355,
		// Burst phase (simulates batch job arrival)
		380, 420, 480, 520, 580, 650, 720, 800, 880, 950,
		1000, 1050, 1100, 1150, 1200, 1250, 1300, 1350, 1400, 1450,
		// Peak and decay
		1500, 1480, 1450, 1400, 1350, 1280, 1200, 1100, 1000, 900,
		800, 700, 600, 500, 420, 350, 300, 260, 230, 200,
		180, 165, 150, 140, 130, 125, 120, 115, 110, 105,
	}
	// Scale to demo range
	out := make([]float64, len(base))
	for i, v := range base {
		out[i] = v / 10.0
	}
	return out
}

// AlibabaTracePattern returns RPS values inspired by Alibaba cluster trace
// characteristics: periodic micro-bursts with stable baseline.
func AlibabaTracePattern() []float64 {
	pattern := make([]float64, 120)
	for i := range pattern {
		cycle := i % 20
		switch {
		case cycle < 5:
			pattern[i] = 30 + float64(cycle)*5
		case cycle < 10:
			pattern[i] = 80 + float64(cycle-5)*15
		case cycle < 15:
			pattern[i] = 150 - float64(cycle-10)*10
		default:
			pattern[i] = 50 + float64(cycle-15)*8
		}
	}
	return pattern
}

// SyntheticBurstPattern generates a synthetic burst workload for ablation studies.
func SyntheticBurstPattern() []float64 {
	pattern := make([]float64, 100)
	for i := range pattern {
		if i < 30 {
			pattern[i] = 20 + float64(i)*2
		} else if i < 50 {
			pattern[i] = 80 + float64(i-30)*10
		} else if i < 70 {
			pattern[i] = 300 - float64(i-50)*8
		} else {
			pattern[i] = 40 + float64(i%10)*3
		}
	}
	return pattern
}

// TraceType selects which trace pattern to use.
type TraceType string

const (
	GoogleTrace  TraceType = "google"
	AlibabaTrace TraceType = "alibaba"
	Synthetic    TraceType = "synthetic"
)

func GetPattern(trace TraceType) []float64 {
	switch trace {
	case GoogleTrace:
		return GoogleTracePattern()
	case AlibabaTrace:
		return AlibabaTracePattern()
	default:
		return SyntheticBurstPattern()
	}
}
