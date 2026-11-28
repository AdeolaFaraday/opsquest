package incidents

type Incident struct {
	ID         int
	Service    string
	Latency    int
	Status     string
	IsResolved bool
}
