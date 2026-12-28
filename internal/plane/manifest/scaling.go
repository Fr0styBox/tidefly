package manifest

// ReplicaRange returns how many containers a service may run. With autoscaling
// that is the autoscaler's range, otherwise exactly the declared replicas.
func ReplicaRange(s ResolvedScaling) (lowest, highest int) {
	if a := s.Autoscaling; a.Enabled {
		lowest = max(a.Min, 1)
		return lowest, max(a.Max, lowest)
	}
	n := max(s.Replicas, 1)
	return n, n
}
