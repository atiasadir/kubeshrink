// SPDX-License-Identifier: Apache-2.0
// Copyright The KubeShrink Authors.

package snapshot

import "testing"

// These cases exercise the placement predicates without a Kubernetes client.
func TestTaintRestricts(t *testing.T) {
	// https://kubernetes.io/docs/concepts/scheduling-eviction/taint-and-toleration/
	for _, c := range []struct {
		effect string
		hard   bool
	}{{"NoSchedule", true}, {"NoExecute", true}, {"PreferNoSchedule", false}} {
		t.Run("taint-"+c.effect, func(t *testing.T) {
			taint := Taint{Key: "demo", Value: "blue", Effect: c.effect}
			if got := taint.Restricts(); got != c.hard {
				t.Fatalf("Restricts() = %t, want %t", got, c.hard)
			}
		})
	}
}

func TestPodTolerates(t *testing.T) {
	for _, effect := range []string{"NoSchedule", "NoExecute", "PreferNoSchedule"} {
		t.Run(effect, func(t *testing.T) {
			taint := Taint{Key: "demo", Value: "blue", Effect: effect}
			p := &Pod{}
			if got := p.Tolerates(taint); got {
				t.Errorf("Tolerates() without tolerations = %t, want false", got)
			}
			p.Spec.Tolerations = []Toleration{{Key: "other", Operator: "Exists"}}
			if got := p.Tolerates(taint); got {
				t.Errorf("Tolerates() with unrelated key = %t, want false", got)
			}
			p.Spec.Tolerations = append(p.Spec.Tolerations, Toleration{Key: "demo", Value: "blue", Effect: effect})
			if got := p.Tolerates(taint); !got {
				t.Errorf("Tolerates() with second match = %t, want true", got)
			}
		})
	}
}

func TestTopologySpreadEnforced(t *testing.T) {
	for _, c := range []struct {
		policy string
		hard   bool
	}{{"DoNotSchedule", true}, {"ScheduleAnyway", false}} {
		t.Run("spread-"+c.policy, func(t *testing.T) {
			if got := (TopologySpreadConstraint{WhenUnsatisfiable: c.policy}).Enforced(); got != c.hard {
				t.Fatalf("Enforced() = %t, want %t", got, c.hard)
			}
		})
	}
}

func TestMatchesNodeSelection(t *testing.T) {
	// https://kubernetes.io/docs/concepts/scheduling-eviction/assign-pod-node/#node-affinity
	n := func(labels map[string]string) *Node {
		return &Node{Metadata: ObjectMeta{Name: "synthetic-node", Labels: labels}}
	}
	for _, c := range []struct {
		name, op, needle string
		labels           map[string]string
		want             bool
	}{
		{"In match", "In", "blue", map[string]string{"zone": "blue"}, true},
		{"In mismatch", "In", "blue", map[string]string{"zone": "red"}, false},
		{"NotIn missing", "NotIn", "blue", nil, true},
		{"NotIn exclusion", "NotIn", "blue", map[string]string{"zone": "blue"}, false},
		{"Exists missing", "Exists", "", nil, false},
		{"Exists present", "Exists", "", map[string]string{"zone": ""}, true},
		{"DoesNotExist missing", "DoesNotExist", "", nil, true},
		{"DoesNotExist present", "DoesNotExist", "", map[string]string{"zone": ""}, false},
		{"Gt higher", "Gt", "9", map[string]string{"zone": "10"}, true},
		{"Gt equal", "Gt", "9", map[string]string{"zone": "9"}, false},
		{"Lt lower", "Lt", "10", map[string]string{"zone": "9"}, true},
		{"Lt invalid", "Lt", "10", map[string]string{"zone": "blue"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := NodeSelectorRequirement{Key: "zone", Operator: c.op}
			if c.needle != "" {
				req.Values = []string{c.needle}
			}
			p := &Pod{Spec: PodSpec{Affinity: &Affinity{NodeAffinity: &NodeAffinity{Required: &NodeSelector{NodeSelectorTerms: []NodeSelectorTerm{{MatchExpressions: []NodeSelectorRequirement{req}}}}}}}}
			if got := MatchesNodeSelection(p, n(c.labels)); got != c.want {
				t.Errorf("MatchesNodeSelection = %t, want %t", got, c.want)
			}
		})
	}
	p := &Pod{Spec: PodSpec{NodeSelector: map[string]string{"zone": "blue"}}}
	for _, c := range []struct {
		name   string
		labels map[string]string
		want   bool
	}{
		{"selector match", map[string]string{"zone": "blue"}, true},
		{"selector wrong", map[string]string{"zone": "red"}, false},
		{"selector missing", nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := MatchesNodeSelection(p, n(c.labels)); got != c.want {
				t.Errorf("MatchesNodeSelection = %t, want %t", got, c.want)
			}
		})
	}
	p.Spec.Affinity = &Affinity{NodeAffinity: &NodeAffinity{Required: &NodeSelector{NodeSelectorTerms: []NodeSelectorTerm{{MatchExpressions: []NodeSelectorRequirement{{Key: "tier", Operator: "In", Values: []string{"demo"}}}}}}}}
	for _, c := range []struct {
		name, zone, tier string
		want             bool
	}{
		{"both match", "blue", "demo", true}, {"selector alone", "blue", "other", false}, {"affinity alone", "red", "demo", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := MatchesNodeSelection(p, n(map[string]string{"zone": c.zone, "tier": c.tier})); got != c.want {
				t.Errorf("MatchesNodeSelection = %t, want %t", got, c.want)
			}
		})
	}
}
