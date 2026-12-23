package criteria

import "slices"

// Dropped are the proofs of base that head no longer names for their criterion, each once: an entry keeps its proofs,
// and a criterion replaced (Replaces:) hands them to the entry that replaces it.
func Dropped(base, head Registry) []string {
	named, handed := map[ID][]string{}, map[ID][]string{}
	for _, e := range head.Entries {
		named[e.ID] = append(named[e.ID], e.Proofs...)
		for _, old := range e.Replaces {
			handed[old] = append(handed[old], e.Proofs...)
		}
	}
	var dropped []string
	for _, e := range base.Entries {
		now, there := named[e.ID]
		if !there {
			now = handed[e.ID]
		}
		for _, proof := range e.Proofs {
			if !slices.Contains(now, proof) && !slices.Contains(dropped, proof) {
				dropped = append(dropped, proof)
			}
		}
	}
	return dropped
}
